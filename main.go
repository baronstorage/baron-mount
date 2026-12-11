// Baron Mount (Barão Montador): assistente que instala o Rclone, faz o login no Google
// e monta o Meu Drive ou um drive de equipe como disco do computador.
package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

const versao = "0.12.0"

// Chave de acesso do Google embutida na compilação (opcional):
//
//	go build -ldflags "-X main.chaveID=... -X main.chaveSegredo=..."
var chaveID, chaveSegredo string

//go:embed ui/index.html
var paginaInicial []byte

//go:embed ui/brasao.svg
var brasaoSVG []byte

// ---------- registro ----------

var registroMu sync.Mutex

func registrar(formato string, args ...any) {
	registroMu.Lock()
	defer registroMu.Unlock()
	f, err := os.OpenFile(filepath.Join(pastaApp(), arqRegistro), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s %s\n", time.Now().Format("2006-01-02 15:04:05"), fmt.Sprintf(formato, args...))
}

// ---------- tarefa longa (preparar, login) ----------

type Tarefa struct {
	mu        sync.Mutex
	Tipo      string
	Rodando   bool
	Passo     string
	Erro      string
	Login     string
	Resultado string
	cancelar  context.CancelFunc
}

var tarefa Tarefa

func (t *Tarefa) passo(s string) {
	t.mu.Lock()
	t.Passo = s
	t.mu.Unlock()
}

func (t *Tarefa) definirLogin(link string) {
	t.mu.Lock()
	t.Login = link
	t.Passo = "Entre na sua conta Google na janela do navegador que abriu e autorize o acesso."
	t.mu.Unlock()
}

func (t *Tarefa) iniciar(tipo string, prazo time.Duration, fn func(ctx context.Context, t *Tarefa) (string, error)) error {
	t.mu.Lock()
	if t.Rodando {
		t.mu.Unlock()
		return errors.New("já existe uma operação em andamento; espere ela terminar")
	}
	ctx, cancel := context.WithTimeout(context.Background(), prazo)
	t.Tipo, t.Rodando, t.Passo, t.Erro, t.Login, t.Resultado, t.cancelar = tipo, true, "Começando…", "", "", "", cancel
	t.mu.Unlock()
	go func() {
		res, err := fn(ctx, t)
		cancel()
		t.mu.Lock()
		t.Rodando, t.Login, t.Resultado = false, "", res
		if err != nil {
			t.Erro = err.Error()
			registrar("tarefa %s falhou: %v", tipo, err)
		} else {
			registrar("tarefa %s concluída", tipo)
		}
		t.mu.Unlock()
	}()
	return nil
}

func (t *Tarefa) visao() map[string]any {
	t.mu.Lock()
	defer t.mu.Unlock()
	return map[string]any{"tipo": t.Tipo, "rodando": t.Rodando, "passo": tr(t.Passo),
		"erro": tr(t.Erro), "login": t.Login, "resultado": t.Resultado}
}

// ---------- servidor local ----------

var (
	tokenSessao string
	hostsOk     map[string]bool
	ultimoPing  time.Time
	pingMu      sync.Mutex
)

func responder(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func erro(w http.ResponseWriter, status int, msg string) {
	responder(w, status, map[string]any{"erro": tr(msg)})
}

// api protege cada rota: só este computador, só com o código da sessão,
// e alterações só por POST. Isso impede que outro site aberto no
// navegador mande comandos para o programa.
func api(metodo string, h func(w http.ResponseWriter, r *http.Request)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !hostsOk[r.Host] {
			erro(w, 403, "origem não permitida")
			return
		}
		if r.Method != metodo {
			erro(w, 405, "método não permitido")
			return
		}
		if r.Header.Get("X-Barao-Token") != tokenSessao {
			erro(w, 403, "sessão inválida; feche e abra o programa de novo")
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
		h(w, r)
	}
}

func lerJSON(r *http.Request, v any) error {
	d := json.NewDecoder(r.Body)
	return d.Decode(v)
}

// removerDisco desliga o disco (e o serviço, se houver) e o tira da lista.
func removerDisco(id string) error {
	estadoMu.Lock()
	m := acharMontagem(id)
	if m == nil {
		estadoMu.Unlock()
		return errors.New("disco não encontrado")
	}
	copia := *m
	ativo := montagemAtiva(m)
	estadoMu.Unlock()
	if copia.Servico {
		// para, remove o serviço e apaga o login e o cache guardados para ele
		if err := pararServico(copia, true); err != nil {
			return err
		}
	} else if ativo {
		if err := pararMontagem(id); err != nil {
			return err
		}
	}
	estadoMu.Lock()
	defer estadoMu.Unlock()
	novas := estado.Montagens[:0]
	for _, x := range estado.Montagens {
		if x.ID != id {
			novas = append(novas, x)
		}
	}
	estado.Montagens = novas
	sincronizarInicioAutomatico()
	_ = os.Remove(caminhoLog(id))
	_ = os.Remove(caminhoErro(id))
	removerLogsAntigos(id)
	return salvarEstado()
}

func sincronizarInicioAutomatico() {
	algum := false
	for _, m := range estado.Montagens {
		if m.Auto && !m.Servico {
			algum = true
		}
	}
	if err := definirInicioAutomatico(algum); err != nil {
		registrar("início automático: %v", err)
	}
}

var (
	emailTentado   = map[string]bool{}
	emailTentadoMu sync.Mutex
)

func buscarEmail(nome string) {
	emailTentadoMu.Lock()
	if emailTentado[nome] {
		emailTentadoMu.Unlock()
		return
	}
	emailTentado[nome] = true
	emailTentadoMu.Unlock()
	go func() {
		email, err := emailDaConta(nome)
		if err != nil {
			registrar("e-mail da conta %s não lido: %v", nome, err)
			return
		}
		estadoMu.Lock()
		if c := acharConta(nome); c != nil && c.Email == "" {
			c.Email = email
			_ = salvarEstado()
		}
		estadoMu.Unlock()
	}()
}

// conferirModoServico recusa o modo serviço onde ele não existe e confere
// os parâmetros extras pela lista mais curta do serviço.
func conferirModoServico(servico bool, extras string) error {
	if !servico {
		return nil
	}
	if !modoServicoDisponivel() {
		return errors.New("o modo serviço não está disponível neste computador")
	}
	if !servicoRestrito() {
		return nil
	}
	if rcloneProprioAtual() != "" {
		return errors.New("o modo serviço só funciona com o Rclone baixado pelo programa. Em Configurações, volte ao Rclone do programa")
	}
	_, err := extrasServico(extras)
	return err
}

var rePerfil = map[string]bool{"padrao": true, "grandes": true, "leitura": true}

func rotas(mux *http.ServeMux) {
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if !hostsOk[r.Host] || r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'self' 'unsafe-inline'; img-src 'self' data:; frame-ancestors 'none'")
		_, _ = w.Write(paginaInicial)
	})

	mux.HandleFunc("/favicon.ico", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })
	mux.HandleFunc("/guide/", servirImagemGuia)
	mux.HandleFunc("/brasao.svg", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/svg+xml")
		w.Header().Set("Cache-Control", "max-age=86400")
		_, _ = w.Write(brasaoSVG)
	})

	mux.HandleFunc("/api/estado", api("GET", func(w http.ResponseWriter, r *http.Request) {
		estadoMu.Lock()
		contas := append([]Conta{}, estado.Contas...)
		copias := append([]Montagem{}, estado.Montagens...)
		estadoMu.Unlock()
		type visaoM struct {
			ID        string            `json:"id"`
			Conta     string            `json:"conta"`
			DriveNome string            `json:"driveNome"`
			Nome      string            `json:"nome"`
			Destino   string            `json:"destino"`
			Perfil    string            `json:"perfil"`
			Extras    string            `json:"extras"`
			Rede      bool              `json:"rede"`
			Auto      bool              `json:"auto"`
			Params    map[string]string `json:"params"`
			EhEquipe  bool              `json:"ehEquipe"`
			EhPasta   bool              `json:"ehPasta"`
			Servico   bool              `json:"servico"`
			Ativo     bool              `json:"ativo"`
			Envios    int               `json:"envios"`
			Cache     int64             `json:"cacheUsado"`
		}
		ms := []visaoM{}
		for i := range copias {
			m := &copias[i]
			v := visaoM{ID: m.ID, Conta: m.Conta, DriveNome: trNome(m.DriveNome), Nome: trNome(nomeDoDisco(m)), Destino: m.Destino,
				Perfil: m.Perfil, Extras: m.Extras, Rede: m.Rede, Auto: m.Auto,
				Params: m.Params, EhEquipe: m.DriveID != "", EhPasta: m.PastaID != "", Servico: m.Servico}
			v.Ativo, v.Cache = montagemAtiva(m), -1
			if v.Ativo && !m.Servico {
				v.Envios, v.Cache = estatisticas(m)
			}
			ms = append(ms, v)
		}
		if rcloneInstalado() {
			for _, c := range contas {
				if c.Email == "" {
					buscarEmail(c.Nome)
				}
			}
		}
		for i := range contas {
			contas[i].Rotulo = trNome(contas[i].Rotulo)
		}
		responder(w, 200, map[string]any{
			"versao": versao, "sistema": sistema, "idioma": idiomaAtual(),
			"rcloneOk": rcloneInstalado(), "rcloneVersao": versaoRclone(),
			"rcloneCaminho": caminhoRclone(), "rcloneProprio": rcloneProprioAtual() != "",
			"rcloneTestada": versaoRcloneTestada, "pastaApp": pastaApp(), "servidor": modoServidor, "root": usuarioRoot(), "urlSite": urlSite(), "instalacao": situacaoInstalacao(), "pastaRclone": dirRclone(), "pastaRclonePadrao": pastaRclonePadrao(), "servicoDisponivel": modoServicoDisponivel(),
			"componente": componenteNome(), "componenteOk": componenteOk(),
			"chaveEmbutida": chaveID != "", "guia": dadosGuia(),
			"contas": contas, "montagens": ms,
			"letras": destinosLivres(),
		})
	}))

	mux.HandleFunc("/api/tarefa", api("GET", func(w http.ResponseWriter, r *http.Request) {
		responder(w, 200, tarefa.visao())
	}))

	mux.HandleFunc("/api/tarefa/cancelar", api("POST", func(w http.ResponseWriter, r *http.Request) {
		tarefa.mu.Lock()
		if tarefa.Rodando && tarefa.cancelar != nil {
			tarefa.cancelar()
		}
		tarefa.mu.Unlock()
		responder(w, 200, map[string]any{"ok": true})
	}))

	mux.HandleFunc("/api/preparar", api("POST", func(w http.ResponseWriter, r *http.Request) {
		err := tarefa.iniciar("preparar", 30*time.Minute, func(ctx context.Context, t *Tarefa) (string, error) {
			if !rcloneInstalado() {
				if err := baixarRclone(t.passo); err != nil {
					return "", err
				}
				estadoMu.Lock()
				estado.RcloneProprio = ""
				_ = salvarEstado()
				estadoMu.Unlock()
			}
			if !componenteOk() {
				if err := instalarComponente(t.passo); err != nil {
					return "", err
				}
			}
			t.passo("Tudo pronto.")
			return "ok", nil
		})
		if err != nil {
			erro(w, 409, err.Error())
			return
		}
		responder(w, 200, map[string]any{"ok": true})
	}))

	mux.HandleFunc("/api/conta/nova", api("POST", func(w http.ResponseWriter, r *http.Request) {
		var p struct {
			Rotulo, Modo, ClientID, ClientSecret, ContaChave string
			Robo                                             string // JSON da conta de serviço (modo robo)
			SoLeitura                                        bool
		}
		if lerJSON(r, &p) != nil {
			erro(w, 400, "pedido inválido")
			return
		}
		p.Rotulo = strings.TrimSpace(p.Rotulo)
		if len([]rune(p.Rotulo)) > 40 {
			p.Rotulo = string([]rune(p.Rotulo)[:40])
		}
		escopo := escopoTotal
		if p.SoLeitura {
			escopo = escopoLeitura
		}
		id, segredo, emailRobo := "", "", ""
		switch p.Modo {
		case "robo":
			var err error
			if segredo, emailRobo, err = validarRobo(p.Robo); err != nil {
				erro(w, 400, err.Error())
				return
			}
		case "embutida":
			if chaveID == "" {
				erro(w, 400, "esta versão do programa não traz chave própria")
				return
			}
			id, segredo = chaveID, chaveSegredo
		case "propria":
			id, segredo = strings.TrimSpace(p.ClientID), strings.TrimSpace(p.ClientSecret)
			if err := conferirChave(id, segredo); err != nil {
				erro(w, 400, err.Error())
				return
			}
		case "mesma": // a chave própria de uma conta já conectada
			estadoMu.Lock()
			origem := acharConta(p.ContaChave)
			ok := origem != nil && origem.Chave == "propria"
			estadoMu.Unlock()
			if !ok {
				erro(w, 400, "escolha qual chave de acesso usar")
				return
			}
			var err error
			if id, segredo, err = chaveDaConta(p.ContaChave); err != nil {
				erro(w, 400, err.Error())
				return
			}
			p.Modo = "propria"
		case "padrao":
		default:
			erro(w, 400, "escolha qual chave de acesso usar")
			return
		}
		if !rcloneInstalado() {
			erro(w, 400, "o Rclone ainda não foi instalado; clique em Preparar")
			return
		}
		estadoMu.Lock()
		nome := ""
		for n := 1; n < 100; n++ {
			nome = fmt.Sprintf("conta%d", n)
			if acharConta(nome) == nil {
				break
			}
		}
		estadoMu.Unlock()
		rotuloVazio := p.Rotulo == ""
		if rotuloVazio {
			p.Rotulo = "Conta Google " + strings.TrimPrefix(nome, "conta")
		}
		err := tarefa.iniciar("login", 6*time.Minute, func(ctx context.Context, t *Tarefa) (string, error) {
			apagarConta(nome) // sobra de tentativa anterior com o mesmo nome
			if err := criarConta(ctx, t, nome, p.Modo, id, segredo, escopo); err != nil {
				apagarConta(nome)
				return "", err
			}
			t.passo("Conferindo o acesso…")
			if _, err := listarDrives(nome); err != nil {
				apagarConta(nome)
				if p.Modo == "robo" {
					msg := semSegredo(err.Error(), segredo)
					if strings.HasPrefix(msg, "o Google ") { // o resumo já diz o que houve; não repetir "o Google"
						return "", errors.New(msg)
					}
					return "", errors.New("o Google recusou a conta de serviço: " + msg)
				}
				return "", errors.New("o login terminou, mas o Google recusou o acesso: " + err.Error())
			}
			email := emailRobo
			if p.Modo != "robo" {
				var errEmail error
				if email, errEmail = emailDaConta(nome); errEmail != nil {
					registrar("e-mail da conta %s não lido: %v", nome, errEmail)
				}
			}
			if rotuloVazio && email != "" {
				p.Rotulo = email
			}
			estadoMu.Lock()
			estado.Contas = append(estado.Contas, Conta{Nome: nome, Rotulo: p.Rotulo, Chave: p.Modo, Email: email, Escopo: escopo})
			err := salvarEstado()
			estadoMu.Unlock()
			return nome, err
		})
		if err != nil {
			erro(w, 409, err.Error())
			return
		}
		responder(w, 200, map[string]any{"ok": true})
	}))

	mux.HandleFunc("/api/conta/remover", api("POST", func(w http.ResponseWriter, r *http.Request) {
		var p struct{ Nome string }
		if lerJSON(r, &p) != nil {
			erro(w, 400, "pedido inválido")
			return
		}
		estadoMu.Lock()
		defer estadoMu.Unlock()
		if acharConta(p.Nome) == nil {
			erro(w, 404, "conta não encontrada")
			return
		}
		for _, m := range estado.Montagens {
			if m.Conta == p.Nome {
				erro(w, 409, "essa conta ainda tem disco criado; remova o disco primeiro")
				return
			}
		}
		apagarConta(p.Nome)
		novas := estado.Contas[:0]
		for _, c := range estado.Contas {
			if c.Nome != p.Nome {
				novas = append(novas, c)
			}
		}
		estado.Contas = novas
		_ = salvarEstado()
		responder(w, 200, map[string]any{"ok": true})
	}))

	mux.HandleFunc("/api/drives", api("GET", func(w http.ResponseWriter, r *http.Request) {
		conta := r.URL.Query().Get("conta")
		estadoMu.Lock()
		existe := acharConta(conta) != nil
		estadoMu.Unlock()
		if !existe {
			erro(w, 404, "conta não encontrada")
			return
		}
		ds, err := listarDrives(conta)
		if err != nil {
			erro(w, 502, err.Error())
			return
		}
		if ds == nil {
			ds = []DriveEquipe{}
		}
		responder(w, 200, map[string]any{"drives": ds})
	}))

	// confere o link de uma pasta e devolve o que montar
	mux.HandleFunc("/api/pasta", api("POST", func(w http.ResponseWriter, r *http.Request) {
		var p struct{ Conta, Link string }
		if lerJSON(r, &p) != nil || len(p.Link) > 2000 {
			erro(w, 400, "pedido inválido")
			return
		}
		estadoMu.Lock()
		contaOk := acharConta(p.Conta) != nil
		estadoMu.Unlock()
		if !contaOk {
			erro(w, 404, "conta não encontrada")
			return
		}
		pasta, err := buscarPasta(p.Conta, p.Link)
		if err != nil {
			erro(w, 400, err.Error())
			return
		}
		responder(w, 200, pasta)
	}))

	mux.HandleFunc("/api/sugestao", api("GET", func(w http.ResponseWriter, r *http.Request) {
		responder(w, 200, map[string]any{"destino": destinoSugerido(r.URL.Query().Get("nome"))})
	}))

	mux.HandleFunc("/api/montar", api("POST", func(w http.ResponseWriter, r *http.Request) {
		var p struct {
			Conta, DriveID, DriveNome, Destino, Perfil, Extras string
			Nome, PastaID                                      string
			Params                                             map[string]string
			Rede, Auto, Servico                                bool
		}
		if lerJSON(r, &p) != nil {
			erro(w, 400, "pedido inválido")
			return
		}
		p.Destino = strings.TrimSpace(p.Destino)
		if sistema == "windows" {
			p.Destino = strings.ToUpper(p.Destino)
		}
		if !rePerfil[p.Perfil] {
			erro(w, 400, "escolha um tipo de uso")
			return
		}
		if !reDriveID.MatchString(p.DriveID) {
			erro(w, 400, "drive de equipe inválido")
			return
		}
		if !reDriveID.MatchString(p.PastaID) {
			erro(w, 400, "pasta inválida")
			return
		}
		if _, err := validarExtras(p.Extras); err != nil {
			erro(w, 400, err.Error())
			return
		}
		if err := validarDestino(p.Destino); err != nil {
			erro(w, 400, err.Error())
			return
		}
		vals, err := validarParams(p.Params, p.Servico && servicoRestrito(), p.Destino)
		if err != nil {
			erro(w, 400, err.Error())
			return
		}
		p.Params = vals
		if err := prepararPastas(p.Params); err != nil {
			erro(w, 400, err.Error())
			return
		}
		if err := conferirModoServico(p.Servico, p.Extras); err != nil {
			erro(w, 400, err.Error())
			return
		}
		if !componenteOk() || !rcloneInstalado() {
			erro(w, 400, "falta preparar o computador; volte à tela inicial e clique em Preparar")
			return
		}
		p.DriveNome = strings.TrimSpace(p.DriveNome)
		if len([]rune(p.DriveNome)) > 120 {
			p.DriveNome = string([]rune(p.DriveNome)[:120])
		}
		switch {
		case p.PastaID != "" && p.DriveNome == "":
			p.DriveNome = "Pasta do Drive"
		case p.PastaID != "":
		case p.DriveID == "":
			p.DriveNome = "Meu Drive"
		case p.DriveNome == "":
			p.DriveNome = "Drive de equipe"
		}
		estadoMu.Lock()
		if acharConta(p.Conta) == nil {
			estadoMu.Unlock()
			erro(w, 404, "conta não encontrada")
			return
		}
		if soLeituraLocked(p.Conta) { // conta conectada como somente leitura
			p.Perfil = "leitura"
		}
		for _, m := range estado.Montagens {
			if strings.EqualFold(m.Destino, p.Destino) {
				estadoMu.Unlock()
				erro(w, 409, "já existe um disco criado nesse destino")
				return
			}
		}
		m := Montagem{ID: aleatorio(4), Conta: p.Conta, DriveID: p.DriveID, DriveNome: p.DriveNome, PastaID: p.PastaID,
			Destino: p.Destino, Perfil: p.Perfil, Extras: p.Extras, Rede: p.Rede, Auto: p.Auto,
			Params: p.Params, Nome: limparNome(p.Nome), Servico: p.Servico}
		estado.Montagens = append(estado.Montagens, m)
		_ = salvarEstado()
		estadoMu.Unlock()

		if err := iniciarMontagem(m.ID); err != nil {
			estadoMu.Lock()
			novas := estado.Montagens[:0]
			for _, x := range estado.Montagens {
				if x.ID != m.ID {
					novas = append(novas, x)
				}
			}
			estado.Montagens = novas
			_ = salvarEstado()
			estadoMu.Unlock()
			registrar("montar %s em %s falhou: %v", p.DriveNome, p.Destino, err)
			erro(w, 500, err.Error())
			return
		}
		estadoMu.Lock()
		sincronizarInicioAutomatico()
		estadoMu.Unlock()
		registrar("disco %s montado em %s", p.DriveNome, p.Destino)
		responder(w, 200, map[string]any{"ok": true, "id": m.ID})
	}))

	mux.HandleFunc("/api/montagem/editar", api("POST", func(w http.ResponseWriter, r *http.Request) {
		var p struct {
			ID, Destino, Perfil, Extras, Nome string
			Params                            map[string]string
			Rede, Auto, Servico               bool
		}
		if lerJSON(r, &p) != nil {
			erro(w, 400, "pedido inválido")
			return
		}
		p.Destino = strings.TrimSpace(p.Destino)
		if sistema == "windows" {
			p.Destino = strings.ToUpper(p.Destino)
		}
		if !rePerfil[p.Perfil] {
			erro(w, 400, "escolha um tipo de uso")
			return
		}
		if _, err := validarExtras(p.Extras); err != nil {
			erro(w, 400, err.Error())
			return
		}
		if err := conferirModoServico(p.Servico, p.Extras); err != nil {
			erro(w, 400, err.Error())
			return
		}
		estadoMu.Lock()
		m := acharMontagem(p.ID)
		if m == nil {
			estadoMu.Unlock()
			erro(w, 404, "disco não encontrado")
			return
		}
		antes := *m
		if soLeituraLocked(m.Conta) { // conta conectada como somente leitura
			p.Perfil = "leitura"
		}
		for _, x := range estado.Montagens {
			if x.ID != p.ID && strings.EqualFold(x.Destino, p.Destino) {
				estadoMu.Unlock()
				erro(w, 409, "já existe outro disco criado nesse destino")
				return
			}
		}
		estavaAtivo := montagemAtiva(m)
		estadoMu.Unlock()

		mudouDestino := !strings.EqualFold(antes.Destino, p.Destino)
		if mudouDestino {
			if err := validarDestino(p.Destino); err != nil {
				erro(w, 400, err.Error())
				return
			}
		}
		vals, err := validarParams(p.Params, p.Servico && servicoRestrito(), p.Destino)
		if err != nil {
			erro(w, 400, err.Error())
			return
		}
		p.Params = vals
		if err := prepararPastas(p.Params); err != nil {
			erro(w, 400, err.Error())
			return
		}
		if antes.Servico && !p.Servico {
			// saiu do modo serviço: remove o serviço e também o login e o cache dele
			if err := pararServico(antes, true); err != nil {
				erro(w, 500, "não consegui remover o serviço para aplicar a mudança: "+err.Error())
				return
			}
		} else if estavaAtivo {
			if err := pararMontagem(p.ID); err != nil {
				erro(w, 500, "não consegui desligar o disco para aplicar a mudança: "+err.Error())
				return
			}
		}
		aplicar := func(d Montagem) {
			estadoMu.Lock()
			if mm := acharMontagem(p.ID); mm != nil {
				mm.Destino, mm.Perfil, mm.Extras, mm.Rede, mm.Auto = d.Destino, d.Perfil, d.Extras, d.Rede, d.Auto
				mm.Params, mm.Nome, mm.Servico = d.Params, d.Nome, d.Servico
				sincronizarInicioAutomatico()
				_ = salvarEstado()
			}
			estadoMu.Unlock()
		}
		novo := antes
		novo.Destino, novo.Perfil, novo.Extras, novo.Rede, novo.Auto = p.Destino, p.Perfil, p.Extras, p.Rede, p.Auto
		novo.Params, novo.Nome, novo.Servico = p.Params, limparNome(p.Nome), p.Servico
		aplicar(novo)
		if err := iniciarMontagem(p.ID); err != nil {
			// volta ao que funcionava e tenta religar como estava
			aplicar(antes)
			msg := "A mudança não funcionou e foi desfeita: " + err.Error()
			if estavaAtivo {
				if err2 := iniciarMontagem(p.ID); err2 != nil {
					msg += " O disco ficou desligado; tente ligar de novo."
				}
			}
			registrar("editar disco %s falhou: %v", p.ID, err)
			erro(w, 500, msg)
			return
		}
		registrar("disco %s editado e montado em %s", p.ID, p.Destino)
		responder(w, 200, map[string]any{"ok": true})
	}))

	mux.HandleFunc("/api/conta/renomear", api("POST", func(w http.ResponseWriter, r *http.Request) {
		var p struct{ Nome, Rotulo string }
		if lerJSON(r, &p) != nil {
			erro(w, 400, "pedido inválido")
			return
		}
		p.Rotulo = strings.TrimSpace(p.Rotulo)
		if p.Rotulo == "" {
			erro(w, 400, "escreva um nome para a conta")
			return
		}
		if len([]rune(p.Rotulo)) > 40 {
			p.Rotulo = string([]rune(p.Rotulo)[:40])
		}
		estadoMu.Lock()
		defer estadoMu.Unlock()
		c := acharConta(p.Nome)
		if c == nil {
			erro(w, 404, "conta não encontrada")
			return
		}
		c.Rotulo = p.Rotulo
		_ = salvarEstado()
		responder(w, 200, map[string]any{"ok": true})
	}))

	mux.HandleFunc("/api/rclone/proprio", api("POST", func(w http.ResponseWriter, r *http.Request) {
		var p struct{ Caminho string }
		if lerJSON(r, &p) != nil {
			erro(w, 400, "pedido inválido")
			return
		}
		caminho, v := "", ""
		if strings.TrimSpace(p.Caminho) != "" {
			var err error
			if caminho, v, err = conferirRclone(p.Caminho); err != nil {
				erro(w, 400, err.Error())
				return
			}
		}
		estadoMu.Lock()
		estado.RcloneProprio = caminho
		definirRcloneProprio(caminho)
		_ = salvarEstado()
		estadoMu.Unlock()
		registrar("Rclone em uso: %q (%s)", caminho, v)
		aviso := ""
		if v != "" && v != versaoRcloneTestada {
			aviso = "Esse Rclone é " + v + ". O programa foi testado com " + versaoRcloneTestada + "; se algo falhar, volte ao Rclone do programa."
		}
		responder(w, 200, map[string]any{"ok": true, "versao": v, "aviso": tr(aviso)})
	}))

	mux.HandleFunc("/api/catalogo", api("GET", func(w http.ResponseWriter, r *http.Request) {
		itens := make([]Parametro, len(catalogo))
		for i, p := range catalogo {
			p.Rotulo, p.Ajuda, p.Exemplo = tr(p.Rotulo), tr(p.Ajuda), tr(p.Exemplo)
			itens[i] = p
		}
		grupos := make([]GrupoParams, len(gruposParams))
		for i, g := range gruposParams {
			grupos[i] = GrupoParams{Nome: tr(g.Nome), Flags: g.Flags}
		}
		responder(w, 200, map[string]any{"itens": itens, "grupos": grupos})
	}))

	mux.HandleFunc("/api/idioma", api("POST", func(w http.ResponseWriter, r *http.Request) {
		var p struct{ Idioma string }
		if lerJSON(r, &p) != nil || (p.Idioma != "pt" && p.Idioma != "en") {
			erro(w, 400, "pedido inválido")
			return
		}
		definirIdioma(p.Idioma)
		estadoMu.Lock()
		estado.Idioma = p.Idioma
		_ = salvarEstado()
		estadoMu.Unlock()
		responder(w, 200, map[string]any{"ok": true, "idioma": p.Idioma})
	}))

	// abre uma página do guia da chave própria (só as da lista)
	mux.HandleFunc("/api/guia/abrir", api("POST", func(w http.ResponseWriter, r *http.Request) {
		var p struct{ Pagina string }
		if lerJSON(r, &p) != nil || paginasGoogle[p.Pagina] == "" {
			erro(w, 400, "pedido inválido")
			return
		}
		if err := abrirNavegador(paginasGoogle[p.Pagina]); err != nil {
			erro(w, 500, err.Error())
			return
		}
		responder(w, 200, map[string]any{"ok": true})
	}))

	// confere o formato da chave colada no guia, antes do login
	mux.HandleFunc("/api/guia/conferir", api("POST", func(w http.ResponseWriter, r *http.Request) {
		var p struct{ ClientID, ClientSecret string }
		if lerJSON(r, &p) != nil {
			erro(w, 400, "pedido inválido")
			return
		}
		if err := conferirChave(strings.TrimSpace(p.ClientID), strings.TrimSpace(p.ClientSecret)); err != nil {
			erro(w, 400, err.Error())
			return
		}
		responder(w, 200, map[string]any{"ok": true})
	}))

	mux.HandleFunc("/api/site", api("POST", func(w http.ResponseWriter, r *http.Request) {
		if err := abrirNavegador(urlSite()); err != nil {
			erro(w, 500, err.Error())
			return
		}
		responder(w, 200, map[string]any{"ok": true})
	}))

	mux.HandleFunc("/api/rclone/pasta", api("POST", func(w http.ResponseWriter, r *http.Request) {
		var p struct{ Pasta string }
		if lerJSON(r, &p) != nil {
			erro(w, 400, "pedido inválido")
			return
		}
		tarefa.mu.Lock()
		ocupado := tarefa.Rodando
		tarefa.mu.Unlock()
		if ocupado {
			erro(w, 409, "espere a operação em andamento terminar")
			return
		}
		estadoMu.Lock()
		copias := append([]Montagem{}, estado.Montagens...)
		estadoMu.Unlock()
		for i := range copias {
			if !copias[i].Servico && montagemAtiva(&copias[i]) {
				erro(w, 409, "desligue os discos antes de mudar a pasta do Rclone: eles estão usando o Rclone de lá")
				return
			}
		}
		nova, err := validarPastaRclone(p.Pasta)
		if err != nil {
			erro(w, 400, err.Error())
			return
		}
		if err := moverRclone(nova); err != nil {
			erro(w, 500, err.Error())
			return
		}
		guardar := nova
		if strings.EqualFold(filepath.Clean(nova), filepath.Clean(pastaRclonePadrao())) {
			guardar = ""
		}
		estadoMu.Lock()
		estado.PastaRclone = guardar
		definirPastaRclone(guardar)
		_ = salvarEstado()
		estadoMu.Unlock()
		registrar("pasta do Rclone: %s", nova)
		responder(w, 200, map[string]any{"ok": true, "pasta": nova})
	}))

	mux.HandleFunc("/api/comando", api("POST", func(w http.ResponseWriter, r *http.Request) {
		var p pedidoDisco
		if lerJSON(r, &p) != nil {
			erro(w, 400, "pedido inválido")
			return
		}
		m, err := p.paraMontagem()
		if err != nil {
			erro(w, 400, err.Error())
			return
		}
		var linha []string
		if m.Servico {
			linha, err = previaServico(m)
		} else {
			var args []string
			args, err = argsMontagem(&m, caminhoLogDe(&m))
			linha = append([]string{caminhoRclone(), "--config", caminhoConf()}, args...)
		}
		if err != nil {
			erro(w, 400, err.Error())
			return
		}
		responder(w, 200, map[string]any{"comando": tr(juntarComando(linha))})
	}))

	mux.HandleFunc("/api/testar", api("POST", func(w http.ResponseWriter, r *http.Request) {
		var p pedidoDisco
		if lerJSON(r, &p) != nil {
			erro(w, 400, "pedido inválido")
			return
		}
		m, err := p.paraMontagem()
		if err != nil {
			erro(w, 400, err.Error())
			return
		}
		if !componenteOk() || !rcloneInstalado() {
			erro(w, 400, "falta preparar o computador; volte à tela inicial e clique em Preparar")
			return
		}
		if destinoMontado(m.Destino) {
			erro(w, 409, "esse destino está em uso agora, e o teste precisa dele livre. Ao salvar, o programa testa sozinho e desfaz a mudança se não montar")
			return
		}
		if err := prepararPastas(m.Params); err != nil {
			erro(w, 400, err.Error())
			return
		}
		if err := testarMontagem(m); err != nil {
			erro(w, 400, "O teste falhou: "+err.Error())
			return
		}
		responder(w, 200, map[string]any{"ok": true})
	}))

	acao := func(caminho string, fn func(id string, p map[string]any) error) {
		mux.HandleFunc(caminho, api("POST", func(w http.ResponseWriter, r *http.Request) {
			var p map[string]any
			if lerJSON(r, &p) != nil {
				erro(w, 400, "pedido inválido")
				return
			}
			id, _ := p["id"].(string)
			if err := fn(id, p); err != nil {
				erro(w, 500, err.Error())
				return
			}
			responder(w, 200, map[string]any{"ok": true})
		}))
	}
	acao("/api/montagem/ligar", func(id string, _ map[string]any) error { return iniciarMontagem(id) })
	acao("/api/montagem/desligar", func(id string, _ map[string]any) error { return pararMontagem(id) })
	acao("/api/montagem/auto", func(id string, p map[string]any) error {
		estadoMu.Lock()
		defer estadoMu.Unlock()
		m := acharMontagem(id)
		if m == nil {
			return errors.New("disco não encontrado")
		}
		m.Auto, _ = p["auto"].(bool)
		sincronizarInicioAutomatico()
		return salvarEstado()
	})
	acao("/api/montagem/remover", func(id string, _ map[string]any) error { return removerDisco(id) })
	mux.HandleFunc("/api/instalar", api("POST", func(w http.ResponseWriter, r *http.Request) {
		if err := instalarNoComputador(); err != nil {
			erro(w, 400, err.Error())
			return
		}
		responder(w, 200, map[string]any{"ok": true, "instalacao": situacaoInstalacao()})
	}))
	mux.HandleFunc("/api/desinstalar", api("POST", func(w http.ResponseWriter, r *http.Request) {
		var pedido struct{ Tudo bool }
		_ = lerJSON(r, &pedido)
		if err := desinstalar(pedido.Tudo); err != nil {
			erro(w, 400, err.Error())
			return
		}
		registrar("desinstalado")
		responder(w, 200, map[string]any{"ok": true})
		encerrarDepois()
	}))
	acao("/api/montagem/abrir", func(id string, _ map[string]any) error {
		estadoMu.Lock()
		m := acharMontagem(id)
		destino := ""
		if m != nil {
			destino = m.Destino
		}
		estadoMu.Unlock()
		if destino == "" {
			return errors.New("disco não encontrado")
		}
		return abrirDestino(destino)
	})

	mux.HandleFunc("/api/log", api("GET", func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("id")
		if !regexp.MustCompile(`^[a-f0-9]{8}$`).MatchString(id) {
			erro(w, 400, "disco inválido")
			return
		}
		estadoMu.Lock()
		caminho := caminhoLog(id)
		if m := acharMontagem(id); m != nil {
			caminho = caminhoLogDe(m)
		}
		estadoMu.Unlock()
		responder(w, 200, map[string]any{"log": fimDoArquivo(caminho, 6000)})
	}))

	mux.HandleFunc("/api/ping", api("POST", func(w http.ResponseWriter, r *http.Request) {
		pingMu.Lock()
		ultimoPing = time.Now()
		pingMu.Unlock()
		responder(w, 200, map[string]any{"ok": true})
	}))
}

