package main

// Modo serviço (opcional, Windows): o disco é montado por um serviço do
// Windows, como a conta SYSTEM, antes de alguém entrar no computador.
//
// Este arquivo tem a parte que não depende do Windows (conferência dos
// pedidos e montagem da linha de comando), para poder ser testada em
// qualquer sistema. A parte que fala com o Windows está em
// servico_windows.go.
//
// Cuidados de segurança, porque o serviço roda com o maior poder do Windows:
//   - o rclone.exe do serviço só é aceito se for exatamente o da versão
//     testada (SHA-256 abaixo) e fica numa pasta que só administrador grava;
//   - o login copiado para o serviço só pode ser do tipo "drive";
//   - os parâmetros extras passam por uma lista do que é permitido;
//   - o serviço não liga o controle remoto do Rclone.

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

// SHA-256 do rclone.exe oficial da versão testada, windows-amd64
// (extraído do zip que confere com o SHA256SUMS de downloads.rclone.org).
const hashRcloneWinAmd64 = "acd80683e23151e93bbe0d6ffa74d26e542ec510332f630beecb9944f8d1a623"

// Permissão dada aos arquivos do disco no modo serviço: todos os usuários
// do computador com acesso total. Sem isso o dono é a conta SYSTEM e as
// outras contas podem não conseguir gravar (documentação do rclone mount).
const segurancaArquivos = "FileSecurity=D:P(A;;FA;;;WD)"

type pedidoServico struct {
	ID, Conta, Drive, Destino, Perfil, Nome string
	Pasta                                   string // pasta montada pelo link (opcional)
	Extras                                  string
	Params                                  map[string]string
	Conf, Rclone                            string // arquivos de origem, na pasta do usuário
	Rede                                    bool
}

var (
	reIDDisco    = regexp.MustCompile(`^[a-f0-9]{8}$`)
	reContaNome  = regexp.MustCompile(`^conta[0-9]{1,2}$`)
	reDriveID    = regexp.MustCompile(`^[A-Za-z0-9_\-]{0,80}$`)
	reLetraDisco = regexp.MustCompile(`^[D-Z]:$`)
)

func nomeServico(id string) string { return "BaronMount_" + id }

func (p pedidoServico) args() []string {
	rede := "0"
	if p.Rede {
		rede = "1"
	}
	a := []string{"id=" + p.ID, "conta=" + p.Conta, "drive=" + p.Drive, "destino=" + p.Destino,
		"perfil=" + p.Perfil, "nome=" + p.Nome,
		"rede=" + rede, "extras=" + p.Extras, "conf=" + p.Conf, "rclone=" + p.Rclone}
	if p.Pasta != "" {
		a = append(a, "pasta="+p.Pasta)
	}
	for _, c := range catalogo {
		if v := p.Params[c.Flag]; v != "" {
			a = append(a, "p"+c.Flag+"="+v)
		}
	}
	return a
}

func lerChaves(args []string) (map[string]string, error) {
	m := map[string]string{}
	for _, a := range args {
		k, v, ok := strings.Cut(a, "=")
		if !ok || k == "" {
			return nil, fmt.Errorf("argumento sem valor: %q", a)
		}
		if strings.ContainsAny(v, "\"\r\n\x00") {
			return nil, fmt.Errorf("valor com caractere proibido em %s", k)
		}
		m[k] = v
	}
	return m, nil
}

