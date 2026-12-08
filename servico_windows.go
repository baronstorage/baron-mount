//go:build windows

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

var (
	pastaServicoUmaVez sync.Once
	pastaServicoValor  string
	reProgramFiles     = regexp.MustCompile(`ProgramFilesDir\s+REG_SZ\s+(.+)`)
	reEstadoServico    = regexp.MustCompile(`\b[1-7]\s+(STOPPED|START_PENDING|STOP_PENDING|RUNNING|CONTINUE_PENDING|PAUSE_PENDING|PAUSED)\b`)
)

// pastaServico fica dentro de "Arquivos de Programas": só administrador
// grava ali, então ninguém troca o rclone.exe nem o login do serviço.
// O caminho vem do registro do Windows, não de variável de ambiente.
// servicoRestrito: no Windows o serviço roda como SYSTEM, então os
// parâmetros passam pela lista curta (ver servico.go).
func servicoRestrito() bool { return true }

func pastaServico() string {
	pastaServicoUmaVez.Do(func() {
		base := ""
		if out, err := rodarOculto(10*time.Second, "reg", "query", `HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion`, "/v", "ProgramFilesDir"); err == nil {
			if m := reProgramFiles.FindStringSubmatch(out); m != nil {
				base = strings.TrimSpace(m[1])
			}
		}
		if base == "" || !filepath.IsAbs(base) {
			base = os.Getenv("ProgramFiles")
		}
		pastaServicoValor = filepath.Join(base, "BaronMount")
	})
	return pastaServicoValor
}

// Até a 0.9.0 as pastas e os registros do modo serviço tinham nome em
// português (servico\ID, logs\servico-ID.log, logs\instalador.log). Os
// serviços criados naquela época continuam apontando para esses caminhos,
// então o programa segue achando os dois; o que é criado agora usa os nomes
// em inglês.
const (
	dirServicosNome   = "service"
	dirServicosAntigo = "servico"
)

func logServicoNovo(id string) string {
	return filepath.Join(pastaServico(), "logs", "service-"+id+".log")
}

func logServicoAntigo(id string) string {
	return filepath.Join(pastaServico(), "logs", "servico-"+id+".log")
}

// caminhoLogServico é o registro a LER: o novo, ou o antigo enquanto o
// serviço ainda for um criado pela versão antiga.
func caminhoLogServico(id string) string {
	return novoOuAntigo(logServicoNovo(id), logServicoAntigo(id))
}

// servicoEstado devolve RUNNING, STOPPED etc., ou "" se o serviço não existe.
func servicoEstado(id string) string {
	out, err := rodarOculto(15*time.Second, "sc.exe", "query", nomeServico(id))
	if err != nil {
		return ""
	}
	if m := reEstadoServico.FindStringSubmatch(out); m != nil {
		return m[1]
	}
	return ""
}

func servicoAtivo(m *Montagem) bool {
	return servicoEstado(m.ID) == "RUNNING" && destinoMontado(m.Destino)
}

func modoServicoDisponivel() bool { return true }

// ---------- lado do programa comum (sem poder de administrador) ----------

// elevar roda este mesmo programa com permissão de administrador (o Windows
// pergunta ao usuário) e devolve o código de saída.
func elevar(args ...string) int {
	exe, err := os.Executable()
	if err != nil {
		return 2
	}
	ps := `try { $p = Start-Process -FilePath $env:BM_EXE -ArgumentList $env:BM_ARGS -Verb RunAs -Wait -PassThru; exit $p.ExitCode } catch { exit 1223 }`
	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", ps)
	cmd.Env = append(os.Environ(), "BM_EXE="+exe, "BM_ARGS="+juntarWin(append([]string{"--service"}, args...)))
	esconder(cmd, false)
	if err := cmd.Run(); err != nil {
		var sai *exec.ExitError
		if errors.As(err, &sai) {
			return sai.ExitCode()
		}
		return 2
	}
	return 0
}

