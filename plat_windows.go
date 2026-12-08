//go:build windows

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	nomeRclone   = "rclone.exe"
	sistema      = "windows"
	nomeExeCopia = "BaronMount.exe"
	chaveRun     = `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`
	valorRun     = "BaronMount"
	// nomes usados até a 0.5.0, quando o programa se chamava Barão Montador
	pastaAntiga    = "BaraoMontador"
	valorRunAntigo = "BaraoMontador"
	exeAntigo      = "BaraoMontador.exe"
)

func pastaApp() string {
	if p := os.Getenv("BARAO_PASTA"); p != "" {
		return p
	}
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		base, _ = os.UserConfigDir()
	}
	return escolherPasta(filepath.Join(base, nomePastaNova()), filepath.Join(base, pastaAntiga))
}

func nomePastaNova() string { return "BaronMount" }

func removerInicioAntigo() {
	_, _ = rodarOculto(10*time.Second, "reg", "delete", chaveRun, "/v", valorRunAntigo, "/f")
}

func zipRclone(v string) string {
	arq := "amd64"
	if runtime.GOARCH == "arm64" {
		arq = "arm64"
	}
	return fmt.Sprintf("rclone-%s-windows-%s.zip", v, arq)
}

// esconder evita a janela preta; destacado deixa o processo vivo sozinho.
func esconder(cmd *exec.Cmd, destacado bool) {
	flags := uint32(0x08000000) // CREATE_NO_WINDOW
	if destacado {
		flags |= 0x00000200 // CREATE_NEW_PROCESS_GROUP
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: flags}
}

func rodarOculto(prazo time.Duration, nome string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), prazo)
	defer cancel()
	cmd := exec.CommandContext(ctx, nome, args...)
	esconder(cmd, false)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func abrirJanela(url string) {
	candidatos := []string{
		filepath.Join(os.Getenv("ProgramFiles(x86)"), `Microsoft\Edge\Application\msedge.exe`),
		filepath.Join(os.Getenv("ProgramFiles"), `Microsoft\Edge\Application\msedge.exe`),
	}
	for _, c := range candidatos {
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			cmd := exec.Command(c, "--app="+url, "--window-size=1280,860")
			if cmd.Start() == nil {
				return
			}
		}
	}
	_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}

// idiomaDoSistema: português se o Windows estiver em português; senão, inglês.
func idiomaDoSistema() string {
	r, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GetUserDefaultUILanguage").Call()
	if uint16(r)&0x3ff == 0x16 { // LANG_PORTUGUESE
		return "pt"
	}
	return "en"
}

// abrirNavegador abre um endereço no navegador padrão (fora da janela do programa).
func abrirNavegador(url string) error {
	return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}