// lerPedidoServico confere tudo de novo no lado com poder de administrador:
// não confia em quem chamou.
func lerPedidoServico(args []string) (pedidoServico, error) {
	var p pedidoServico
	m, err := lerChaves(args)
	if err != nil {
		return p, err
	}
	p = pedidoServico{ID: m["id"], Conta: m["conta"], Drive: m["drive"], Destino: strings.ToUpper(m["destino"]),
		Perfil: m["perfil"], Nome: limparNome(m["nome"]),
		Extras: m["extras"], Conf: m["conf"], Rclone: m["rclone"], Rede: m["rede"] == "1", Pasta: m["pasta"]}
	brutos := map[string]string{}
	for k, v := range m {
		if strings.HasPrefix(k, "p--") {
			brutos[k[1:]] = v
		}
	}
	switch {
	case !reIDDisco.MatchString(p.ID):
		return p, errors.New("identificação do disco inválida")
	case !reContaNome.MatchString(p.Conta):
		return p, errors.New("conta inválida")
	case !reDriveID.MatchString(p.Drive):
		return p, errors.New("drive de equipe inválido")
	case !reDriveID.MatchString(p.Pasta):
		return p, errors.New("pasta inválida")
	case !reLetraDisco.MatchString(p.Destino):
		return p, errors.New("letra inválida")
	case !rePerfil[p.Perfil]:
		return p, errors.New("tipo de uso inválido")
	case !filepath.IsAbs(p.Conf) || !filepath.IsAbs(p.Rclone):
		return p, errors.New("caminho de origem inválido")
	}
	if _, err := extrasServico(p.Extras); err != nil {
		return p, err
	}
	vals, err := validarParams(brutos, true, p.Destino)
	if err != nil {
		return p, err
	}
	p.Params = vals
	return p, nil
}

// Parâmetros extras aceitos no modo serviço. Fica de fora tudo que aponta
// para arquivo, programa ou rede (--config, --log-file, --rc, --exclude-from…),
// porque no serviço isso rodaria com o poder da conta SYSTEM.
var extrasPermitidos = map[string]bool{
	"--dir-cache-time": true, "--bwlimit": true, "--buffer-size": true, "--transfers": true,
	"--checkers": true, "--poll-interval": true, "--attr-timeout": true, "--tpslimit": true,
	"--tpslimit-burst": true, "--read-only": true, "--no-modtime": true, "--no-checksum": true,
	"--file-perms": true, "--dir-perms": true, "--drive-chunk-size": true,
	"--drive-pacer-min-sleep": true, "--drive-pacer-burst": true, "--drive-acknowledge-abuse": true,
	"--drive-skip-gdocs": true, "--fast-list": true, "--use-mmap": true, "--low-level-retries": true,
	"--retries": true, "--timeout": true, "--contimeout": true,
}

func extrasServico(s string) ([]string, error) {
	args, err := separarArgs(s)
	if err != nil {
		return nil, err
	}
	esperaValor := false
	for _, a := range args {
		if strings.ContainsAny(a, "\"\r\n\x00") {
			return nil, errors.New("parâmetro extra com caractere proibido")
		}
		if !strings.HasPrefix(a, "-") {
			if !esperaValor {
				return nil, fmt.Errorf("valor solto nos parâmetros extras: %s", a)
			}
			esperaValor = false
			continue
		}
		nome, _, temIgual := strings.Cut(a, "=")
		if !extrasPermitidos[nome] && !strings.HasPrefix(nome, "--vfs-") {
			return nil, fmt.Errorf("o parâmetro %s não é aceito no modo serviço", nome)
		}
		esperaValor = !temIgual
	}
	return args, nil
}

// secaoDrive tira do rclone.conf do usuário só o login pedido e só as
// chaves necessárias, e recusa qualquer coisa que não seja Google Drive.
func secaoDrive(conf []byte, conta string) (string, error) {
	aceitas := map[string]bool{"type": true, "scope": true, "token": true, "client_id": true, "client_secret": true, "service_account_credentials": true}
	dentro, achou := false, false
	valores := map[string]string{}
	for _, l := range strings.Split(strings.ReplaceAll(string(conf), "\r\n", "\n"), "\n") {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "[") && strings.HasSuffix(t, "]") {
			dentro = t == "["+conta+"]"
			achou = achou || dentro
			continue
		}
		if !dentro || t == "" || strings.HasPrefix(t, "#") || strings.HasPrefix(t, ";") {
			continue
		}
		k, v, ok := strings.Cut(t, "=")
		if !ok {
			continue
		}
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		if aceitas[k] {
			valores[k] = v
		}
	}
	if !achou {
		return "", errors.New("o login dessa conta não está no arquivo do Rclone")
	}
	if valores["type"] != "drive" {
		return "", errors.New("o login dessa conta não é do Google Drive")
	}
	if valores["token"] == "" && valores["service_account_credentials"] == "" {
		return "", errors.New("o login dessa conta está sem o código de acesso")
	}
	var b strings.Builder
	b.WriteString("[" + conta + "]\n")
	for _, k := range []string{"type", "scope", "client_id", "client_secret", "token", "service_account_credentials"} {
		if v, ok := valores[k]; ok {
			b.WriteString(k + " = " + v + "\n")
		}
	}
	return b.String(), nil
}

