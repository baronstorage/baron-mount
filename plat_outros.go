//go:build !windows

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
)

const (
	nomeRclone = "rclone"
	sistema    = "linux"
)

func pastaApp() string {
	if p := os.Getenv("BARAO_PASTA"); p != "" {
		return p
	}
	base, _ := os.UserConfigDir()
	return escolherPasta(filepath.Join(base, nomePastaNova()), filepath.Join(base, pastaAntiga))
}

func nomePastaNova() string { return "baron-mount" }

// nomes usados até a 0.5.0, quando o programa se chamava Barão Montador
const (
	pastaAntiga = "barao-montador"
	exeAntigo   = ""
)

func removerInicioAntigo() {
	if base, err := os.UserConfigDir(); err == nil {
		_ = os.Remove(filepath.Join(base, "autostart", "barao-montador.desktop"))
	}
}

func zipRclone(v string) string {
	arq := "amd64"
	if runtime.GOARCH == "arm64" {
		arq = "arm64"
	}
	return fmt.Sprintf("rclone-%s-linux-%s.zip", v, arq)
}

func esconder(cmd *exec.Cmd, destacado bool) {
	if destacado {
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	}
}

func abrirJanela(url string) {
	if _, err := exec.LookPath("xdg-open"); err == nil {
		_ = exec.Command("xdg-open", url).Start()
	}
	fmt.Println("Abra no navegador:", url)
}

func idiomaDoSistema() string {
	for _, v := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if l := os.Getenv(v); l != "" {
			if strings.HasPrefix(strings.ToLower(l), "pt") {
				return "pt"
			}
			return "en"
		}
	}
	return "en"
}

func abrirNavegador(url string) error {
	return exec.Command("xdg-open", url).Start()
}

func abrirDestino(destino string) error {
	return exec.Command("xdg-open", destino).Start()
}

func destinosLivres() []string { return nil }

func destinoSugerido(nomeDrive string) string {
	casa, _ := os.UserHomeDir()
	limpo := strings.Map(func(r rune) rune {
		if r == '/' || r < 32 {
			return -1
		}
		return r
	}, nomeDrive)
	if limpo == "" {
		limpo = "Drive"
	}
	return filepath.Join(casa, "BaronMount", limpo)
}

func validarDestino(d string) error {
	if !filepath.IsAbs(d) {
		return errors.New("informe o caminho completo da pasta, começando com /")
	}
	if destinoMontado(d) {
		return errors.New("essa pasta já está sendo usada por outro disco")
	}
	if itens, err := os.ReadDir(d); err == nil && len(itens) > 0 {
		return errors.New("a pasta precisa estar vazia")
	}
	return nil
}

func prepararDestino(d string) error {
	if err := validarDestino(d); err != nil {
		return err
	}
	return os.MkdirAll(d, 0o755)
}

func limparDestino(d string) {
	if destinoMontado(d) {
		for _, f := range []string{"fusermount3", "fusermount"} {
			if _, err := exec.LookPath(f); err == nil {
				_ = exec.Command(f, "-u", d).Run()
				break
			}
		}
	}
}

func destinoMontado(d string) bool {
	b, err := os.ReadFile("/proc/mounts")
	if err != nil {
		return false
	}
	alvo := strings.ReplaceAll(filepath.Clean(d), " ", `\040`)
	for _, l := range strings.Split(string(b), "\n") {
		c := strings.Fields(l)
		if len(c) >= 2 && c[1] == alvo {
			return true
		}
	}
	return false
}

func argsDoSistema(*Montagem) []string { return nil }


func componenteNome() string { return "FUSE" }

func componenteOk() bool {
	for _, f := range []string{"fusermount3", "fusermount"} {
		if _, err := exec.LookPath(f); err == nil {
			return true
		}
	}
	return false
}

func instalarComponente(func(string)) error {
	return errors.New("falta o FUSE. No Ubuntu ou Debian, rode no terminal: sudo apt install fuse3")
}

func definirInicioAutomatico(ligado bool) error {
	base, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	arq := filepath.Join(base, "autostart", "baron-mount.desktop")
	if !ligado {
		_ = os.Remove(arq)
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(arq), 0o755); err != nil {
		return err
	}
	txt := "[Desktop Entry]\nType=Application\nName=Baron Mount\nExec=\"" + exe + "\" --autostart\nX-GNOME-Autostart-enabled=true\n"
	return os.WriteFile(arq, []byte(txt), 0o644)
}

func processoEhRclone(pid int) bool {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/comm", pid))
	return err == nil && strings.HasPrefix(strings.TrimSpace(string(b)), "rclone")
}

func matarProcesso(pid int) {
	if p, err := os.FindProcess(pid); err == nil {
		_ = p.Signal(syscall.SIGTERM)
	}
}

// Fora do Windows não há instalação: o programa roda de onde estiver.
const instalacaoPossivel = false

func versaoInstalada() string { return "" }

func instalarNoComputador() error { return errors.New("a instalação só existe no Windows") }

// removerInstalacao apaga a pasta do programa (só se for mesmo a dele).
// Sem "tudo" não há o que tirar: fora do Windows não há instalação.
func removerInstalacao(tudo bool) error {
	if !tudo {
		return nil
	}
	pasta := pastaApp()
	if b := filepath.Base(pasta); os.Getenv("BARAO_PASTA") == "" && b != nomePastaNova() && b != pastaAntiga {
		return nil
	}
	return os.RemoveAll(pasta)
}

// usuarioRoot: no Linux, o serviço de quem é root fica visível para todos.
func usuarioRoot() bool { return os.Geteuid() == 0 }
