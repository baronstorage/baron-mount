package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var restoPortugues = regexp.MustCompile(`(?i)[ãõçáéíóúâêô]|\b(o|de|da|não|um|uma|que|para|com|sem|nesse|essa|esse|está|foi|pasta|disco|conta|arquivo|parâmetro|caixinha)\b`)

func TestTraducaoDasMensagens(t *testing.T) {
	definirIdioma("en")
	defer definirIdioma("")
	// todas as mensagens do código que chegam à tela
	chamada := regexp.MustCompile(`(?:errors\.New\(|fmt\.Errorf\(|erro\(w, \d+,|passo\(|t\.passo\()\s*"((?:[^"\\]|\\.)*)"`)
	verbo := regexp.MustCompile(`%[-+# 0-9.]*[a-zA-Z]`)
	arquivos, _ := filepath.Glob("*.go")
	n := 0
	for _, f := range arquivos {
		if strings.HasSuffix(f, "_test.go") || f == "i18n.go" {
			continue
		}
		b, _ := os.ReadFile(f)
		for _, m := range chamada.FindAllStringSubmatch(string(b), -1) {
			msg := verbo.ReplaceAllString(m[1], "X:")
			// o ".com" do endereço do Google não é a palavra "com"
			if out := tr(msg); restoPortugues.MatchString(strings.ReplaceAll(out, ".apps.googleusercontent.com", "")) {
				t.Errorf("%s: ficou em português: %q -> %q", f, msg, out)
			}
			n++
		}
	}
	for i := 0; i < 12; i++ {
		if out := tr(mensagemServico([]int{1223, 2, 3, 4, 5, 6, 7, 8, 9, 10, 99, 0}[i])); restoPortugues.MatchString(out) {
			t.Errorf("mensagemServico: %q", out)
		}
	}
	for _, bruto := range []string{"winfsp", "invalid_grant", "deleted_client", "access_denied", "address already in use",
		"no such host", "mountpoint is already", "is not empty", "user rate limit", "shared drive not found",
		"invalid_grant: Invalid grant: account not found", "insufficientPermissions", ""} {
		if out := tr(resumoErro(bruto)); restoPortugues.MatchString(out) {
			t.Errorf("resumoErro(%q): %q", bruto, out)
		}
	}
	for _, p := range catalogo {
		for _, s := range []string{p.Rotulo, p.Ajuda} {
			if out := tr(s); restoPortugues.MatchString(out) {
				t.Errorf("catálogo: %q -> %q", s, out)
			}
		}
	}
	for _, g := range gruposParams {
		if out := tr(g.Nome); restoPortugues.MatchString(out) || (out == g.Nome && g.Nome != "Cache") {
			t.Errorf("grupo: %q -> %q", g.Nome, out)
		}
	}
	// mensagens montadas de várias partes, como saem de verdade
	compostas := map[string]string{
		"A mudança não funcionou e foi desfeita: o disco não montou: o Rclone não reconhece o parâmetro --x. Confira os parâmetros extras.": "The change did not work and was undone: the disk did not mount: Rclone does not recognize the parameter --x. Check the extra parameters.",
		"o parâmetro --buffer-size tem caixinha própria (Memória por arquivo aberto): use a caixinha":                                       "the parameter --buffer-size has its own box (Memory per open file): use the box",
		"Envios ao mesmo tempo: valor não aceito (oito). Exemplo do que se espera: 8":                                                       "Simultaneous uploads: value not accepted (oito). Example of what is expected: 8",
		"a letra X: já está em uso neste computador":                                                                                        "drive letter X: is already in use on this computer",
		"Arquivo de registro não pode ser usado no modo serviço":                                                                            "Log file cannot be used in service mode",
		"Baixando o Rclone v1.76.0… 45%":                                                                                                    "Downloading Rclone v1.76.0… 45%",
		"o disco não montou: valor inválido (abc) no parâmetro --transfers. Confira os parâmetros extras.":                                  "the disk did not mount: invalid value (abc) in parameter --transfers. Check the extra parameters.",
	}
	for pt, en := range compostas {
		if out := tr(pt); out != en {
			t.Errorf("composta:\n  %q\n  saiu    %q\n  esperado %q", pt, out, en)
		}
	}
	if trNome("Meu Drive") != "My Drive" || trNome("Conta Google 3") != "Google account 3" || trNome("Meu Drive antigo") != "Meu Drive antigo" {
		t.Error("trNome errado")
	}
	definirIdioma("pt")
	if tr("pedido inválido") != "pedido inválido" || trNome("Meu Drive") != "Meu Drive" {
		t.Error("em português não devia traduzir")
	}
	t.Logf("%d mensagens conferidas", n)
}