// citarWin põe um argumento entre aspas do jeito que o Windows espera.
func citarWin(s string) string {
	if s == "" {
		return `""`
	}
	if !strings.ContainsAny(s, " \t\"") {
		return s
	}
	var b strings.Builder
	b.WriteByte('"')
	barras := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch c {
		case '\\':
			barras++
			b.WriteByte(c)
		case '"':
			for ; barras > 0; barras-- {
				b.WriteByte('\\')
			}
			b.WriteString(`\"`)
		default:
			barras = 0
			b.WriteByte(c)
		}
	}
	for ; barras > 0; barras-- {
		b.WriteByte('\\')
	}
	b.WriteByte('"')
	return b.String()
}

func juntarWin(args []string) string {
	q := make([]string, len(args))
	for i, a := range args {
		q[i] = citarWin(a)
	}
	return strings.Join(q, " ")
}

// argsServico devolve a linha de comando do serviço, já conferida.
func argsServico(p pedidoServico, rcloneExe, conf, cachePadrao, log string) ([]string, error) {
	extras, err := extrasServico(p.Extras)
	if err != nil {
		return nil, err
	}
	cache := p.Params["--cache-dir"]
	if cache == "" {
		cache = cachePadrao
	}
	nivel := p.Params["--log-level"]
	if nivel == "" {
		nivel = "INFO"
	}
	a := []string{rcloneExe, "mount", p.Conta + ":", p.Destino, "--config", conf, "--cache-dir", cache,
		"--log-file", log, "--log-level", nivel, "--log-file-max-size", "10M", "--log-file-max-backups", "2"}
	if p.Drive != "" {
		a = append(a, "--drive-team-drive", p.Drive)
	}
	if p.Pasta != "" {
		a = append(a, "--drive-root-folder-id", p.Pasta)
	}
	a = append(a, argsPerfil(p.Perfil, p.Params)...)
	a = append(a, argsParams(p.Params, "--cache-dir", "--log-file", "--log-level")...)
	nome := p.Nome
	if nome == "" {
		nome = "Drive"
	}
	a = append(a, "--volname", nome)
	if p.Rede {
		a = append(a, "--network-mode")
	}
	if p.Perfil != "leitura" {
		a = append(a, "-o", segurancaArquivos)
	}
	return append(a, extras...), nil
}

// mensagemServico traduz o código de saída da parte com poder de administrador.
func mensagemServico(codigo int) string {
	switch codigo {
	case 0:
		return ""
	case 1223:
		return "a permissão de administrador foi negada"
	case 2:
		return "o pedido do serviço veio com dado inválido"
	case 3:
		return "o Rclone do programa não confere com o oficial da versão testada; clique em Preparar para baixar de novo"
	case 4:
		return "o login dessa conta não pôde ser copiado para o serviço"
	case 5:
		return "não consegui proteger a pasta do serviço"
	case 6:
		return "o Windows recusou a criação do serviço"
	case 7:
		return "o serviço foi criado, mas o disco não montou; o serviço foi removido"
	case 8:
		return "não consegui parar e remover o serviço"
	case 9:
		return "falta o WinFsp, o componente do Windows que cria o disco"
	case 10:
		return "essa letra já está em uso neste computador"
	}
	return fmt.Sprintf("a parte com permissão de administrador terminou com erro (código %d)", codigo)
}
