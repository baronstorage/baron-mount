package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// nomeDoDisco é o nome que aparece no computador: o escolhido pelo usuário
// ou, se ele não escolheu, o nome do drive.
func nomeDoDisco(m *Montagem) string {
	if n := strings.TrimSpace(m.Nome); n != "" {
		return n
	}
	return m.DriveNome
}

// limparNome tira o que o Windows não aceita em nome de disco e corta em 28 letras.
func limparNome(s string) string {
	s = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`\/:*?"<>|`, r) || r < 32 {
			return -1
		}
		return r
	}, strings.TrimSpace(s))
	if r := []rune(s); len(r) > 28 {
		s = strings.TrimSpace(string(r[:28]))
	}
	return s
}

func pastaLogs() string { return filepath.Join(pastaApp(), "logs") }

func caminhoLog(id string) string { return filepath.Join(pastaLogs(), "disk-"+id+".log") }

// caminhoErro guarda o que o Rclone escreve antes de abrir o registro
// (por exemplo, quando não reconhece um parâmetro).
func caminhoErro(id string) string { return filepath.Join(pastaLogs(), "disk-"+id+".err") }

var reParamDesconhecido = regexp.MustCompile(`unknown (?:shorthand )?flag:? ([^\s]+(?: in [^\s]+)?)`)
var reParamInvalido = regexp.MustCompile(`invalid argument "([^"]*)" for "([^"]*)"`)

// motivoFalha junta o registro do disco e a saída de erro e devolve uma frase.
func motivoFalha(id, arqLog string) string { return motivoDe(caminhoErro(id), arqLog) }

func motivoDe(arqErro, arqLog string) string {
	b, _ := os.ReadFile(arqErro)
	if len(b) > 8000 {
		b = b[:8000]
	}
	saida := string(b)
	if m := reParamDesconhecido.FindStringSubmatch(saida); m != nil {
		return "o Rclone não reconhece o parâmetro " + strings.Trim(m[1], `'"`) + ". Confira os parâmetros extras."
	}
	if m := reParamInvalido.FindStringSubmatch(saida); m != nil {
		return "valor inválido (" + m[1] + ") no parâmetro " + m[2] + ". Confira os parâmetros extras."
	}
	registro := fimDoArquivo(arqLog, 4000)
	if strings.TrimSpace(registro) == "" {
		linha, _, _ := strings.Cut(strings.TrimSpace(saida), "\n")
		if linha != "" {
			return resumoErro(linha)
		}
	}
	return resumoErro(registro)
}

func portaLivre() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}

// separarArgs divide "a b "c d"" em [a b c d], respeitando aspas.
func separarArgs(s string) ([]string, error) {
	var out []string
	var cur strings.Builder
	aspas := rune(0)
	dentro := false
	for _, r := range s {
		switch {
		case aspas != 0:
			if r == aspas {
				aspas = 0
			} else {
				cur.WriteRune(r)
			}
		case r == '"' || r == '\'':
			aspas = r
			dentro = true
		case r == ' ' || r == '\t' || r == '\n' || r == '\r':
			if dentro {
				out = append(out, cur.String())
				cur.Reset()
				dentro = false
			}
		default:
			cur.WriteRune(r)
			dentro = true
		}
	}
	if aspas != 0 {
		return nil, errors.New("aspas abertas e não fechadas nos parâmetros")
	}
	if dentro {
		out = append(out, cur.String())
	}
	return out, nil
}

// Parâmetros que o programa controla; o usuário não pode repetir.
var extrasReservados = []string{"--config", "--rc", "--rc-addr", "--rc-user", "--rc-pass",
	"--rc-no-auth", "--log-file", "--daemon", "--drive-team-drive", "--drive-root-folder-id", "--volname"}

func validarExtras(s string) ([]string, error) {
	args, err := separarArgs(s)
	if err != nil {
		return nil, err
	}
	for _, a := range args {
		nome, _, _ := strings.Cut(a, "=")
		if p := parametroDoCatalogo(nome); p != nil {
			return nil, fmt.Errorf("o parâmetro %s tem caixinha própria (%s): use a caixinha", nome, p.Rotulo)
		}
		for _, r := range extrasReservados {
			if nome == r {
				return nil, fmt.Errorf("o parâmetro %s é definido pelo programa e não pode ser repetido", r)
			}
		}
	}
	return args, nil
}

