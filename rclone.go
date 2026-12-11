package main

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

const baseDownloads = "https://downloads.rclone.org"

// versaoRcloneTestada é a única versão do Rclone que o programa instala.
const versaoRcloneTestada = "v1.76.0"

var (
	rcloneProprio   string
	rcloneProprioMu sync.RWMutex
)

func definirRcloneProprio(p string) {
	rcloneProprioMu.Lock()
	rcloneProprio = p
	rcloneProprioMu.Unlock()
}

func rcloneProprioAtual() string {
	rcloneProprioMu.RLock()
	defer rcloneProprioMu.RUnlock()
	return rcloneProprio
}

var (
	pastaRclone   string
	pastaRcloneMu sync.RWMutex
)

func definirPastaRclone(p string) {
	pastaRcloneMu.Lock()
	pastaRclone = p
	pastaRcloneMu.Unlock()
}

func pastaRclonePadrao() string { return filepath.Join(pastaApp(), "bin") }

// dirRclone é a pasta onde fica o Rclone baixado pelo programa.
func dirRclone() string {
	pastaRcloneMu.RLock()
	defer pastaRcloneMu.RUnlock()
	if pastaRclone != "" {
		return pastaRclone
	}
	return pastaRclonePadrao()
}

func caminhoRcloneBaixado() string { return filepath.Join(dirRclone(), nomeRclone) }

// validarPastaRclone aceita uma pasta fixa para o Rclone. Recusa Downloads e
// a pasta temporária, de onde arquivos costumam sumir.
func validarPastaRclone(informada string) (string, error) {
	p := strings.Trim(strings.TrimSpace(informada), `"`)
	if p == "" || !filepath.IsAbs(p) {
		return "", errors.New("informe o caminho completo da pasta")
	}
	p = filepath.Clean(p)
	baixo := strings.ToLower(p)
	proibidas := []string{os.TempDir()}
	if casa, err := os.UserHomeDir(); err == nil {
		proibidas = append(proibidas, filepath.Join(casa, "Downloads"))
	}
	for _, d := range proibidas {
		d = strings.ToLower(filepath.Clean(d))
		if d != "" && d != "." && (baixo == d || strings.HasPrefix(baixo, d+string(filepath.Separator))) {
			return "", errors.New("não use a pasta Downloads nem a pasta temporária: arquivos ali costumam ser apagados. Escolha uma pasta fixa")
		}
	}
	if err := os.MkdirAll(p, 0o755); err != nil {
		return "", errors.New("não consegui criar essa pasta")
	}
	teste := filepath.Join(p, ".barao-teste")
	if err := os.WriteFile(teste, []byte("ok"), 0o600); err != nil {
		return "", errors.New("sem permissão para gravar nessa pasta")
	}
	_ = os.Remove(teste)
	return p, nil
}

// moverRclone leva o Rclone baixado para a pasta nova, confere a cópia e
// só então apaga o antigo.
func moverRclone(nova string) error {
	velho := caminhoRcloneBaixado()
	destino := filepath.Join(nova, nomeRclone)
	if strings.EqualFold(filepath.Clean(velho), filepath.Clean(destino)) {
		return nil
	}
	if _, err := os.Stat(velho); err != nil {
		return nil // ainda não baixado: só muda a pasta
	}
	h1, err := hashArquivo(velho)
	if err != nil {
		return err
	}
	if err := copiarArquivo(velho, destino); err != nil {
		return fmt.Errorf("não consegui copiar o Rclone para a pasta nova: %w", err)
	}
	_ = os.Chmod(destino, 0o755)
	if h2, err := hashArquivo(destino); err != nil || h2 != h1 {
		_ = os.Remove(destino)
		return errors.New("a cópia do Rclone na pasta nova não confere; nada foi mudado")
	}
	_ = os.Remove(velho)
	return nil
}

func hashArquivo(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func copiarArquivo(origem, destino string) error {
	in, err := os.Open(origem)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := destino + ".novo"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, destino)
}

