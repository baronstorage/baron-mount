package main

// Guia da chave própria: o programa conduz a pessoa, passo a passo, para criar
// no Google Cloud o projeto e a credencial (ID do cliente e chave secreta) que
// o Rclone usa para entrar no Google Drive. A chave padrão do Rclone é
// compartilhada com todos os usuários dele e o Rclone avisa que ela será
// desligada.
//
// Os passos seguem "Making your own client_id" de https://rclone.org/drive/
// (conferido em 07/12/2026). Os nomes dos menus do Google mudam: ao mexer
// aqui, conferir de novo lá e atualizar a data no LEIA-ME.
//
// A chave secreta fica só neste computador (no rclone.conf da pasta do
// programa): não vai para o registro, para mensagem de erro, nem sai daqui.

import (
	"errors"
	"os"
	"regexp"
	"strings"
)

// paginasGoogle: as páginas do Google Cloud que o guia abre. Só estas podem
// ser abertas pelo pedido da tela.
var paginasGoogle = map[string]string{
	"projeto":     "https://console.cloud.google.com/projectcreate",
	"api":         "https://console.cloud.google.com/apis/library/drive.googleapis.com",
	"consent":     "https://console.cloud.google.com/auth/overview",
	"escopos":     "https://console.cloud.google.com/auth/scopes",
	"publico":     "https://console.cloud.google.com/auth/audience",
	"credencial":  "https://console.cloud.google.com/auth/clients",
	"identidade":  "https://console.cloud.google.com/auth/branding",
	"verificacao": "https://support.google.com/cloud/answer/13464323",
}

// escoposGuia: o texto que a pessoa cola em "Adicionar escopos manualmente".
const escoposGuia = "https://www.googleapis.com/auth/docs,https://www.googleapis.com/auth/drive,https://www.googleapis.com/auth/drive.metadata.readonly"

const nomeProjetoGuia = "baron-mount"

func dadosGuia() map[string]any {
	return map[string]any{"paginas": paginasGoogle, "escopos": escoposGuia, "nome": nomeProjetoGuia}
}

var reIDGoogle = regexp.MustCompile(`^[0-9]+-[a-z0-9]+\.apps\.googleusercontent\.com$`)

// conferirChave valida o que a pessoa colou, antes de chamar o Rclone, e
// explica o engano mais comum (campos trocados ou texto copiado pela metade).
func conferirChave(id, segredo string) error {
	if id == "" || segredo == "" {
		return errors.New("cole o ID do cliente e a chave secreta")
	}
	if strings.ContainsAny(id+segredo, " \t\r\n") {
		return errors.New("o ID do cliente e a chave secreta não têm espaços: copie de novo, sem pedaços a mais")
	}
	if strings.HasSuffix(segredo, ".apps.googleusercontent.com") {
		return errors.New("os campos parecem trocados: o que termina em .apps.googleusercontent.com é o ID do cliente")
	}
	if !strings.HasSuffix(id, ".apps.googleusercontent.com") {
		return errors.New("o ID do cliente termina em .apps.googleusercontent.com; confira se copiou o ID inteiro")
	}
	if !reIDGoogle.MatchString(id) {
		return errors.New("esse ID do cliente não tem o formato do Google; copie de novo pelo botão de copiar da página")
	}
	if len(segredo) < 16 || len(segredo) > 200 {
		return errors.New("a chave secreta parece incompleta; copie de novo pelo botão de copiar da página")
	}
	return nil
}

// chaveDaConta lê do rclone.conf a chave própria de uma conta já conectada,
// para a pessoa não precisar criar outra ao entrar numa segunda conta.
func chaveDaConta(conta string) (id, segredo string, err error) {
	conf, errLer := os.ReadFile(caminhoConf())
	if errLer != nil {
		return "", "", errors.New("não consegui ler a chave da outra conta")
	}
	dentro := false
	for _, l := range strings.Split(strings.ReplaceAll(string(conf), "\r\n", "\n"), "\n") {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "[") && strings.HasSuffix(t, "]") {
			dentro = t == "["+conta+"]"
			continue
		}
		if !dentro {
			continue
		}
		k, v, ok := strings.Cut(t, "=")
		if !ok {
			continue
		}
		switch strings.TrimSpace(k) {
		case "client_id":
			id = strings.TrimSpace(v)
		case "client_secret":
			segredo = strings.TrimSpace(v)
		}
	}
	if id == "" || segredo == "" {
		return "", "", errors.New("a outra conta não tem chave própria guardada")
	}
	return id, segredo, nil
}

// semSegredo tira a chave secreta de um texto que vai para a tela ou para o
// registro.
func semSegredo(texto, segredo string) string {
	if segredo == "" {
		return texto
	}
	return strings.ReplaceAll(texto, segredo, "***")
}
