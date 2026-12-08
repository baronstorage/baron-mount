package main

// Comandos de terminal (para servidor sem tela). Os comandos são em inglês;
// as mensagens saem no idioma escolhido (baron-mount lang pt|en, ou
// --lang pt|en só naquele comando), porque muita gente usa servidor fora do
// Brasil, com o sistema em inglês.

import (
	"fmt"
	"os"
	"os/user"
	"strings"
	"text/tabwriter"
)

// modoServidor: a tela é servida para o navegador de outro computador, por
// um túnel SSH, e o programa não fecha sozinho.
var modoServidor bool

// idiomaDaLinha: o --lang do comando, que vale mais que o idioma guardado.
var idiomaDaLinha string

const portaServidor = 53680

// fala escolhe a frase no idioma de exibição.
func fala(pt, en string) string {
	if ingles() {
		return en
	}
	return pt
}

func prepararAmbiente() error {
	mudou := migrarNomeAntigo()
	migrarNomesDeArquivo()
	if err := os.MkdirAll(pastaApp(), 0o700); err != nil {
		return err
	}
	carregarEstado()
	if mudou {
		sincronizarInicioAutomatico()
	}
	return nil
}

// tirarLang retira --lang xx / --lang=xx dos argumentos e aplica o idioma.
func tirarLang(args []string) []string {
	var resto []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--lang" && i+1 < len(args):
			definirIdioma(normalizarIdioma(args[i+1]))
			i++
		case strings.HasPrefix(a, "--lang="):
			definirIdioma(normalizarIdioma(strings.TrimPrefix(a, "--lang=")))
		default:
			resto = append(resto, a)
		}
	}
	return resto
}

func normalizarIdioma(s string) string {
	s = strings.ToLower(s)
	if strings.HasPrefix(s, "pt") {
		return "pt"
	}
	if strings.HasPrefix(s, "en") {
		return "en"
	}
	return ""
}

var comandos = map[string]bool{"help": true, "--help": true, "-h": true, "version": true, "--version": true,
	"list": true, "start": true, "stop": true, "remove": true, "logs": true, "lang": true, "server": true}

// rodarComando trata os comandos de terminal. Devolve ok=false quando não é
// um comando (abre a janela, como sempre) ou quando é o "server", que segue
// pelo caminho normal do programa.
func rodarComando(args []string) (int, bool) {
	if len(args) == 0 {
		return 0, false
	}
	idiomaLinha := ""
	for i, a := range args {
		if a == "--lang" && i+1 < len(args) {
			idiomaLinha = normalizarIdioma(args[i+1])
		} else if strings.HasPrefix(a, "--lang=") {
			idiomaLinha = normalizarIdioma(strings.TrimPrefix(a, "--lang="))
		}
	}
	semLang := tirarLang(args)
	if len(semLang) == 0 || !comandos[semLang[0]] {
		return 0, false
	}
	if err := prepararAmbiente(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1, true
	}
	if idiomaLinha != "" {
		definirIdioma(idiomaLinha) // vale só para este comando
		idiomaDaLinha = idiomaLinha
	}
	cmd, resto := semLang[0], semLang[1:]
	switch cmd {
	case "server":
		modoServidor = true
		return 0, false
	case "help", "--help", "-h":
		fmt.Printf(textoAjuda(), versao)
		return 0, true
	case "version", "--version":
		fmt.Printf("Baron Mount %s (Rclone %s %s)\n", versao, versaoRcloneTestada, fala("testado", "tested"))
		return 0, true
	case "lang":
		if len(resto) != 1 || normalizarIdioma(resto[0]) == "" {
			fmt.Println(fala("Use: baron-mount lang pt   ou   baron-mount lang en", "Use: baron-mount lang en   or   baron-mount lang pt"))
			return 2, true
		}
		novo := normalizarIdioma(resto[0])
		estadoMu.Lock()
		estado.Idioma = novo
		err := salvarEstado()
		estadoMu.Unlock()
		if err != nil {
			fmt.Fprintln(os.Stderr, tr(err.Error()))
			return 1, true
		}
		definirIdioma(novo)
		fmt.Println(fala("Pronto: as mensagens agora saem em português.", "Done: messages are now shown in English."))
		return 0, true
	case "list":
		listarDiscos()
		return 0, true
	case "start", "stop", "remove", "logs":
		if len(resto) != 1 {
			fmt.Println(fala("Informe o disco: o ID ou a pasta (veja em: baron-mount list)", "Tell which disk: its ID or folder (see: baron-mount list)"))
			return 2, true
		}
		id := acharDisco(resto[0])
		if id == "" {
			fmt.Println(fala("Disco não encontrado: ", "Disk not found: ") + resto[0])
			return 1, true
		}
		return acaoDisco(cmd, id), true
	}
	return 0, false
}