func abrirDestino(destino string) error {
	return exec.Command("explorer.exe", destino+`\`).Start()
}

var reLetra = regexp.MustCompile(`^[D-Z]:$`)

func letrasEmUso() uint32 {
	r, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GetLogicalDrives").Call()
	return uint32(r)
}

// destinosLivres devolve as letras de D a Z que não estão em uso.
func destinosLivres() []string {
	uso := letrasEmUso()
	var livres []string
	for c := 'D'; c <= 'Z'; c++ {
		if uso&(1<<uint(c-'A')) == 0 {
			livres = append(livres, string(c)+":")
		}
	}
	return livres
}

func destinoSugerido(_ string) string {
	livres := destinosLivres()
	for _, pref := range []string{"X:", "Z:", "Y:", "W:", "V:"} {
		for _, l := range livres {
			if l == pref {
				return l
			}
		}
	}
	if len(livres) > 0 {
		return livres[len(livres)-1]
	}
	return ""
}

func validarDestino(d string) error {
	if !reLetra.MatchString(d) {
		return errors.New("escolha uma letra de D a Z")
	}
	if letrasEmUso()&(1<<uint(d[0]-'A')) != 0 {
		return fmt.Errorf("a letra %s já está em uso neste computador", d)
	}
	return nil
}

func prepararDestino(d string) error {
	if !reLetra.MatchString(d) {
		return errors.New("letra inválida")
	}
	if destinoMontado(d) {
		return fmt.Errorf("a letra %s já está em uso neste computador", d)
	}
	return nil
}

func limparDestino(string) {}

func destinoMontado(d string) bool {
	if len(d) != 2 {
		return false
	}
	return letrasEmUso()&(1<<uint(d[0]-'A')) != 0
}

func argsDoSistema(m *Montagem) []string {
	nome := limparNome(nomeDoDisco(m))
	if nome == "" {
		nome = "Drive"
	}
	args := []string{"--volname", nome}
	if m.Rede {
		args = append(args, "--network-mode")
	}
	return args
}

// ---------- WinFsp (o componente que cria discos no Windows) ----------

func componenteNome() string { return "WinFsp" }

func componenteOk() bool {
	for _, base := range []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles")} {
		if base == "" {
			continue
		}
		for _, dll := range []string{"winfsp-x64.dll", "winfsp-a64.dll", "winfsp-x86.dll"} {
			if _, err := os.Stat(filepath.Join(base, "WinFsp", "bin", dll)); err == nil {
				return true
			}
		}
	}
	out, err := rodarOculto(10*time.Second, "reg", "query", `HKLM\SOFTWARE\WOW6432Node\WinFsp`, "/v", "InstallDir")
	return err == nil && strings.Contains(out, "InstallDir")
}

func instalarComponente(passo func(string)) error {
	// 1ª tentativa: winget (já confere a origem e a integridade do pacote)
	if _, err := exec.LookPath("winget"); err == nil {
		passo("Instalando o WinFsp… O Windows vai pedir a sua permissão.")
		out, err := rodarOculto(10*time.Minute, "winget", "install", "--id", "WinFsp.WinFsp", "-e",
			"--silent", "--accept-source-agreements", "--accept-package-agreements", "--disable-interactivity")
		registrar("winget WinFsp: err=%v saída=%.600s", err, out)
		if componenteOk() {
			return nil
		}
	}
	// 2ª tentativa: instalador oficial, com conferência da assinatura digital
	passo("Baixando o instalador oficial do WinFsp…")
	txt, err := baixarTexto("https://api.github.com/repos/winfsp/winfsp/releases/latest")
	if err != nil {
		return fmt.Errorf("não consegui achar o instalador do WinFsp: %w", err)
	}
	var rel struct {
		Assets []struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.Unmarshal([]byte(txt), &rel); err != nil {
		return errors.New("resposta inesperada ao procurar o instalador do WinFsp")
	}
	url := ""
	for _, a := range rel.Assets {
		if strings.HasSuffix(strings.ToLower(a.Name), ".msi") &&
			strings.HasPrefix(a.URL, "https://github.com/winfsp/winfsp/releases/download/") {
			url = a.URL
		}
	}
	if url == "" {
		return errors.New("o instalador do WinFsp não foi encontrado na página oficial")
	}
	msi := filepath.Join(pastaApp(), "bin", "winfsp.msi")
	_ = os.MkdirAll(filepath.Dir(msi), 0o755)
	defer os.Remove(msi)
	if _, err := baixarArquivo(url, msi, func(p string) { passo("Baixando o instalador oficial do WinFsp… " + p) }); err != nil {
		return fmt.Errorf("falha ao baixar o WinFsp: %w", err)
	}
	passo("Conferindo a assinatura digital do instalador…")
	ps := `$s = Get-AuthenticodeSignature -LiteralPath $env:BARAO_MSI; "$($s.Status)|$($s.SignerCertificate.Subject)"`
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "powershell", "-NoProfile", "-NonInteractive", "-Command", ps)
	cmd.Env = append(os.Environ(), "BARAO_MSI="+msi)
	esconder(cmd, false)
	out, err := cmd.Output()
	assin := strings.TrimSpace(string(out))
	registrar("assinatura WinFsp: %q err=%v", assin, err)
	if err != nil || !strings.HasPrefix(assin, "Valid|") || !strings.Contains(strings.ToLower(assin), "navimatics") {
		return errors.New("a assinatura digital do instalador do WinFsp não pôde ser confirmada; nada foi instalado")
	}
	passo("Instalando o WinFsp… O Windows vai pedir a sua permissão.")
	out2, err := rodarOculto(10*time.Minute, "msiexec", "/i", msi, "/passive", "/norestart")
	registrar("msiexec WinFsp: err=%v saída=%.300s", err, out2)
	if !componenteOk() {
		return errors.New("o WinFsp não foi instalado (a permissão foi negada ou a instalação falhou)")
	}
	return nil
}

// ---------- iniciar com o Windows ----------

// copiaFixa deixa uma cópia do programa na pasta dele, para o início
// automático não depender de onde o usuário guardou o arquivo baixado.
func copiaFixa() string {
	eu, err := os.Executable()
	if err != nil {
		return ""
	}
	destino := filepath.Join(pastaApp(), nomeExeCopia)
	if strings.EqualFold(eu, destino) {
		return destino
	}
	in, err := os.Open(eu)
	if err != nil {
		return eu
	}
	defer in.Close()
	tmp := destino + ".novo"
	out, err := os.Create(tmp)
	if err != nil {
		return eu
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(tmp)
		return eu
	}
	out.Close()
	if err := os.Rename(tmp, destino); err != nil {
		os.Remove(tmp)
		if _, e := os.Stat(destino); e == nil {
			return destino // cópia anterior em uso: serve
		}
		return eu
	}
	return destino
}

func definirInicioAutomatico(ligado bool) error {
	if !ligado {
		_, _ = rodarOculto(10*time.Second, "reg", "delete", chaveRun, "/v", valorRun, "/f")
		return nil
	}
	exe := copiaFixa()
	if exe == "" {
		return errors.New("não achei o caminho do programa")
	}
	out, err := rodarOculto(10*time.Second, "reg", "add", chaveRun, "/v", valorRun, "/t", "REG_SZ",
		"/d", `"`+exe+`" --autostart`, "/f")
	if err != nil {
		return fmt.Errorf("não consegui ligar o início automático: %s", strings.TrimSpace(out))
	}
	return nil
}

func processoEhRclone(pid int) bool {
	out, err := rodarOculto(10*time.Second, "tasklist", "/FI", "PID eq "+strconv.Itoa(pid), "/FO", "CSV", "/NH")
	return err == nil && strings.Contains(strings.ToLower(out), "rclone.exe")
}

func matarProcesso(pid int) {
	_, _ = rodarOculto(10*time.Second, "taskkill", "/PID", strconv.Itoa(pid), "/F")
}

func usuarioRoot() bool { return false }