// argsPerfil devolve os parâmetros do tipo de uso. Desde a 0.7.0 todos os
// tipos usam cache completo e guardam a lista de pastas por muito tempo
// (o Google avisa as mudanças a cada 15 s), porque com o padrão do Rclone o
// Windows Explorer travava em drive com muitas pastas e arquivos: ele abre o
// começo de cada arquivo para montar miniatura e ler a duração dos vídeos.
// Uma caixinha preenchida pela pessoa vale mais que o padrão daqui.
func argsPerfil(perfil string, params map[string]string) []string {
	var a []string
	if perfil == "leitura" {
		a = append(a, "--read-only")
	}
	a = append(a, "--vfs-cache-mode", "full")
	padrao := func(flag, valor string) {
		if params[flag] == "" {
			a = append(a, flag, valor)
		}
	}
	if perfil == "grandes" {
		padrao("--vfs-cache-max-size", "20G")
	} else {
		padrao("--vfs-cache-max-size", "10G")
	}
	padrao("--vfs-cache-max-age", "24h")
	if params["--dir-cache-time"] == "" && params["--poll-interval"] == "" {
		a = append(a, "--dir-cache-time", "1000h", "--poll-interval", "15s")
	}
	if params["--vfs-refresh"] == "" {
		a = append(a, "--vfs-refresh")
	}
	return a
}

func argsMontagem(m *Montagem, arqLog string) ([]string, error) {
	extras, err := validarExtras(m.Extras)
	if err != nil {
		return nil, err
	}
	nivel := m.Params["--log-level"]
	if nivel == "" {
		nivel = "INFO"
	}
	args := []string{"mount", m.Conta + ":", m.Destino,
		"--log-file", arqLog, "--log-level", nivel,
		"--rc", "--rc-addr", fmt.Sprintf("127.0.0.1:%d", m.RCPorta)}
	if m.DriveID != "" {
		args = append(args, "--drive-team-drive", m.DriveID)
	}
	if m.PastaID != "" { // o disco abre direto nessa pasta
		args = append(args, "--drive-root-folder-id", m.PastaID)
	}
	args = append(args, argsPerfil(m.Perfil, m.Params)...)
	args = append(args, argsParams(m.Params, "--log-file", "--log-level")...)
	args = append(args, argsDoSistema(m)...)
	args = append(args, extras...)
	return args, nil
}

func chamarRC(m *Montagem, caminho string, prazo time.Duration, resposta any) error {
	if m.RCPorta == 0 {
		return errors.New("sem porta")
	}
	req, _ := http.NewRequest("POST", fmt.Sprintf("http://127.0.0.1:%d/%s", m.RCPorta, caminho), bytes.NewReader([]byte("{}")))
	req.Header.Set("Content-Type", "application/json")
	req.SetBasicAuth("barao", m.RCSenha)
	c := &http.Client{Timeout: prazo}
	resp, err := c.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("status %d", resp.StatusCode)
	}
	if resposta != nil {
		return json.NewDecoder(resp.Body).Decode(resposta)
	}
	return nil
}

// montagemAtiva: o rclone deste disco responde e o destino existe.
func montagemAtiva(m *Montagem) bool {
	if m.Servico {
		return servicoAtivo(m)
	}
	if m.RCPorta == 0 {
		return false
	}
	if err := chamarRC(m, "rc/noop", 2*time.Second, nil); err != nil {
		return false
	}
	return destinoMontado(m.Destino)
}

// enviosPendentes conta os arquivos que ainda estão subindo para a nuvem.
func enviosPendentes(m *Montagem) int { e, _ := estatisticas(m); return e }

// estatisticas devolve os envios pendentes e o espaço usado pelo cache
// (-1 quando não dá para saber, como nos discos do modo serviço).
func estatisticas(m *Montagem) (int, int64) {
	var r struct {
		DiskCache *struct {
			BytesUsed         int64 `json:"bytesUsed"`
			UploadsInProgress int   `json:"uploadsInProgress"`
			UploadsQueued     int   `json:"uploadsQueued"`
		} `json:"diskCache"`
	}
	if err := chamarRC(m, "vfs/stats", 3*time.Second, &r); err != nil || r.DiskCache == nil {
		return 0, -1
	}
	return r.DiskCache.UploadsInProgress + r.DiskCache.UploadsQueued, r.DiskCache.BytesUsed
}

func fimDoLog(id string, maxBytes int64) string { return fimDoArquivo(caminhoLog(id), maxBytes) }