func acharDisco(chave string) string {
	estadoMu.Lock()
	defer estadoMu.Unlock()
	for _, d := range estado.Montagens {
		if d.ID == chave || d.Destino == chave || strings.EqualFold(strings.TrimSuffix(d.Destino, `\`), strings.TrimSuffix(chave, `\`)) {
			return d.ID
		}
	}
	return ""
}

func acaoDisco(cmd, id string) int {
	falhou := func(err error) int {
		fmt.Fprintln(os.Stderr, fala("Erro: ", "Error: ")+tr(err.Error()))
		return 1
	}
	switch cmd {
	case "start":
		fmt.Println(fala("Ligando o disco…", "Turning the disk on…"))
		if err := iniciarMontagem(id); err != nil {
			return falhou(err)
		}
		fmt.Println(fala("Pronto: disco montado.", "Done: disk mounted."))
	case "stop":
		if err := pararMontagem(id); err != nil {
			return falhou(err)
		}
		fmt.Println(fala("Pronto: disco desligado (se era serviço, o serviço foi parado e removido).", "Done: disk turned off (if it was a service, the service was stopped and removed)."))
	case "remove":
		if err := removerDisco(id); err != nil {
			return falhou(err)
		}
		fmt.Println(fala("Pronto: disco removido. Os arquivos continuam no drive.", "Done: disk removed. Your files stay in the drive."))
	case "logs":
		estadoMu.Lock()
		d := acharMontagem(id)
		var copia Montagem
		if d != nil {
			copia = *d
		}
		estadoMu.Unlock()
		txt := fimDoArquivo(caminhoLogDe(&copia), 20000)
		if strings.TrimSpace(txt) == "" {
			txt = fala("(registro vazio)", "(log is empty)")
		}
		fmt.Println(txt)
	}
	return 0
}

func listarDiscos() {
	estadoMu.Lock()
	discos := append([]Montagem(nil), estado.Montagens...)
	contas := map[string]string{}
	for _, c := range estado.Contas {
		contas[c.Nome] = c.Email
		if contas[c.Nome] == "" {
			contas[c.Nome] = trNome(c.Rotulo)
		}
	}
	estadoMu.Unlock()
	if len(discos) == 0 {
		fmt.Println(fala("Nenhum disco criado ainda. Para criar, use o modo servidor: baron-mount server", "No disks yet. To create one, use server mode: baron-mount server"))
		return
	}
	w := tabwriter.NewWriter(os.Stdout, 2, 4, 2, ' ', 0)
	fmt.Fprintln(w, fala("ID\tNOME\tPASTA\tCONTA\tMODO\tSITUAÇÃO", "ID\tNAME\tFOLDER\tACCOUNT\tMODE\tSTATUS"))
	for i := range discos {
		d := &discos[i]
		modo := fala("programa", "app")
		if d.Servico {
			modo = fala("serviço", "service")
		}
		sit := fala("desligado", "off")
		if montagemAtiva(d) {
			sit = fala("montado", "mounted")
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\n", d.ID, trNome(nomeDoDisco(d)), d.Destino, contas[d.Conta], modo, sit)
	}
	w.Flush()
}

// comandoTunel monta o comando SSH que a pessoa roda no computador dela.
func comandoTunel(porta int) string {
	usuario := fala("usuario", "user")
	if u, err := user.Current(); err == nil && u.Username != "" {
		usuario = u.Username
	}
	destino := fala("ENDERECO-DO-SERVIDOR", "SERVER-ADDRESS")
	extra := ""
	if f := strings.Fields(os.Getenv("SSH_CONNECTION")); len(f) == 4 {
		destino = f[2]
		if f[3] != "22" {
			extra = " -p " + f[3]
		}
	}
	return fmt.Sprintf("ssh -L %d:127.0.0.1:%d -L 53682:127.0.0.1:53682%s %s@%s", porta, porta, extra, usuario, destino)
}

// instrucoesServidor: formato com versão, comando do túnel e endereço.
func instrucoesServidor() string {
	return fala(`
Baron Mount %[1]s — modo servidor

Este servidor não tem tela: use o navegador do seu computador.

1) No SEU computador, abra um terminal (Windows: PowerShell; Mac ou Linux:
   Terminal), rode o comando abaixo e deixe a janela aberta:

   %[2]s

2) Abra no navegador do seu computador:

   %[3]s

A porta 53682 do comando serve para a página de login do Google.
Para encerrar, aperte Ctrl+C. Os discos como serviço do systemd continuam
funcionando. Outros comandos: baron-mount help
`, `
Baron Mount %[1]s — server mode

This server has no screen: use the browser on your own computer.

1) On YOUR computer, open a terminal (Windows: PowerShell; Mac or Linux:
   Terminal), run the command below and keep the window open:

   %[2]s

2) Open in your computer's browser:

   %[3]s

