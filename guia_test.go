package main

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestConferirChave(t *testing.T) {
	bomID, bomSeg := "123456789012-abc123def456ghi789.apps.googleusercontent.com", "GOCSPX-abcdefghijklmnopqrstuvwx"
	if err := conferirChave(bomID, bomSeg); err != nil {
		t.Fatalf("chave boa recusada: %v", err)
	}
	ruins := []struct{ id, seg, trecho string }{
		{"", bomSeg, "cole o ID"},
		{bomID, "", "cole o ID"},
		{bomSeg, bomID, "trocados"},
		{"123456789012-abc123", bomSeg, "termina em"},
		{bomID + " ", bomSeg, "espaços"},
		{"meu projeto.apps.googleusercontent.com", bomSeg, "espaços"},
		{"abc.apps.googleusercontent.com", bomSeg, "formato do Google"},
		{bomID, "curta", "incompleta"},
	}
	for _, r := range ruins {
		err := conferirChave(r.id, r.seg)
		if err == nil || !strings.Contains(err.Error(), r.trecho) {
			t.Errorf("conferirChave(%q, %q) = %v; esperava erro com %q", r.id, r.seg, err, r.trecho)
		}
		if err != nil && r.seg != "" && strings.Contains(err.Error(), r.seg) {
			t.Errorf("a mensagem mostra a chave secreta: %v", err)
		}
	}
}

func TestChaveDaContaESemSegredo(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("BARAO_PASTA", dir)
	conf := "[conta1]\ntype = drive\nscope = drive\ntoken = {}\n\n[conta2]\ntype = drive\nclient_id = 1-a.apps.googleusercontent.com\nclient_secret = GOCSPX-segredo-de-teste\ntoken = {}\n"
	if err := os.WriteFile(filepath.Join(dir, "rclone.conf"), []byte(conf), 0o600); err != nil {
		t.Fatal(err)
	}
	id, seg, err := chaveDaConta("conta2")
	if err != nil || id != "1-a.apps.googleusercontent.com" || seg != "GOCSPX-segredo-de-teste" {
		t.Fatalf("conta2: %q %q %v", id, seg, err)
	}
	if _, _, err := chaveDaConta("conta1"); err == nil {
		t.Error("conta1 não tem chave própria e devia dar erro")
	}
	if out := semSegredo("falhou com client_secret=GOCSPX-segredo-de-teste no pedido", seg); strings.Contains(out, seg) {
		t.Errorf("semSegredo deixou passar: %q", out)
	}
}

func TestMigrarNomesDeArquivo(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("BARAO_PASTA", dir)
	os.MkdirAll(filepath.Join(dir, "logs"), 0o755)
	escrever := func(nome, txt string) { os.WriteFile(filepath.Join(dir, nome), []byte(txt), 0o600) }
	escrever("estado.json", `{"contas":[{"nome":"conta1"}]}`)
	escrever("montador.log", "linha antiga\n")
	escrever("logs/disco-0a1b2c3d.log", "log")
	escrever("logs/disco-0a1b2c3d.erro", "erro")
	escrever("logs/teste-0a1b2c3d.log", "teste")
	migrarNomesDeArquivo()
	for _, n := range []string{"state.json", "baron-mount.log", "logs/disk-0a1b2c3d.log", "logs/disk-0a1b2c3d.err"} {
		if !existe(filepath.Join(dir, n)) {
			t.Errorf("faltou %s", n)
		}
	}
	for _, n := range []string{"estado.json", "montador.log", "logs/disco-0a1b2c3d.log", "logs/disco-0a1b2c3d.erro", "logs/teste-0a1b2c3d.log"} {
		if existe(filepath.Join(dir, n)) {
			t.Errorf("sobrou %s", n)
		}
	}
	// nunca passa por cima de um arquivo novo que já existe
	escrever("estado.json", "ANTIGO")
	migrarNomesDeArquivo()
	if b, _ := os.ReadFile(filepath.Join(dir, "state.json")); strings.Contains(string(b), "ANTIGO") {
		t.Error("o arquivo novo foi trocado pelo antigo")
	}
	// registro preso (não renomeado): continua sendo lido pelo nome antigo
	escrever("logs/disco-ffffffff.log", "em uso")
	m := Montagem{ID: "ffffffff"}
	if got := caminhoLogDe(&m); !strings.HasSuffix(got, "disco-ffffffff.log") {
		t.Errorf("devia ler o registro antigo: %s", got)
	}
	removerLogsAntigos("ffffffff")
	if got := caminhoLogDe(&m); !strings.HasSuffix(got, "disk-ffffffff.log") {
		t.Errorf("depois de limpar, usa o nome novo: %s", got)
	}
}

// Toda imagem citada pela tela existe embutida, nos dois idiomas, e a rota
// /guide/ só entrega as imagens do guia.
func TestImagensDoGuia(t *testing.T) {
	html, err := os.ReadFile("ui/index.html")
	if err != nil {
		t.Fatal(err)
	}
	nomes := regexp.MustCompile(`(?:img: '|data-guia=")([a-z]+-[0-9]+)`).FindAllStringSubmatch(string(html), -1)
	if len(nomes) < 16 {
		t.Fatalf("esperava as 16 imagens do guia na tela, achei %d", len(nomes))
	}
	for _, n := range nomes {
		for _, arq := range []string{n[1] + ".png", n[1] + "-en.png"} {
			r := httptest.NewRecorder()
			servirImagemGuia(r, httptest.NewRequest("GET", "/guide/"+arq, nil))
			if r.Code != 200 || r.Header().Get("Content-Type") != "image/png" || r.Body.Len() < 1000 {
				t.Errorf("/guide/%s: código %d, %d bytes", arq, r.Code, r.Body.Len())
			}
		}
	}
	for _, ruim := range []string{"../guia.go", "x.png", "project-1.svg", "project-1-pt.png", "%2e%2e/main.go"} {
		r := httptest.NewRecorder()
		servirImagemGuia(r, httptest.NewRequest("GET", "/guide/"+ruim, nil))
		if r.Code != 404 {
			t.Errorf("/guide/%s devia dar 404, deu %d", ruim, r.Code)
		}
	}
}