func iniciarServico(m Montagem) error {
	if rcloneProprioAtual() != "" {
		return errors.New("o modo serviço só funciona com o Rclone baixado pelo programa. Em Configurações, volte ao Rclone do programa")
	}
	if _, err := os.Stat(caminhoRcloneBaixado()); err != nil {
		return errors.New("o Rclone do programa ainda não foi baixado; clique em Preparar")
	}
	if _, err := extrasServico(m.Extras); err != nil {
		return err
	}
	p := pedidoServico{ID: m.ID, Conta: m.Conta, Drive: m.DriveID, Pasta: m.PastaID, Destino: m.Destino, Perfil: m.Perfil,
		Nome: limparNome(nomeDoDisco(&m)), Params: m.Params, Extras: m.Extras,
		Conf: caminhoConf(), Rclone: caminhoRcloneBaixado(), Rede: m.Rede}
	// antes de pedir permissão de administrador, monta do jeito normal por
	// alguns segundos com os mesmos parâmetros: se não montar, não cria serviço
	if err := testarMontagem(m); err != nil {
		return fmt.Errorf("o teste de montagem falhou, então o serviço não foi criado: %w", err)
	}
	codigo := elevar(append([]string{"instalar"}, p.args()...)...)
	if codigo != 0 {
		msg := mensagemServico(codigo)
		if codigo == 7 {
			msg += ": " + resumoErro(fimDoArquivo(caminhoLogServico(m.ID), 4000))
		}
		return errors.New(msg)
	}
	limite := time.Now().Add(20 * time.Second)
	for time.Now().Before(limite) {
		if servicoAtivo(&m) {
			return nil
		}
		time.Sleep(500 * time.Millisecond)
	}
	return errors.New("o serviço foi criado, mas o disco não apareceu: " + resumoErro(fimDoArquivo(caminhoLogServico(m.ID), 4000)))
}

// pararServico para o serviço e o remove (os dois, sempre: só parar deixa o
// Windows em estado ruim). apagar também elimina o login e o cache do serviço.
func pararServico(m Montagem, apagar bool) error {
	if servicoEstado(m.ID) == "" && !apagar {
		return nil
	}
	a := "0"
	if apagar {
		a = "1"
	}
	if codigo := elevar("remover", "id="+m.ID, "apagar="+a); codigo != 0 {
		return errors.New(mensagemServico(codigo))
	}
	limite := time.Now().Add(15 * time.Second)
	for time.Now().Before(limite) && destinoMontado(m.Destino) {
		time.Sleep(500 * time.Millisecond)
	}
	return nil
}

// ---------- lado com poder de administrador ----------

