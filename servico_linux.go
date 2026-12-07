package main

// Modo serviço no Linux: o disco sobe com o computador por um serviço do
// systemd, mesmo sem ninguém entrar (servidor). Como root, vira um serviço
// do sistema (/etc/systemd/system), visível para os outros usuários
// (--allow-other, para Plex/Jellyfin). Como usuário comum, vira um serviço
// do usuário (~/.config/systemd/user) e o "linger" do systemd faz ele subir
// no boot sem login.
//
// Mesma regra do Windows: desligar para E remove o serviço; e antes de criar
// o serviço o programa testa a montagem.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
	"time"
)

func modoServicoDisponivel() bool {
	_, err := exec.LookPath("systemctl")
	return err == nil
}

// servicoRestrito: no Linux o serviço roda com o mesmo usuário que o criou,
// então não há a lista curta de parâmetros do Windows.
func servicoRestrito() bool { return false }

func modoServico([]string) int { return 2 }

func comoRoot() bool { return os.Geteuid() == 0 }

func nomeUnidade(id string) string { return "baron-mount-" + id + ".service" }

func pastaUnidades() string {
	if comoRoot() {
		return "/etc/systemd/system"
	}
	// o systemd do usuário lê ~/.config/systemd/user, mesmo que o terminal
	// tenha outro XDG_CONFIG_HOME
	casa, err := os.UserHomeDir()
	if err != nil {
		casa = os.Getenv("HOME")
	}
	return filepath.Join(casa, ".config", "systemd", "user")
}

func arquivoUnidade(id string) string { return filepath.Join(pastaUnidades(), nomeUnidade(id)) }

func systemctl(args ...string) (string, error) {
	if !comoRoot() {
		args = append([]string{"--user"}, args...)
	}
	return rodarOculto(60*time.Second, "systemctl", args...)
}

func caminhoLogServico(id string) string { return caminhoLog(id) }

func servicoAtivo(m *Montagem) bool {
	if _, err := os.Stat(arquivoUnidade(m.ID)); err != nil {
		return false
	}
	out, _ := systemctl("is-active", nomeUnidade(m.ID))
	return strings.TrimSpace(out) == "active" && destinoMontado(m.Destino)
}