// caminhoLogDe devolve o registro do disco, conforme o modo dele.
func caminhoLogDe(m *Montagem) string {
	if m.Servico {
		return caminhoLogServico(m.ID)
	}
	if f := m.Params["--log-file"]; f != "" {
		return f
	}
	return novoOuAntigo(caminhoLog(m.ID), logAntigo(m.ID))
}

func fimDoArquivo(caminho string, maxBytes int64) string {
	f, err := os.Open(caminho)
	if err != nil {
		return ""
	}
	defer f.Close()
	st, _ := f.Stat()
	if st != nil && st.Size() > maxBytes {
		_, _ = f.Seek(-maxBytes, 2)
	}
	b := make([]byte, maxBytes)
	n, _ := f.Read(b)
	return string(b[:n])
}

// iniciarMontagem sobe o rclone do disco e espera ficar pronto.
// Quem chama NÃO segura estadoMu; a função grava o estado no fim.
func iniciarMontagem(id string) error {
	estadoMu.Lock()
	m := acharMontagem(id)
	if m == nil {
		estadoMu.Unlock()
		return errors.New("disco não encontrado")
	}
	if montagemAtiva(m) {
		estadoMu.Unlock()
		return nil
	}
	if m.Servico {
		copia := *m
		estadoMu.Unlock()
		return iniciarServico(copia)
	}
	if err := prepararDestino(m.Destino); err != nil {
		estadoMu.Unlock()
		return err
	}
	porta, err := portaLivre()
	if err != nil {
		estadoMu.Unlock()
		return err
	}
	m.RCPorta = porta
	m.RCSenha = aleatorio(16)
	removerLogsAntigos(id) // esta montagem grava no arquivo de nome novo
	arqLog := caminhoLogDe(m)
	args, err := argsMontagem(m, arqLog)
	if err != nil {
		estadoMu.Unlock()
		return err
	}
	copia := *m
	estadoMu.Unlock()

	_ = os.MkdirAll(pastaLogs(), 0o755)
	if arqLog == caminhoLog(id) {
		_ = os.Remove(arqLog) // registro novo a cada montagem (o arquivo escolhido pelo usuário não é apagado)
	}

	a := append([]string{"--config", caminhoConf()}, args...)
	cmd := exec.Command(caminhoRclone(), a...)
	cmd.Env = append(os.Environ(), "RCLONE_RC_USER=barao", "RCLONE_RC_PASS="+copia.RCSenha)
	if fErro, e := os.OpenFile(caminhoErro(id), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600); e == nil {
		cmd.Stderr = fErro
		defer fErro.Close() // o rclone fica com a própria cópia do arquivo aberto
	}
	esconder(cmd, true)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("não consegui iniciar o Rclone: %w", err)
	}
	copia.PID = cmd.Process.Pid
	terminou := make(chan struct{})
	go func() { _ = cmd.Wait(); close(terminou) }()

	estadoMu.Lock()
	if mm := acharMontagem(id); mm != nil {
		mm.PID, mm.RCPorta, mm.RCSenha = copia.PID, copia.RCPorta, copia.RCSenha
		_ = salvarEstado()
	}
	estadoMu.Unlock()

	limite := time.Now().Add(40 * time.Second)
	for time.Now().Before(limite) {
		select {
		case <-terminou:
			return errors.New("o disco não montou: " + motivoFalha(id, arqLog))
		case <-time.After(500 * time.Millisecond):
		}
		if montagemAtiva(&copia) {
			return nil
		}
	}
	// não ficou pronto a tempo: não deixa um rclone solto
	_ = chamarRC(&copia, "core/quit", 3*time.Second, nil)
	select {
	case <-terminou:
	case <-time.After(5 * time.Second):
		_ = cmd.Process.Kill()
	}
	return errors.New("o disco não ficou pronto em 40 segundos: " + motivoFalha(id, arqLog))
}

