package main

// Montar uma pasta pelo link: a pessoa cola o link de uma pasta do Google
// Drive e o disco abre direto nela (parâmetro --drive-root-folder-id do
// Rclone). Serve para pasta do Meu Drive, de um drive de equipe ou
// compartilhada com a conta.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
)

var urlArquivo = "https://www.googleapis.com/drive/v3/files/"

var (
	reIDSolto   = regexp.MustCompile(`^[A-Za-z0-9_\-]{10,80}$`)
	reIDNoLink  = regexp.MustCompile(`/(?:folders|d)/([A-Za-z0-9_\-]{10,80})`)
	rePastaTipo = "application/vnd.google-apps.folder"
)

// idDoLink tira o ID do que a pessoa colou: o link da pasta (nos formatos
// que o Google usa) ou o próprio ID.
func idDoLink(texto string) (string, error) {
	texto = strings.TrimSpace(texto)
	if texto == "" {
		return "", errors.New("cole o link da pasta")
	}
	if reIDSolto.MatchString(texto) {
		return texto, nil
	}
	if m := reIDNoLink.FindStringSubmatch(texto); m != nil {
		return m[1], nil
	}
	if u, err := url.Parse(texto); err == nil {
		if id := u.Query().Get("id"); reIDSolto.MatchString(id) {
			return id, nil
		}
	}
	return "", errors.New("não achei a pasta nesse link; abra a pasta no Google Drive e copie o endereço inteiro")
}

// PastaDrive é o que o Google informou sobre o link colado.
type PastaDrive struct {
	PastaID string `json:"pastaId"` // vazio quando o link é a raiz de um drive de equipe
	DriveID string `json:"driveId"` // drive de equipe onde a pasta está; vazio = Meu Drive ou compartilhada
	Nome    string `json:"nome"`
}

// tokenDaConta devolve o código de acesso que o Rclone guarda, já renovado.
// Ele é usado na hora e não é gravado nem registrado.
func tokenDaConta(ctx context.Context, conta string) (string, error) {
	if _, err := listarDrives(conta); err != nil { // também renova o acesso, se venceu
		return "", err
	}
	out, err := rcloneCmd(ctx, "config", "dump").Output()
	if err != nil {
		return "", errors.New("não consegui ler a configuração do Rclone")
	}
	var conf map[string]map[string]any
	if err := json.Unmarshal(out, &conf); err != nil {
		return "", errors.New("configuração do Rclone em formato inesperado")
	}
	if robo, _ := conf[conta]["service_account_credentials"].(string); robo != "" {
		escopo, _ := conf[conta]["scope"].(string)
		return tokenRobo(ctx, robo, escopo)
	}
	bruto, _ := conf[conta]["token"].(string)
	var tok struct {
		AccessToken string `json:"access_token"`
	}
	if json.Unmarshal([]byte(bruto), &tok) != nil || tok.AccessToken == "" {
		return "", errors.New("login sem código de acesso")
	}
	return tok.AccessToken, nil
}

// buscarPasta pergunta ao Google o que é o link: confere se a conta enxerga,
// se é mesmo uma pasta, pega o nome e descobre se fica num drive de equipe.
func buscarPasta(conta, link string) (PastaDrive, error) {
	var p PastaDrive
	id, err := idDoLink(link)
	if err != nil {
		return p, err
	}
	if u := os.Getenv("BARAO_URL_ARQUIVO"); u != "" { // só para teste
		urlArquivo = u
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	token, err := tokenDaConta(ctx, conta)
	if err != nil {
		return p, err
	}
	for volta := 0; volta < 2; volta++ { // a segunda volta segue um atalho
		req, _ := http.NewRequestWithContext(ctx, "GET", urlArquivo+url.PathEscape(id)+
			"?supportsAllDrives=true&fields=id,name,mimeType,driveId,shortcutDetails(targetId,targetMimeType)", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := clienteHTTP.Do(req)
		if err != nil {
			return p, errors.New("sem conexão com a internet (ou o Google não respondeu).")
		}
		var r struct {
			ID, Name, MimeType, DriveID string
			ShortcutDetails             struct{ TargetID, TargetMimeType string }
		}
		errJSON := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&r)
		resp.Body.Close()
		switch {
		case resp.StatusCode == 404:
			return p, errors.New("esta conta Google não enxerga essa pasta; confira o link e se a pasta foi compartilhada com esta conta")
		case resp.StatusCode == 403:
			return p, errors.New("o Google não deixou esta conta abrir essa pasta")
		case resp.StatusCode != 200:
			return p, fmt.Errorf("o Google respondeu %d", resp.StatusCode)
		case errJSON != nil:
			return p, errors.New("resposta do Google que não entendi")
		}
		if r.MimeType == "application/vnd.google-apps.shortcut" && r.ShortcutDetails.TargetMimeType == rePastaTipo &&
			reIDSolto.MatchString(r.ShortcutDetails.TargetID) && volta == 0 {
			id = r.ShortcutDetails.TargetID
			continue
		}
		if r.MimeType != rePastaTipo {
			return p, errors.New("esse link é de um arquivo, não de uma pasta")
		}
		if !reDriveID.MatchString(r.DriveID) {
			return p, errors.New("resposta do Google que não entendi")
		}
		p = PastaDrive{PastaID: id, DriveID: r.DriveID, Nome: strings.TrimSpace(r.Name)}
		if r.DriveID != "" && r.DriveID == id { // o link é a raiz de um drive de equipe
			p.PastaID = ""
			p.Nome = "Drive de equipe"
			if ds, err := listarDrives(conta); err == nil {
				for _, d := range ds {
					if d.ID == id {
						p.Nome = d.Nome
					}
				}
			}
		}
		if p.Nome == "" {
			p.Nome = "Pasta do Drive"
		}
		return p, nil
	}
	return p, errors.New("esse link é de um arquivo, não de uma pasta")
}