// citarSystemd põe um argumento do jeito que a linha ExecStart= espera.
func citarSystemd(s string) string {
	s = strings.NewReplacer("%", "%%", "$", "$$").Replace(s)
	if s != "" && !strings.ContainsAny(s, " \t\"'\\;") {
		return s
	}
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

func fusermount() string {
	for _, f := range []string{"fusermount3", "fusermount"} {
		if p, err := exec.LookPath(f); err == nil {
			return p
		}
	}
	return "fusermount"
}

// argsServicoLinux: a mesma linha da montagem normal, sem o controle remoto
// (no serviço ele não é usado) e com --allow-other quando roda como root.
func argsServicoLinux(m Montagem) ([]string, error) {
	args, err := argsMontagem(&m, caminhoLog(m.ID))
	if err != nil {
		return nil, err
	}
	var limpo []string
	for i := 0; i < len(args); i++ {
		if args[i] == "--rc" {
			continue
		}
		if args[i] == "--rc-addr" {
			i++
			continue
		}
		limpo = append(limpo, args[i])
	}
	if comoRoot() {
		limpo = append(limpo, "--allow-other")
	}
	return append([]string{caminhoRclone(), "--config", caminhoConf()}, limpo...), nil
}

func previaServico(m Montagem) ([]string, error) { return argsServicoLinux(m) }

func textoUnidade(m Montagem, args []string) string {
	partes := make([]string, len(args))
	for i, a := range args {
		partes[i] = citarSystemd(a)
	}
	alvo := "default.target"
	if comoRoot() {
		alvo = "multi-user.target"
	}
	return fmt.Sprintf(`[Unit]
Description=Baron Mount: %[1]s (%[2]s)
Wants=network-online.target
After=network-online.target

[Service]
Type=notify
ExecStartPre=-%[4]s -uz %[5]s
ExecStart=%[3]s
ExecStop=%[4]s -uz %[5]s
ExecStopPost=-%[4]s -uz %[5]s
Restart=on-failure
RestartSec=15

[Install]
WantedBy=%[6]s
`, limparNome(nomeDoDisco(&m)), m.Destino, strings.Join(partes, " "), fusermount(), citarSystemd(m.Destino), alvo)
}

// garantirLinger faz o serviço do usuário subir no boot, sem login.
func garantirLinger() error {
	if comoRoot() || os.Getenv("BARAO_SEM_LINGER") == "1" { // a variável é só para testes
		return nil
	}
	u, err := user.Current()
	if err != nil {
		return nil
	}
	out, _ := rodarOculto(10*time.Second, "loginctl", "show-user", u.Username, "-p", "Linger")
	if strings.TrimSpace(out) == "Linger=yes" {
		return nil
	}
	if _, err := rodarOculto(20*time.Second, "loginctl", "enable-linger", u.Username); err == nil {
		return nil
	}
	return errors.New("para o disco subir com o Linux sem ninguém entrar, rode uma vez no terminal: sudo loginctl enable-linger " + u.Username)
}

func iniciarServico(m Montagem) error {
	if !modoServicoDisponivel() {
		return errors.New("este Linux não tem o systemd, então o modo serviço não funciona aqui")
	}
	if err := garantirLinger(); err != nil {
		return err
	}
	if err := testarMontagem(m); err != nil {
		return fmt.Errorf("o teste de montagem falhou, então o serviço não foi criado: %w", err)
	}
	args, err := argsServicoLinux(m)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(pastaUnidades(), 0o755); err != nil {
		return errors.New("não consegui criar a pasta dos serviços do systemd")
	}
	if err := prepararDestino(m.Destino); err != nil {
		return err
	}
	_ = os.Remove(caminhoLog(m.ID))
	if err := os.WriteFile(arquivoUnidade(m.ID), []byte(textoUnidade(m, args)), 0o644); err != nil {
		return errors.New("não consegui gravar o serviço do systemd")
	}
	_, _ = systemctl("daemon-reload")
	if out, err := systemctl("enable", "--now", nomeUnidade(m.ID)); err != nil {
		_ = pararServico(m, true)
		return errors.New("o systemd recusou o serviço: " + resumoErro(out))
	}
	limite := time.Now().Add(40 * time.Second)
	for time.Now().Before(limite) {
		if servicoAtivo(&m) {
			return nil
		}
		time.Sleep(500 * time.Millisecond)
	}
	motivo := resumoErro(fimDoArquivo(caminhoLog(m.ID), 4000))
	_ = pararServico(m, true)
	return errors.New("o serviço foi criado, mas o disco não montou; o serviço foi removido: " + motivo)
}

// Se o Rclone cair, a pasta fica presa ("Transport endpoint is not
// connected") e o systemd não consegue montar de novo: por isso a unidade
// solta a pasta antes de cada tentativa (ExecStartPre) e depois de parar.

// pararServico para e remove o serviço (sempre os dois, como no Windows).
func pararServico(m Montagem, _ bool) error {
	unidade := arquivoUnidade(m.ID)
	if _, err := os.Stat(unidade); err != nil {
		return nil
	}
	_, _ = systemctl("disable", "--now", nomeUnidade(m.ID))
	if destinoMontado(m.Destino) {
		_, _ = rodarOculto(10*time.Second, fusermount(), "-uz", m.Destino)
	}
	if err := os.Remove(unidade); err != nil {
		return errors.New("não consegui parar e remover o serviço")
	}
	_, _ = systemctl("daemon-reload")
	_, _ = systemctl("reset-failed", nomeUnidade(m.ID))
	return nil
}

func rodarOculto(prazo time.Duration, nome string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), prazo)
	defer cancel()
	out, err := exec.CommandContext(ctx, nome, args...).CombinedOutput()
	return string(out), err
}
