package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIDDoLink(t *testing.T) {
	const id = "1AbCdEfGhIjKlMnOpQrStUvWxYz012345"
	bons := []string{
		"https://drive.google.com/drive/folders/" + id,
		"https://drive.google.com/drive/folders/" + id + "?usp=sharing",
		"https://drive.google.com/drive/u/1/folders/" + id + "?usp=drive_link",
		"https://drive.google.com/drive/mobile/folders/" + id,
		"https://drive.google.com/open?id=" + id,
		"https://drive.google.com/folderview?usp=sharing&id=" + id,
		"  " + id + "  ",
		"drive.google.com/drive/folders/" + id,
	}
	for _, l := range bons {
		if got, err := idDoLink(l); err != nil || got != id {
			t.Errorf("idDoLink(%q) = %q, %v", l, got, err)
		}
	}
	for _, l := range []string{"", "   ", "https://drive.google.com/drive/my-drive", "minha pasta", "https://exemplo.com/?id=curto", "--drive-root-folder-id x"} {
		if got, err := idDoLink(l); err == nil {
			t.Errorf("idDoLink(%q) devia falhar, deu %q", l, got)
		}
	}
}

// rcloneDeTeste cria um "rclone" que só responde ao que buscarPasta usa.
func rcloneDeTeste(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("BARAO_PASTA", dir)
	falso := filepath.Join(dir, "rclone-falso.sh")
	script := "#!/bin/sh\ncase \"$*\" in\n*\"backend drives\"*) echo '[{\"id\":\"0AAAdrive000Uk9PVA\",\"name\":\"Acervo\"}]';;\n*\"config dump\"*) echo '{\"conta1\":{\"type\":\"drive\",\"token\":\"{\\\"access_token\\\":\\\"TOKENFALSO\\\"}\"}}';;\nesac\n"
	if err := os.WriteFile(falso, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BARAO_RCLONE", falso)
}

func TestBuscarPasta(t *testing.T) {
	if sistema == "windows" {
		t.Skip("usa um rclone de mentira em shell")
	}
	rcloneDeTeste(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer TOKENFALSO" || r.URL.Query().Get("supportsAllDrives") != "true" {
			w.WriteHeader(401)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch strings.TrimPrefix(r.URL.Path, "/files/") {
		case "1PastaDoMeuDrive0000000":
			w.Write([]byte(`{"id":"1PastaDoMeuDrive0000000","name":"Ensaios 2026","mimeType":"application/vnd.google-apps.folder"}`))
		case "1PastaNoDriveEquipe0000":
			w.Write([]byte(`{"id":"1PastaNoDriveEquipe0000","name":"Casamentos","mimeType":"application/vnd.google-apps.folder","driveId":"0AAAdrive000Uk9PVA"}`))
		case "0AAAdrive000Uk9PVA":
			w.Write([]byte(`{"id":"0AAAdrive000Uk9PVA","name":"Drive","mimeType":"application/vnd.google-apps.folder","driveId":"0AAAdrive000Uk9PVA"}`))
		case "1AtalhoParaPasta0000000":
			w.Write([]byte(`{"id":"1AtalhoParaPasta0000000","name":"Atalho","mimeType":"application/vnd.google-apps.shortcut","shortcutDetails":{"targetId":"1PastaDoMeuDrive0000000","targetMimeType":"application/vnd.google-apps.folder"}}`))
		case "1UmArquivoQualquer00000":
			w.Write([]byte(`{"id":"1UmArquivoQualquer00000","name":"foto.jpg","mimeType":"image/jpeg"}`))
		default:
			w.WriteHeader(404)
			w.Write([]byte(`{"error":{"code":404}}`))
		}
	}))
	defer srv.Close()
	t.Setenv("BARAO_URL_ARQUIVO", srv.URL+"/files/")
	antes := urlArquivo
	defer func() { urlArquivo = antes }()

	casos := []struct{ link, pasta, drive, nome string }{
		{"https://drive.google.com/drive/folders/1PastaDoMeuDrive0000000?usp=sharing", "1PastaDoMeuDrive0000000", "", "Ensaios 2026"},
		{"https://drive.google.com/drive/u/0/folders/1PastaNoDriveEquipe0000", "1PastaNoDriveEquipe0000", "0AAAdrive000Uk9PVA", "Casamentos"},
		{"https://drive.google.com/drive/folders/0AAAdrive000Uk9PVA", "", "0AAAdrive000Uk9PVA", "Acervo"},
		{"1AtalhoParaPasta0000000", "1PastaDoMeuDrive0000000", "", "Ensaios 2026"},
	}
	for _, c := range casos {
		p, err := buscarPasta("conta1", c.link)
		if err != nil || p.PastaID != c.pasta || p.DriveID != c.drive || p.Nome != c.nome {
			t.Errorf("buscarPasta(%q) = %+v, %v", c.link, p, err)
		}
	}
	if _, err := buscarPasta("conta1", "https://drive.google.com/file/d/1UmArquivoQualquer00000/view"); err == nil || !strings.Contains(err.Error(), "arquivo") {
		t.Errorf("arquivo devia ser recusado: %v", err)
	}
	if _, err := buscarPasta("conta1", "https://drive.google.com/drive/folders/1NaoExisteNaoExiste0000"); err == nil || !strings.Contains(err.Error(), "não enxerga") {
		t.Errorf("pasta sem acesso devia dar o aviso certo: %v", err)
	}
}

func TestPastaNaLinhaDeMontagem(t *testing.T) {
	t.Setenv("BARAO_PASTA", t.TempDir())
	tem := func(args []string, flag, valor string) bool {
		for i := 0; i+1 < len(args); i++ {
			if args[i] == flag && args[i+1] == valor {
				return true
			}
		}
		return false
	}
	m := Montagem{ID: "0a1b2c3d", Conta: "conta1", DriveID: "0AAAdrive000Uk9PVA", PastaID: "1PastaNoDriveEquipe0000", Destino: "/tmp/x", Perfil: "padrao"}
	args, err := argsMontagem(&m, "/tmp/x.log")
	if err != nil || !tem(args, "--drive-root-folder-id", "1PastaNoDriveEquipe0000") || !tem(args, "--drive-team-drive", "0AAAdrive000Uk9PVA") {
		t.Errorf("montagem de pasta em drive de equipe: %v %v", args, err)
	}
	m.PastaID = ""
	if args, _ := argsMontagem(&m, "/tmp/x.log"); strings.Contains(strings.Join(args, " "), "root-folder") {
		t.Errorf("sem pasta não devia ter o parâmetro: %v", args)
	}
	if _, err := validarExtras("--drive-root-folder-id abc"); err == nil {
		t.Error("o usuário não pode repetir --drive-root-folder-id nos extras")
	}
	// modo serviço do Windows: a pasta passa pelo pedido e entra na linha
	p := pedidoServico{ID: "0a1b2c3d", Conta: "conta1", Drive: "0AAAdrive000Uk9PVA", Pasta: "1PastaNoDriveEquipe0000", Destino: "X:", Perfil: "padrao", Nome: "Casamentos"}
	l, err := argsServico(p, `C:\Program Files\BaronMount\rclone.exe`, `C:\c\rclone.conf`, `C:\c\cache`, `C:\c\s.log`)
	if err != nil || !tem(l, "--drive-root-folder-id", "1PastaNoDriveEquipe0000") {
		t.Errorf("serviço: %v %v", l, err)
	}
	if !strings.Contains(strings.Join(p.args(), " "), "pasta=1PastaNoDriveEquipe0000") {
		t.Errorf("pedido do serviço sem a pasta: %v", p.args())
	}
}
