package main

// Opções avançadas da conta (desde a 0.12.0):
//   - conta de serviço ("robô"): entra com o arquivo JSON do Google Cloud,
//     sem login no navegador. Só enxerga os drives de equipe em que o e-mail
//     do robô foi adicionado como membro.
//   - somente leitura: o login pede ao Google só o escopo drive.readonly, e
//     todo disco dessa conta é montado com --read-only.
//
// O JSON do robô fica dentro do rclone.conf do programa (opção
// service_account_credentials), no mesmo lugar e com o mesmo cuidado dos
// logins comuns. Ele nunca vai para registro nem para mensagem de erro.

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	escopoTotal   = ""        // Conta.Escopo: acesso total (scope=drive)
	escopoLeitura = "leitura" // Conta.Escopo: só leitura (scope=drive.readonly)
)

// escopoRclone traduz a escolha da conta para o escopo do Google.
func escopoRclone(escopo string) string {
	if escopo == escopoLeitura {
		return "drive.readonly"
	}
	return "drive"
}

type arquivoRobo struct {
	Tipo        string `json:"type"`
	Email       string `json:"client_email"`
	ChavePriv   string `json:"private_key"`
	TokenURI    string `json:"token_uri"`
	ProjetoID   string `json:"project_id"`
	IDChavePriv string `json:"private_key_id"`
}

// hostsTokenRobo: o programa só manda a assinatura do robô para o Google.
var hostsTokenRobo = map[string]bool{"oauth2.googleapis.com": true, "www.googleapis.com": true, "accounts.google.com": true}

// validarRobo confere o arquivo JSON colado ou escolhido pela pessoa e o
// devolve compacto (uma linha só, como o rclone.conf precisa), com o e-mail.
func validarRobo(texto string) (compacto, email string, err error) {
	texto = strings.TrimSpace(strings.TrimPrefix(texto, "\ufeff"))
	if texto == "" {
		return "", "", errors.New("escolha o arquivo JSON da conta de serviço")
	}
	if len(texto) > 32<<10 {
		return "", "", errors.New("esse arquivo é grande demais para ser a chave de uma conta de serviço")
	}
	var a arquivoRobo
	if json.Unmarshal([]byte(texto), &a) != nil {
		return "", "", errors.New("esse arquivo não é um JSON válido")
	}
	if a.Tipo != "service_account" {
		return "", "", errors.New("esse arquivo não é a chave de uma conta de serviço (o tipo dele não é service_account). No Google Cloud, baixe a chave em Contas de serviço › Chaves › Adicionar chave › JSON")
	}
	if !strings.HasSuffix(a.Email, ".gserviceaccount.com") || len(a.Email) > 254 || strings.ContainsAny(a.Email, " \t\r\n\"") {
		return "", "", errors.New("o arquivo não traz o e-mail da conta de serviço")
	}
	if _, err := chavePrivadaRobo(a.ChavePriv); err != nil {
		return "", "", err
	}
	if a.TokenURI != "" {
		u, err := url.Parse(a.TokenURI)
		if err != nil || u.Scheme != "https" || !hostsTokenRobo[u.Host] {
			return "", "", errors.New("o arquivo aponta para um endereço que não é do Google")
		}
	}
	var b bytes.Buffer
	if err := json.Compact(&b, []byte(texto)); err != nil {
		return "", "", errors.New("esse arquivo não é um JSON válido")
	}
	return b.String(), a.Email, nil
}

func chavePrivadaRobo(p string) (*rsa.PrivateKey, error) {
	bloco, _ := pem.Decode([]byte(p))
	if bloco == nil || !strings.HasSuffix(bloco.Type, "PRIVATE KEY") {
		return nil, errors.New("o arquivo não traz a chave privada da conta de serviço")
	}
	if k, err := x509.ParsePKCS8PrivateKey(bloco.Bytes); err == nil {
		if rk, ok := k.(*rsa.PrivateKey); ok {
			return rk, nil
		}
	}
	if rk, err := x509.ParsePKCS1PrivateKey(bloco.Bytes); err == nil {
		return rk, nil
	}
	return nil, errors.New("a chave privada do arquivo não está num formato que o Google usa")
}

// tokenRobo pede ao Google um código de acesso para o robô (fluxo JWT da
// conta de serviço). É usado na hora e não é gravado nem registrado.
func tokenRobo(ctx context.Context, credenciais, escopoGoogle string) (string, error) {
	var a arquivoRobo
	if json.Unmarshal([]byte(credenciais), &a) != nil {
		return "", errors.New("a chave da conta de serviço guardada está danificada")
	}
	chave, err := chavePrivadaRobo(a.ChavePriv)
	if err != nil {
		return "", err
	}
	destino := a.TokenURI
	if destino == "" {
		destino = "https://oauth2.googleapis.com/token"
	}
	if u, err := url.Parse(destino); err != nil || u.Scheme != "https" || !hostsTokenRobo[u.Host] {
		return "", errors.New("a chave da conta de serviço aponta para um endereço que não é do Google")
	}
	if escopoGoogle == "" {
		escopoGoogle = "drive"
	}
	agora := time.Now().Unix()
	b64 := base64.RawURLEncoding.EncodeToString
	cab, _ := json.Marshal(map[string]string{"alg": "RS256", "typ": "JWT", "kid": a.IDChavePriv})
	corpo, _ := json.Marshal(map[string]any{
		"iss": a.Email, "aud": destino, "iat": agora, "exp": agora + 3600,
		"scope": "https://www.googleapis.com/auth/" + escopoGoogle,
	})
	assinar := b64(cab) + "." + b64(corpo)
	h := sha256.Sum256([]byte(assinar))
	assinatura, err := rsa.SignPKCS1v15(nil, chave, crypto.SHA256, h[:])
	if err != nil {
		return "", errors.New("não consegui assinar o pedido da conta de serviço")
	}
	form := url.Values{"grant_type": {"urn:ietf:params:oauth:grant-type:jwt-bearer"}, "assertion": {assinar + "." + b64(assinatura)}}
	req, _ := http.NewRequestWithContext(ctx, "POST", destino, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := clienteHTTP.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var r struct {
		Token string `json:"access_token"`
		Erro  string `json:"error"`
		Desc  string `json:"error_description"`
	}
	_ = json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&r)
	if resp.StatusCode != 200 || r.Token == "" {
		return "", errors.New(resumoErro(r.Erro + ": " + r.Desc))
	}
	return r.Token, nil
}

// soLeituraLocked diz se a conta só pode ler. Chamar com estadoMu travado.
func soLeituraLocked(conta string) bool {
	c := acharConta(conta)
	return c != nil && c.Escopo == escopoLeitura
}