Port 53682 in the command is for the Google sign-in page.
To stop, press Ctrl+C. Disks set up as a systemd service keep working.
Other commands: baron-mount help
`)
}

func textoAjuda() string {
	return fala(`Baron Mount %s — monta o Google Drive (Meu Drive ou drive de equipe) como disco.

Uso: baron-mount [comando] [--lang pt|en]

Sem comando, abre a janela do programa (computador com tela).

Comandos:
  server [--porta N]   tela pelo navegador do seu computador, por túnel SSH
                       (servidor sem tela). Porta padrão: 53680
  list                 mostra os discos, a pasta, a conta e se estão montados
  start <disco>        liga um disco (ID ou pasta, como aparece no list)
  stop <disco>         desliga um disco; se for serviço, para e remove o serviço
  remove <disco>       desliga e tira o disco da lista (os arquivos ficam no drive)
  logs <disco>         mostra o fim do registro do disco
  lang pt|en           idioma das mensagens (fica guardado)
  version              versão do programa e do Rclone
  help                 esta ajuda

--lang pt|en muda o idioma só naquele comando. Ex.: baron-mount list --lang pt
Guia completo: https://github.com/baronstorage/baron-mount
`, `Baron Mount %s — mounts Google Drive (My Drive or a shared drive) as a disk.

Usage: baron-mount [command] [--lang en|pt]

With no command, it opens the app window (computer with a screen).

Commands:
  server [--port N]    app in your own computer's browser, through an SSH
                       tunnel (server without a screen). Default port: 53680
  list                 shows the disks, folder, account and whether they are mounted
  start <disk>         turns a disk on (ID or folder, as shown by list)
  stop <disk>          turns a disk off; if it is a service, stops and removes it
  remove <disk>        turns the disk off and removes it (files stay in the drive)
  logs <disk>          shows the end of the disk log
  lang en|pt           language of the messages (saved)
  version              app and Rclone version
  help                 this help

--lang en|pt changes the language for that command only. E.g.: baron-mount list --lang pt
Full guide: https://github.com/baronstorage/baron-mount
`)
}