func registrarServico(formato string, args ...any) {
	dir := filepath.Join(pastaServico(), "logs")
	_ = os.MkdirAll(dir, 0o755)
	renomearSeDer(filepath.Join(dir, "instalador.log"), filepath.Join(dir, "installer.log"))
	f, err := os.OpenFile(filepath.Join(dir, "installer.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s %s\n", time.Now().Format("2006-01-02 15:04:05"), fmt.Sprintf(formato, args...))
}

func arquivoComum(p string) bool {
	st, err := os.Lstat(p)
	return err == nil && st.Mode().IsRegular()
}

func pastaComum(p string) bool {
	st, err := os.Lstat(p)
	return err == nil && st.IsDir() && st.Mode()&(os.ModeSymlink|os.ModeIrregular) == 0
}

func removerServicoDoWindows(id string) bool {
	nome := nomeServico(id)
	if servicoEstado(id) == "" {
		return true
	}
	_, _ = rodarOculto(30*time.Second, "sc.exe", "stop", nome)
	limite := time.Now().Add(40 * time.Second)
	for time.Now().Before(limite) {
		if e := servicoEstado(id); e == "STOPPED" || e == "" {
			break
		}
		time.Sleep(time.Second)
	}
	out, err := rodarOculto(30*time.Second, "sc.exe", "delete", nome)
	registrarServico("sc delete %s: err=%v %s", nome, err, strings.TrimSpace(out))
	limite = time.Now().Add(15 * time.Second)
	for time.Now().Before(limite) {
		if servicoEstado(id) == "" {
			return true
		}
		time.Sleep(time.Second)
	}
	return servicoEstado(id) == ""
}

// modoServico é chamado quando o programa é aberto com "--servico ...",
// já com permissão de administrador. Devolve o código de saída.
func modoServico(args []string) int {
	if len(args) == 0 {
		return 2
	}
	switch args[0] {
	case "instalar":
		return instalarServico(args[1:])
	case "remover":
		m, err := lerChaves(args[1:])
		if err != nil || !reIDDisco.MatchString(m["id"]) {
			return 2
		}
		ok := removerServicoDoWindows(m["id"])
		if m["apagar"] == "1" {
			apagarPastasDoServico(m["id"])
		}
		registrarServico("remover %s: ok=%v apagar=%s", m["id"], ok, m["apagar"])
		if !ok {
			return 8
		}
		return 0
	}
	return 2
}

// apagarPastasDoServico apaga a pasta e os registros do serviço de um disco,
// nos nomes novos e nos antigos, e tira a pasta antiga quando fica vazia.
func apagarPastasDoServico(id string) {
	base := pastaServico()
	for _, nome := range []string{dirServicosNome, dirServicosAntigo} {
		if dir := filepath.Join(base, nome, id); pastaComum(dir) {
			_ = os.RemoveAll(dir)
		}
	}
	_ = os.Remove(logServicoNovo(id))
	_ = os.Remove(logServicoAntigo(id))
	_ = os.Remove(filepath.Join(base, dirServicosAntigo)) // só sai se estiver vazia
}

func instalarServico(args []string) int {
	p, err := lerPedidoServico(args)
	if err != nil {
		registrarServico("pedido recusado: %v", err)
		return 2
	}
	if !componenteOk() {
		return 9
	}
	if !arquivoComum(p.Rclone) || !arquivoComum(p.Conf) {
		registrarServico("origem não é arquivo comum")
		return 2
	}
	// 1. o rclone.exe tem de ser exatamente o oficial da versão testada
	if h, err := hashArquivo(p.Rclone); err != nil || h != hashRcloneWinAmd64 {
		registrarServico("rclone de origem não confere: %s err=%v", h, err)
		return 3
	}
	base := pastaServico()
	dirServicos := filepath.Join(base, dirServicosNome)
	dirDisco := filepath.Join(dirServicos, p.ID)
	dirCache := filepath.Join(dirDisco, "cache")
	for _, d := range []string{base, filepath.Join(base, "logs"), dirServicos} {
		if err := os.MkdirAll(d, 0o755); err != nil || !pastaComum(d) {
			registrarServico("pasta %s: err=%v", d, err)
			return 5
		}
	}
	// 2. a pasta dos logins fica só para SYSTEM e Administradores
	// (S-1-5-18 e S-1-5-32-544: funciona em Windows de qualquer idioma)
	if out, err := rodarOculto(60*time.Second, "icacls", dirServicos, "/inheritance:r",
		"/grant:r", "*S-1-5-18:(OI)(CI)F", "/grant:r", "*S-1-5-32-544:(OI)(CI)F"); err != nil {
		registrarServico("icacls falhou: %v %s", err, strings.TrimSpace(out))
		return 5
	}
	for _, d := range []string{dirDisco, dirCache} {
		if err := os.MkdirAll(d, 0o700); err != nil || !pastaComum(d) {
			registrarServico("pasta %s: err=%v", d, err)
			return 5
		}
	}
	// 3. se já existe serviço deste disco, sai primeiro
	if servicoEstado(p.ID) != "" && !removerServicoDoWindows(p.ID) {
		return 8
	}
	// sobra de um serviço deste disco criado pela versão antiga (nomes em português)
	if antiga := filepath.Join(base, dirServicosAntigo, p.ID); pastaComum(antiga) {
		_ = os.RemoveAll(antiga)
	}
	_ = os.Remove(logServicoAntigo(p.ID))
	_ = os.Remove(filepath.Join(base, dirServicosAntigo)) // só sai se estiver vazia
	if destinoMontado(p.Destino) {
		return 10
	}
	// 4. rclone.exe para a pasta protegida
	rcloneExe := filepath.Join(base, "rclone.exe")
	if h, _ := hashArquivo(rcloneExe); h != hashRcloneWinAmd64 {
		if err := copiarArquivo(p.Rclone, rcloneExe); err != nil {
			registrarServico("copiar rclone: %v", err)
			return 3
		}
		if h, _ := hashArquivo(rcloneExe); h != hashRcloneWinAmd64 {
			return 3
		}
	}
	// 5. só o login desta conta, e só se for do Google Drive
	bruto, err := os.ReadFile(p.Conf)
	if err != nil || len(bruto) > 4<<20 {
		return 4
	}
	secao, err := secaoDrive(bruto, p.Conta)
	if err != nil {
		registrarServico("login recusado: %v", err)
		return 4
	}
	conf := filepath.Join(dirDisco, "rclone.conf")
	if err := os.WriteFile(conf, []byte(secao), 0o600); err != nil {
		registrarServico("gravar login: %v", err)
		return 4
	}
	if d := p.Params["--cache-dir"]; d != "" {
		if err := os.MkdirAll(d, 0o755); err != nil {
			registrarServico("pasta do cache: %v", err)
			return 2
		}
	}
	// 6. cria e inicia o serviço
	log := logServicoNovo(p.ID)
	_ = os.Remove(log)
	linha, err := argsServico(p, rcloneExe, conf, dirCache, log)
	if err != nil {
		return 2
	}
	nome := nomeServico(p.ID)
	out, err := rodarOculto(60*time.Second, "sc.exe", "create", nome, "binPath=", juntarWin(linha),
		"start=", "auto", "obj=", "LocalSystem", "DisplayName=", "Baron Mount "+p.Destino+" ("+p.ID+")")
	if err != nil {
		registrarServico("sc create falhou: %v %s", err, strings.TrimSpace(out))
		return 6
	}
	_, _ = rodarOculto(30*time.Second, "sc.exe", "config", nome, "start=", "delayed-auto")
	_, _ = rodarOculto(30*time.Second, "sc.exe", "description", nome, "Mounts a drive as disk "+p.Destino+" (Baron Mount). To turn it off, use Baron Mount.")
	_, _ = rodarOculto(30*time.Second, "sc.exe", "failure", nome, "reset=", "86400", "actions=", "restart/60000/restart/60000/restart/60000")
	out, err = rodarOculto(60*time.Second, "sc.exe", "start", nome)
	registrarServico("sc start %s: err=%v %s", nome, err, strings.TrimSpace(out))
	limite := time.Now().Add(40 * time.Second)
	for time.Now().Before(limite) {
		e := servicoEstado(p.ID)
		if e == "RUNNING" && destinoMontado(p.Destino) {
			registrarServico("serviço %s montou %s", nome, p.Destino)
			return 0
		}
		if e == "STOPPED" || e == "" {
			break
		}
		time.Sleep(time.Second)
	}
	// não montou: não deixa serviço quebrado para trás
	registrarServico("serviço %s não montou; removendo", nome)
	removerServicoDoWindows(p.ID)
	return 7
}

// previaServico mostra a linha de comando que o serviço vai usar.
func previaServico(m Montagem) ([]string, error) {
	p := pedidoServico{ID: m.ID, Conta: m.Conta, Drive: m.DriveID, Pasta: m.PastaID, Destino: m.Destino, Perfil: m.Perfil,
		Nome: limparNome(nomeDoDisco(&m)), Params: m.Params, Extras: m.Extras, Rede: m.Rede}
	base := pastaServico()
	return argsServico(p, filepath.Join(base, "rclone.exe"), filepath.Join(base, dirServicosNome, m.ID, "rclone.conf"),
		filepath.Join(base, dirServicosNome, m.ID, "cache"), logServicoNovo(m.ID))
}