// pararMontagem pede ao rclone para encerrar (o disco some junto).
func pararMontagem(id string) error {
	estadoMu.Lock()
	m := acharMontagem(id)
	if m == nil {
		estadoMu.Unlock()
		return errors.New("disco não encontrado")
	}
	copia := *m
	estadoMu.Unlock()

	if copia.Servico {
		if err := pararServico(copia, false); err != nil {
			return err
		}
		if destinoMontado(copia.Destino) {
			return errors.New("o serviço foi removido, mas o disco continua aparecendo; feche os programas que usam arquivos dele")
		}
		return nil
	}
	if copia.RCPorta != 0 {
		_ = chamarRC(&copia, "core/quit", 3*time.Second, nil)
		limite := time.Now().Add(10 * time.Second)
		for time.Now().Before(limite) {
			if chamarRC(&copia, "rc/noop", time.Second, nil) != nil {
				break
			}
			time.Sleep(400 * time.Millisecond)
		}
	}
	if copia.PID != 0 && chamarRC(&copia, "rc/noop", time.Second, nil) == nil {
		// ainda responde: encerra à força, só se o processo for mesmo o rclone
		if processoEhRclone(copia.PID) {
			matarProcesso(copia.PID)
			time.Sleep(time.Second)
		}
	}
	limparDestino(copia.Destino)

	estadoMu.Lock()
	if mm := acharMontagem(id); mm != nil {
		mm.PID, mm.RCPorta, mm.RCSenha = 0, 0, ""
		_ = salvarEstado()
	}
	estadoMu.Unlock()
	if destinoMontado(copia.Destino) {
		return errors.New("o disco continua aparecendo; feche os programas que estão usando arquivos dele e tente de novo")
	}
	return nil
}

// iniciarAutomaticos é o modo --iniciar: roda no login do computador.
func iniciarAutomaticos(ctx context.Context) {
	estadoMu.Lock()
	var ids []string
	for _, m := range estado.Montagens {
		if m.Auto && !m.Servico { // disco de serviço sobe sozinho com o Windows
			ids = append(ids, m.ID)
		}
	}
	estadoMu.Unlock()
	for _, id := range ids {
		for tentativa := 0; tentativa < 8; tentativa++ {
			err := iniciarMontagem(id)
			if err == nil {
				registrar("início automático: disco %s montado", id)
				break
			}
			registrar("início automático: disco %s falhou (tentativa %d): %v", id, tentativa+1, err)
			select {
			case <-ctx.Done():
				return
			case <-time.After(20 * time.Second): // a internet pode não ter subido ainda
			}
		}
	}
}

// testarMontagem monta o disco por alguns segundos, do jeito normal e com os
// mesmos parâmetros, e desmonta. Usado antes de criar um serviço e pelo
// botão "Testar a montagem".
func testarMontagem(m Montagem) error {
	m.Servico = false
	if err := prepararDestino(m.Destino); err != nil {
		return err
	}
	porta, err := portaLivre()
	if err != nil {
		return err
	}
	m.RCPorta, m.RCSenha = porta, aleatorio(16)
	_ = os.MkdirAll(pastaLogs(), 0o755)
	arqLog := filepath.Join(pastaLogs(), "test-"+m.ID+".log")
	arqErro := filepath.Join(pastaLogs(), "test-"+m.ID+".err")
	_ = os.Remove(arqLog)
	args, err := argsMontagem(&m, arqLog)
	if err != nil {
		return err
	}
	cmd := exec.Command(caminhoRclone(), append([]string{"--config", caminhoConf()}, args...)...)
	cmd.Env = append(os.Environ(), "RCLONE_RC_USER=barao", "RCLONE_RC_PASS="+m.RCSenha)
	if f, e := os.OpenFile(arqErro, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600); e == nil {
		cmd.Stderr = f
		defer f.Close()
	}
	esconder(cmd, true)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("não consegui iniciar o Rclone: %w", err)
	}
	terminou := make(chan struct{})
	go func() { _ = cmd.Wait(); close(terminou) }()
	encerrar := func() {
		_ = chamarRC(&m, "core/quit", 3*time.Second, nil)
		select {
		case <-terminou:
		case <-time.After(8 * time.Second):
			_ = cmd.Process.Kill()
			<-terminou
		}
		limparDestino(m.Destino)
		for i := 0; i < 20 && destinoMontado(m.Destino); i++ {
			time.Sleep(500 * time.Millisecond)
		}
	}
	limite := time.Now().Add(40 * time.Second)
	for time.Now().Before(limite) {
		select {
		case <-terminou:
			return errors.New(motivoDe(arqErro, arqLog))
		case <-time.After(500 * time.Millisecond):
		}
		if chamarRC(&m, "rc/noop", 2*time.Second, nil) == nil && destinoMontado(m.Destino) {
			encerrar()
			registrar("teste de montagem do disco %s: ok", m.ID)
			return nil
		}
	}
	encerrar()
	return errors.New("não ficou pronto em 40 segundos: " + motivoDe(arqErro, arqLog))
}