func caminhoRclone() string {
	if p := os.Getenv("BARAO_RCLONE"); p != "" { // só para teste
		return p
	}
	if p := rcloneProprioAtual(); p != "" {
		return p
	}
	return caminhoRcloneBaixado()
}

// conferirRclone aceita a pasta ou o arquivo do Rclone que a pessoa já tem,
// roda "version" nele e devolve o caminho do executável e a versão.
func conferirRclone(informado string) (string, string, error) {
	p := strings.Trim(strings.TrimSpace(informado), `"`)
	if p == "" || !filepath.IsAbs(p) {
		return "", "", errors.New("informe o caminho completo da pasta onde está o Rclone")
	}
	if st, err := os.Stat(p); err == nil && st.IsDir() {
		p = filepath.Join(p, nomeRclone)
	}
	st, err := os.Stat(p)
	if err != nil || st.IsDir() {
		return "", "", fmt.Errorf("não achei o arquivo %s nesse lugar", nomeRclone)
	}
	if !strings.EqualFold(filepath.Base(p), nomeRclone) {
		return "", "", fmt.Errorf("o arquivo precisa se chamar %s", nomeRclone)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, p, "version")
	esconder(cmd, false)
	out, err := cmd.Output()
	linha, _, _ := strings.Cut(string(out), "\n")
	linha = strings.TrimSpace(linha)
	if err != nil || !strings.HasPrefix(linha, "rclone v") {
		return "", "", errors.New("esse arquivo não respondeu como o Rclone")
	}
	return p, strings.TrimPrefix(linha, "rclone "), nil
}

// ---------- e-mail da conta ----------

var urlSobre = "https://www.googleapis.com/drive/v3/about?fields=user(emailAddress)"