func main() {
	// chamada interna, já com permissão de administrador (modo serviço)
	if len(os.Args) > 2 && (os.Args[1] == "--service" || os.Args[1] == "--servico") { // --servico: nome até a 0.9.0
		os.Exit(modoServico(os.Args[2:]))
	}
	// comandos de terminal (list, start, stop, lang, server…)
	if codigo, feito := rodarComando(os.Args[1:]); feito {
		os.Exit(codigo)
	}
	if modoServidor {
		var resto []string
		for _, a := range tirarLang(os.Args[1:]) {
			if a != "server" {
				resto = append(resto, a)
			}
		}
		os.Args = append([]string{os.Args[0]}, resto...)
	}
	iniciar := flag.Bool("iniciar", false, "monta os discos marcados para iniciar com o computador e sai")
	semJanela := flag.Bool("sem-janela", false, "não abre a janela nem encerra sozinho (teste)")
	porta := flag.Int("porta", 0, "porta local (0 = automática)")
	portaEN := flag.Int("port", 0, "local port (same as --porta)")
	desinst := flag.Bool("desinstalar", false, "abre a tela de desinstalação (chamado pelo Windows)")
	// nomes em inglês (0.10.0); os de cima continuam aceitos, porque estão
	// gravados no início automático e no desinstalador de quem já usava
	flag.BoolVar(iniciar, "autostart", false, "mounts the disks set to start with the computer and exits")
	flag.BoolVar(semJanela, "no-window", false, "does not open the window (testing)")
	flag.BoolVar(desinst, "uninstall", false, "opens the uninstall screen (called by Windows)")
	flag.Parse()
	if *portaEN != 0 {
		*porta = *portaEN
	}
	if modoServidor && *porta == 0 {
		*porta = portaServidor
	}

	mudouPasta := migrarNomeAntigo()
	migrarNomesDeArquivo()
	if err := os.MkdirAll(pastaApp(), 0o700); err != nil {
		fmt.Fprintln(os.Stderr, "não consegui criar a pasta do programa:", err)
		os.Exit(1)
	}
	carregarEstado()
	if idiomaDaLinha != "" {
		definirIdioma(idiomaDaLinha)
	}
	// refaz o início automático (ex.: depois de desinstalar mantendo os discos)
	if mudouPasta || (!*iniciar && !*desinst && !*semJanela && !modoServidor) {
		sincronizarInicioAutomatico()
	}

	if *iniciar {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		iniciarAutomaticos(ctx)
		return
	}

	l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", *porta))
	if err != nil {
		registrar("não consegui abrir a porta local: %v", err)
		if modoServidor {
			fmt.Fprintf(os.Stderr, fala("A porta %d já está em uso (o modo servidor já está aberto?). Use outra: baron-mount server --port 53690\n",
				"Port %d is already in use (is server mode already running?). Use another one: baron-mount server --port 53690\n"), *porta)
		}
		os.Exit(1)
	}
	p := l.Addr().(*net.TCPAddr).Port
	tokenSessao = aleatorio(24)
	if t := os.Getenv("BARAO_TOKEN_TESTE"); t != "" && (*semJanela || modoServidor) {
		tokenSessao = t
	}
	hostsOk = map[string]bool{fmt.Sprintf("127.0.0.1:%d", p): true, fmt.Sprintf("localhost:%d", p): true}
	url := fmt.Sprintf("http://127.0.0.1:%d/#t=%s", p, tokenSessao)
	if *desinst {
		url += "&d=1"
	}
	go lerInstalacao()

	mux := http.NewServeMux()
	rotas(mux)
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	registrar("Baron Mount %s iniciado na porta %d", versao, p)

	if modoServidor {
		fmt.Printf(instrucoesServidor(), versao, comandoTunel(p), url)
	} else if *semJanela {
		fmt.Println(url)
	} else {
		abrirJanela(url)
		// encerra sozinho quando a janela fecha (os discos continuam montados)
		go func() {
			inicio := time.Now()
			for {
				time.Sleep(5 * time.Second)
				pingMu.Lock()
				u := ultimoPing
				pingMu.Unlock()
				tarefa.mu.Lock()
				ocupado := tarefa.Rodando
				tarefa.mu.Unlock()
				if ocupado {
					continue
				}
				if (u.IsZero() && time.Since(inicio) > 3*time.Minute) || (!u.IsZero() && time.Since(u) > 40*time.Second) {
					registrar("janela fechada; encerrando o assistente")
					os.Exit(0)
				}
			}
		}()
	}
	if err := srv.Serve(l); err != nil {
		registrar("servidor local parou: %v", err)
	}
}
