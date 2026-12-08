package main

// Guia da chave própria: o programa conduz a pessoa, passo a passo, para criar
// no Google Cloud o projeto e a credencial (ID do cliente e chave secreta) que
// o Rclone usa para entrar no Google Drive. A chave padrão do Rclone é
// compartilhada com todos os usuários dele e o Rclone avisa que ela será
// desligada.
//
// Os passos foram refeitos na 0.11.0 a partir de um teste de ponta a ponta
// numa conta Google real, em 08/12/2026 (projeto novo, cadastro do app,
// Branding, publicar, chave e tela de permissão). Cada passo mostra a imagem
// real da página do Google, com o clique marcado (ui/guide; as imagens saem
// de ferramentas/imagens-guia.py). O que o teste mostrou:
//   - depois de criar o projeto, o console continua no projeto antigo: é
//     preciso clicar em "Selecionar projeto" no aviso;
//   - sem publicar o app (e sem usuário de teste), o login dá
//     "Erro 403: access_denied", mesmo para o dono do projeto;
//   - o botão "Publicar app" só acende com a página inicial, a política de
//     privacidade e o domínio preenchidos na página Branding;
//   - a opção "Interno" só existe para conta de empresa (Workspace);
//   - a chave secreta só aparece na janela de criação.
// Os nomes dos menus do Google mudam: ao mexer aqui, refazer o teste e
// atualizar a data no LEIA-ME.
//
// A chave secreta fica só neste computador (no rclone.conf da pasta do
// programa): não vai para o registro, para mensagem de erro, nem sai daqui.

import (
	"embed"
	"errors"
	"net/http"
	"os"
	"regexp"
	"strings"
)

// paginasGoogle: as páginas do Google Cloud que o guia abre. Só estas podem
// ser abertas pelo pedido da tela.
// Sem "project=" no endereço, o console usa o projeto selecionado: por isso o
// passo 1 termina em "Selecionar projeto".
var paginasGoogle = map[string]string{
	"projeto":    "https://console.cloud.google.com/projectcreate",
	"drive":      "https://console.cloud.google.com/apis/library/drive.googleapis.com",
	"app":        "https://console.cloud.google.com/auth/overview/create", // abre direto o cadastro do app
	"identidade": "https://console.cloud.google.com/auth/branding",
	"publico":    "https://console.cloud.google.com/auth/audience",
	"credencial": "https://console.cloud.google.com/auth/clients/create",
}

// imagensGuia: as capturas reais do console do Google, com o clique marcado,
// em português (NOME.png) e em inglês (NOME-en.png).
//
//go:embed ui/guide/*.png
var imagensGuia embed.FS

var reImagemGuia = regexp.MustCompile(`^[a-z]+-[0-9]+(-en)?\.png$`)

// servirImagemGuia entrega /guide/NOME.png (só as imagens embutidas).
func servirImagemGuia(w http.ResponseWriter, r *http.Request) {
	nome := strings.TrimPrefix(r.URL.Path, "/guide/")
	if !reImagemGuia.MatchString(nome) {
		http.NotFound(w, r)
		return
	}
	dados, err := imagensGuia.ReadFile("ui/guide/" + nome)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "max-age=3600")
	_, _ = w.Write(dados)
}

// nomeProjetoGuia é só a sugestão: na tela a pessoa pode trocar o nome do app.
const nomeProjetoGuia = "baron-mount"

// Para liberar o botão "Publicar app", o Google exige, na página Branding,
// o endereço de uma página inicial e de uma política de privacidade, e o
// domínio dos dois. O guia entrega os do próprio projeto (PRIVACY.md fica na
// raiz do repositório).
const (
	paginaInicialGuia = "https://github.com/baronstorage/baron-mount"
	privacidadeGuia   = "https://github.com/baronstorage/baron-mount/blob/main/PRIVACY.md"
	dominioGuia       = "github.com"
)

func dadosGuia() map[string]any {
	return map[string]any{"paginas": paginasGoogle, "nome": nomeProjetoGuia,
		"inicio": paginaInicialGuia, "privacidade": privacidadeGuia, "dominio": dominioGuia}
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