// emailDaConta pergunta ao Google de quem é o login guardado. Usa o mesmo
// acesso que o Rclone já tem; o código de acesso não é gravado nem registrado.
func emailDaConta(conta string) (string, error) {
	if u := os.Getenv("BARAO_URL_SOBRE"); u != "" { // só para teste
		urlSobre = u
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	token, err := tokenDaConta(ctx, conta)
	if err != nil {
		return "", err
	}
	req, _ := http.NewRequestWithContext(ctx, "GET", urlSobre, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := clienteHTTP.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("o Google respondeu %d", resp.StatusCode)
	}
	var r struct {
		User struct {
			Email string `json:"emailAddress"`
		} `json:"user"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&r); err != nil {
		return "", err
	}
	if len(r.User.Email) > 254 || !strings.Contains(r.User.Email, "@") {
		return "", errors.New("o Google não informou o e-mail")
	}
	return r.User.Email, nil
}

func caminhoConf() string { return filepath.Join(pastaApp(), "rclone.conf") }

func rcloneCmd(ctx context.Context, args ...string) *exec.Cmd {
	a := append([]string{"--config", caminhoConf()}, args...)
	cmd := exec.CommandContext(ctx, caminhoRclone(), a...)
	esconder(cmd, false)
	return cmd
}

func rcloneInstalado() bool {
	st, err := os.Stat(caminhoRclone())
	return err == nil && !st.IsDir()
}

func versaoRclone() string {
	if !rcloneInstalado() {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	out, err := rcloneCmd(ctx, "version").Output()
	if err != nil {
		return ""
	}
	linha, _, _ := strings.Cut(string(out), "\n")
	return strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(linha), "rclone "))
}

var clienteHTTP = &http.Client{Timeout: 10 * time.Minute}

func baixarTexto(url string) (string, error) {
	resp, err := clienteHTTP.Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("%s respondeu %d", url, resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	return string(b), err
}

// baixarArquivo grava a URL em destino e devolve o SHA-256 do que baixou.
func baixarArquivo(url, destino string, progresso func(string)) (string, error) {
	resp, err := clienteHTTP.Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("%s respondeu %d", url, resp.StatusCode)
	}
	f, err := os.Create(destino)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	total := resp.ContentLength
	var lido int64
	buf := make([]byte, 256<<10)
	ultimo := time.Now()
	for {
		n, er := resp.Body.Read(buf)
		if n > 0 {
			if _, ew := f.Write(buf[:n]); ew != nil {
				return "", ew
			}
			h.Write(buf[:n])
			lido += int64(n)
			if progresso != nil && time.Since(ultimo) > 400*time.Millisecond {
				ultimo = time.Now()
				if total > 0 {
					progresso(fmt.Sprintf("%d%%", lido*100/total))
				} else {
					progresso(fmt.Sprintf("%d MB", lido>>20))
				}
			}
		}
		if er == io.EOF {
			break
		}
		if er != nil {
			return "", er
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// baixarRclone busca a versão atual no site oficial, confere o SHA-256
// publicado e extrai só o executável para a pasta do programa.
func baixarRclone(passo func(string)) error {
	// Versão fixa, de propósito: as perguntas do "rclone config" mudam de uma
	// versão para outra. O programa só baixa a versão com que foi testado;
	// para subir de versão, testar o login e a montagem e trocar a constante.
	v := versaoRcloneTestada
	passo("Preparando o download do Rclone " + v + "…")
	nomeZip := zipRclone(v)

	somas, err := baixarTexto(baseDownloads + "/" + v + "/SHA256SUMS")
	if err != nil {
		return fmt.Errorf("não consegui baixar a lista de conferência do Rclone: %w", err)
	}
	esperado := ""
	for _, l := range strings.Split(somas, "\n") {
		c := strings.Fields(l)
		if len(c) == 2 && c[1] == nomeZip {
			esperado = strings.ToLower(c[0])
		}
	}
	if esperado == "" {
		return fmt.Errorf("o arquivo %s não está na lista de conferência do Rclone", nomeZip)
	}

	definirRcloneProprio("") // baixar = voltar a usar o Rclone do programa
	if err := os.MkdirAll(dirRclone(), 0o755); err != nil {
		return err
	}
	tmpZip := filepath.Join(dirRclone(), "rclone-download.zip")
	defer os.Remove(tmpZip)
	obtido, err := baixarArquivo(baseDownloads+"/"+v+"/"+nomeZip, tmpZip, func(p string) {
		passo("Baixando o Rclone " + v + "… " + p)
	})
	if err != nil {
		return fmt.Errorf("falha ao baixar o Rclone: %w", err)
	}
	if obtido != esperado {
		return errors.New("o arquivo do Rclone não confere com a lista oficial; nada foi instalado")
	}

	passo("Instalando o Rclone…")
	zr, err := zip.OpenReader(tmpZip)
	if err != nil {
		return err
	}
	defer zr.Close()
	for _, f := range zr.File {
		if filepath.Base(f.Name) != nomeRclone || f.FileInfo().IsDir() {
			continue
		}
		in, err := f.Open()
		if err != nil {
			return err
		}
		defer in.Close()
		tmp := filepath.Join(dirRclone(), nomeRclone+".novo")
		out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
		if err != nil {
			return err
		}
		if _, err := io.Copy(out, io.LimitReader(in, 500<<20)); err != nil {
			out.Close()
			return err
		}
		out.Close()
		return os.Rename(tmp, caminhoRcloneBaixado())
	}
	return errors.New("o pacote do Rclone veio sem o executável")
}

// ---------- configuração de conta (modo automático do rclone) ----------

type perguntaRclone struct {
	State  string `json:"State"`
	Option *struct {
		Name    string `json:"Name"`
		Help    string `json:"Help"`
		Default any    `json:"Default"`
	} `json:"Option"`
	Error string `json:"Error"`
}

var reLinkLogin = regexp.MustCompile(`https?://127\.0\.0\.1:\d+/auth\?state=[A-Za-z0-9_\-\.]+`)

// rodarPergunta executa um passo do "rclone config" e devolve a próxima
// pergunta. Enquanto roda, procura o endereço de login que o rclone imprime.
func rodarPergunta(ctx context.Context, t *Tarefa, args ...string) (*perguntaRclone, error) {
	cmd := rcloneCmd(ctx, args...)
	var saida bytes.Buffer
	cmd.Stdout = &saida
	errPipe, err := cmd.StderrPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	var ultimas []string
	sc := bufio.NewScanner(errPipe)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		l := sc.Text()
		if link := reLinkLogin.FindString(l); link != "" {
			t.definirLogin(link)
			continue // o link tem um código de sessão: não vai para o registro
		}
		ultimas = append(ultimas, l)
		if len(ultimas) > 8 {
			ultimas = ultimas[1:]
		}
	}
	errEspera := cmd.Wait()
	if ctx.Err() != nil {
		return nil, errors.New("cancelado ou tempo esgotado esperando o login no Google")
	}
	if errEspera != nil {
		return nil, fmt.Errorf("o Rclone recusou a configuração: %s", resumoErro(strings.Join(ultimas, "\n")))
	}
	var p perguntaRclone
	if err := json.Unmarshal(saida.Bytes(), &p); err != nil {
		return nil, fmt.Errorf("resposta do Rclone que não entendi: %.200s", saida.String())
	}
	return &p, nil
}

// criarConta faz o login no Google e grava o remoto. modo: embutida,
// padrao (chave compartilhada do rclone), propria (id e segredo do usuário)
// ou robo (conta de serviço: segredo é o JSON dela, sem login no navegador).
// escopo: escopoTotal ou escopoLeitura.
func criarConta(ctx context.Context, t *Tarefa, nome, modo, id, segredo, escopo string) error {
	err := criarContaRclone(ctx, t, nome, modo, id, segredo, escopo)
	if err != nil && segredo != "" { // a chave secreta nunca aparece em mensagem de erro
		return errors.New(semSegredo(err.Error(), segredo))
	}
	return err
}

func criarContaRclone(ctx context.Context, t *Tarefa, nome, modo, id, segredo, escopo string) error {
	args := []string{"config", "create", nome, "drive", "scope=" + escopoRclone(escopo)}
	switch {
	case modo == "robo":
		args = append(args, "service_account_credentials="+segredo)
	case id != "":
		args = append(args, "client_id="+id, "client_secret="+segredo)
	}
	args = append(args, "--non-interactive")

	if modo == "robo" {
		t.passo("Guardando a conta de serviço…")
	} else {
		t.passo("Preparando o login…")
	}
	p, err := rodarPergunta(ctx, t, args...)
	for i := 0; i < 15; i++ {
		if err != nil {
			return err
		}
		if p.Error != "" {
			return errors.New("o Rclone respondeu: " + p.Error)
		}
		if p.State == "" || p.Option == nil {
			return nil // terminou
		}
		var resposta string
		switch p.Option.Name {
		case "config_shared_client_id":
			if modo != "padrao" {
				return errors.New("o Rclone pediu confirmação da chave padrão, mas ela não foi escolhida")
			}
			resposta = "true"
		case "config_is_local":
			resposta = "true"
			t.passo("Abrindo o navegador para você entrar na conta Google…")
		case "config_refresh_token":
			resposta = "true"
		case "config_change_team_drive":
			resposta = "false" // o drive de equipe é escolhido depois, por montagem
		default:
			resposta = fmt.Sprint(p.Option.Default)
			if p.Option.Default == nil {
				resposta = ""
			}
		}
		p, err = rodarPergunta(ctx, t, "config", "update", nome, "--continue",
			"--state", p.State, "--result", resposta, "--non-interactive")
	}
	return errors.New("o Rclone fez perguntas demais; configuração interrompida")
}

func apagarConta(nome string) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	_ = rcloneCmd(ctx, "config", "delete", nome).Run()
}

type DriveEquipe struct {
	ID   string `json:"id"`
	Nome string `json:"name"`
}

func listarDrives(conta string) ([]DriveEquipe, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := rcloneCmd(ctx, "backend", "drives", conta+":")
	var errBuf bytes.Buffer
	cmd.Stderr = &errBuf
	out, err := cmd.Output()
	if err != nil {
		return nil, errors.New(resumoErro(errBuf.String()))
	}
	var ds []DriveEquipe
	if err := json.Unmarshal(out, &ds); err != nil {
		return nil, fmt.Errorf("resposta do Rclone que não entendi: %.200s", string(out))
	}
	return ds, nil
}

// resumoErro troca as mensagens mais comuns do rclone por uma frase que
// um leigo entende; o texto original continua no registro.
func resumoErro(bruto string) string {
	b := strings.ToLower(bruto)
	switch {
	case strings.Contains(b, "winfsp"):
		return "falta o WinFsp, o componente do Windows que cria o disco. Volte à tela inicial e clique em Preparar."
	case strings.Contains(b, "account not found"), strings.Contains(b, "invalid jwt signature"):
		return "o Google não reconhece esta conta de serviço: o robô ou a chave dele foram apagados no Google Cloud. Crie uma chave nova (JSON) e conecte de novo."
	case strings.Contains(b, "insufficientpermissions"), strings.Contains(b, "insufficient permission"), strings.Contains(b, "insufficient authentication scopes"):
		return "esta conta foi conectada como somente leitura: ela não pode alterar nem apagar nada no drive."
	case strings.Contains(b, "invalid_grant"), strings.Contains(b, "invalid authentication"), strings.Contains(b, "error 401"):
		return "o Google não aceitou o login guardado. Remova a conta e entre de novo."
	case strings.Contains(b, "deleted_client"), strings.Contains(b, "invalid_client"), strings.Contains(b, "unauthorized_client"):
		return "a chave de acesso do Google usada não é válida (ou foi desligada). Se a chave é sua, confira se o ID do cliente e a chave secreta foram copiados da mesma credencial."
	case strings.Contains(b, "access_denied"):
		return "o acesso foi negado na tela do Google. Se a chave é sua, confira se o app foi publicado (passo 5 do guia da chave)."
	case strings.Contains(b, "accessnotconfigured"), strings.Contains(b, "has not been used in project"), strings.Contains(b, "service_disabled"):
		return "a API do Google Drive não está ativada no seu projeto do Google Cloud. Refaça o passo 2 do guia da chave, espere um minuto e tente de novo."
	case strings.Contains(b, "address already in use"), strings.Contains(b, "only one usage of each socket"):
		return "já existe um login do Rclone aberto neste computador. Feche-o e tente de novo."
	case strings.Contains(b, "no such host"), strings.Contains(b, "dial tcp"), strings.Contains(b, "network is unreachable"):
		return "sem conexão com a internet (ou o Google não respondeu)."
	case strings.Contains(b, "mountpoint") && strings.Contains(b, "already"):
		return "esse destino já está em uso por outro disco."
	case strings.Contains(b, "directory already mounted"), strings.Contains(b, "is not empty"):
		return "esse destino já está em uso ou a pasta não está vazia."
	case strings.Contains(b, "user rate limit"), strings.Contains(b, "ratelimitexceeded"):
		return "o Google limitou os pedidos desta chave por agora. Espere alguns minutos."
	case strings.Contains(b, "file not found") && strings.Contains(b, "team"), strings.Contains(b, "shared drive not found"):
		return "essa conta não enxerga mais esse drive de equipe."
	}
	linhas := strings.Split(strings.TrimSpace(bruto), "\n")
	ultima := strings.TrimSpace(linhas[len(linhas)-1])
	if ultima == "" {
		return "erro sem mensagem do Rclone"
	}
	if len(ultima) > 300 {
		ultima = ultima[:300]
	}
	return ultima
}
