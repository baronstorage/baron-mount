package main

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func roboDeTeste(t *testing.T, tokenURI string) (string, *rsa.PrivateKey) {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, _ := x509.MarshalPKCS8PrivateKey(k)
	p := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
	j, _ := json.MarshalIndent(map[string]string{
		"type": "service_account", "project_id": "teste-123", "private_key_id": "abc",
		"private_key": p, "client_email": "robo@teste-123.iam.gserviceaccount.com",
		"token_uri": tokenURI,
	}, "", "  ")
	return string(j), k
}

func TestValidarRobo(t *testing.T) {
	j, _ := roboDeTeste(t, "https://oauth2.googleapis.com/token")
	compacto, email, err := validarRobo("\ufeff" + j + "\n")
	if err != nil {
		t.Fatal(err)
	}
	if email != "robo@teste-123.iam.gserviceaccount.com" {
		t.Errorf("e-mail: %q", email)
	}
	if strings.Contains(compacto, "\n") || !strings.Contains(compacto, `\n`) {
		t.Errorf("o JSON tem de ficar numa linha só, com as quebras da chave escapadas")
	}
	ruins := map[string]string{
		"vazio":          "",
		"não é JSON":     "oi",
		"tipo errado":    strings.Replace(j, "service_account", "authorized_user", 1),
		"sem e-mail":     strings.Replace(j, "robo@teste-123.iam.gserviceaccount.com", "", 1),
		"chave ruim":     strings.Replace(j, "PRIVATE KEY", "COISA", -1),
		"fora do google": strings.Replace(j, "https://oauth2.googleapis.com/token", "https://ladrao.example/token", 1),
	}
	for nome, s := range ruins {
		if _, _, err := validarRobo(s); err == nil {
			t.Errorf("%s: deveria recusar", nome)
		}
	}
}

func TestTokenRobo(t *testing.T) {
	var pub *rsa.PublicKey
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		partes := strings.Split(r.Form.Get("assertion"), ".")
		if r.Form.Get("grant_type") != "urn:ietf:params:oauth:grant-type:jwt-bearer" || len(partes) != 3 {
			w.WriteHeader(400)
			return
		}
		ass, _ := base64.RawURLEncoding.DecodeString(partes[2])
		h := sha256.Sum256([]byte(partes[0] + "." + partes[1]))
		if rsa.VerifyPKCS1v15(pub, crypto.SHA256, h[:], ass) != nil {
			w.WriteHeader(400)
			_, _ = w.Write([]byte(`{"error":"invalid_grant","error_description":"Invalid JWT Signature."}`))
			return
		}
		corpo, _ := base64.RawURLEncoding.DecodeString(partes[1])
		var c map[string]any
		_ = json.Unmarshal(corpo, &c)
		if c["scope"] != "https://www.googleapis.com/auth/drive.readonly" || c["iss"] != "robo@teste-123.iam.gserviceaccount.com" {
			w.WriteHeader(400)
			return
		}
		_, _ = w.Write([]byte(`{"access_token":"tok-123","expires_in":3600}`))
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	hostsTokenRobo[u.Host] = true
	defer delete(hostsTokenRobo, u.Host)
	antes := clienteHTTP
	clienteHTTP = srv.Client()
	defer func() { clienteHTTP = antes }()

	j, k := roboDeTeste(t, srv.URL+"/token")
	pub = &k.PublicKey
	compacto, _, err := validarRobo(j)
	if err != nil {
		t.Fatal(err)
	}
	tok, err := tokenRobo(context.Background(), compacto, "drive.readonly")
	if err != nil || tok != "tok-123" {
		t.Fatalf("token: %q, %v", tok, err)
	}
	// assinatura de outra chave: o Google recusa e a mensagem é a do robô apagado
	outra, _ := roboDeTeste(t, srv.URL+"/token")
	compacto2, _, _ := validarRobo(outra)
	if _, err := tokenRobo(context.Background(), compacto2, "drive.readonly"); err == nil || !strings.Contains(err.Error(), "conta de serviço") {
		t.Errorf("esperava erro de robô apagado, veio %v", err)
	}
}

func TestSecaoDriveComRobo(t *testing.T) {
	conf := "[conta1]\ntype = drive\nscope = drive.readonly\nservice_account_credentials = {\"type\":\"service_account\"}\nservice_account_file = C:\\x.json\n"
	s, err := secaoDrive([]byte(conf), "conta1")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(s, "service_account_credentials = {") || strings.Contains(s, "service_account_file") || !strings.Contains(s, "scope = drive.readonly") {
		t.Errorf("seção do serviço: %q", s)
	}
}

func TestPerfilDeContaSoLeitura(t *testing.T) {
	estadoMu.Lock()
	antes := estado
	estado = Estado{Contas: []Conta{{Nome: "conta1", Escopo: escopoLeitura}, {Nome: "conta2"}}}
	estadoMu.Unlock()
	defer func() { estadoMu.Lock(); estado = antes; estadoMu.Unlock() }()
	p := pedidoDisco{Conta: "conta1", Destino: "/tmp/x", Perfil: "grandes"}
	_, _ = p.paraMontagem()
	if p.Perfil != "leitura" {
		t.Errorf("conta somente leitura deveria forçar o perfil leitura, ficou %q", p.Perfil)
	}
	p2 := pedidoDisco{Conta: "conta2", Destino: "/tmp/x", Perfil: "grandes"}
	_, _ = p2.paraMontagem()
	if p2.Perfil != "grandes" {
		t.Errorf("conta comum não pode mudar o perfil, ficou %q", p2.Perfil)
	}
	if escopoRclone(escopoLeitura) != "drive.readonly" || escopoRclone("") != "drive" {
		t.Error("escopo do Google errado")
	}
}
