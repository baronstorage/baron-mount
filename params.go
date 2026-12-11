package main

// Catálogo dos parâmetros do Rclone que aparecem como "caixinhas" na
// configuração avançada: cada um com nome em português, exemplo do valor
// esperado e conferência do que foi digitado antes de montar.
// Nomes e padrões conferidos no "rclone mount --help" da versão testada.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type Parametro struct {
	Flag    string   `json:"flag"`
	Rotulo  string   `json:"rotulo"`
	Tipo    string   `json:"tipo"` // tamanho | duracao | inteiro | numero | velocidade | pasta | arquivo | sim | escolha
	Exemplo string   `json:"exemplo"`
	Ajuda   string   `json:"ajuda"`
	Opcoes  []string `json:"opcoes,omitempty"`
	Servico bool     `json:"servico"` // aceito no modo serviço
}

func exemploPasta(win, outros string) string {
	if sistema == "windows" {
		return win
	}
	return outros
}

var catalogo = []Parametro{
	{"--cache-dir", "Pasta do cache", "pasta", exemploPasta(`D:\CacheBarao`, "/mnt/disco/cache-barao"),
		"Onde ficam os arquivos temporários do disco. Em branco, o Rclone usa a pasta dele no seu usuário. Vale escolher um disco com espaço livre.", nil, true},
	{"--vfs-cache-max-size", "Limite do cache", "tamanho", "20G",
		"Tamanho máximo do cache. Em branco: 10G, ou 20G no tipo Arquivos grandes.", nil, true},
	{"--vfs-cache-min-free-space", "Espaço livre mínimo no disco do cache", "tamanho", "10G",
		"O Rclone limpa o cache para tentar manter esse espaço livre.", nil, true},
	{"--vfs-cache-max-age", "Tempo que um arquivo fica no cache", "duracao", "24h",
		"Contado desde o último uso. Em branco: 24h.", nil, true},
	{"--vfs-write-back", "Espera antes de enviar um arquivo alterado", "duracao", "30s",
		"Depois de fechado o arquivo. Padrão do Rclone: 5s.", nil, true},
	{"--buffer-size", "Memória por arquivo aberto", "tamanho", "64M",
		"Padrão do Rclone: 16M. Valor maior ajuda vídeo, e gasta mais memória.", nil, true},
	{"--vfs-read-ahead", "Leitura adiantada", "tamanho", "256M",
		"Quanto o Rclone lê antes de você pedir, ao assistir vídeo.", nil, true},
	{"--vfs-read-chunk-size", "Tamanho do pedaço de leitura", "tamanho", "64M",
		"Padrão do Rclone: 128M.", nil, true},
	{"--vfs-read-chunk-size-limit", "Limite ao dobrar o pedaço de leitura", "tamanho", "1G",
		"Aceita também a palavra off (sem limite).", nil, true},
	{"--dir-cache-time", "Tempo que a lista de pastas fica guardada", "duracao", "1h",
		"Em branco: 1000h. O drive avisa as mudanças, então a lista continua atualizada.", nil, true},
	{"--poll-interval", "Intervalo para conferir mudanças no drive", "duracao", "30s",
		"Em branco: 15s. Precisa ser menor que o tempo da lista de pastas.", nil, true},
	{"--bwlimit", "Limite de velocidade", "velocidade", "10M",
		"10M quer dizer 10 megabytes por segundo. Em branco: sem limite.", nil, true},
	{"--transfers", "Envios ao mesmo tempo", "inteiro", "8",
		"Padrão do Rclone: 4.", nil, true},
	{"--drive-chunk-size", "Pedaço de envio ao Google", "tamanho", "64M",
		"Padrão do Rclone: 8M. Use 8M, 16M, 32M, 64M, 128M… Cada envio usa essa memória.", nil, true},
	{"--tpslimit", "Pedidos por segundo ao Google", "numero", "8",
		"Limita os pedidos, para evitar bloqueio temporário por excesso.", nil, true},
	{"--vfs-refresh", "Carregar a lista de pastas ao montar", "sim", "",
		"O programa já liga isso em todos os discos.", nil, true},
	{"--no-modtime", "Não ler a data de modificação", "sim", "",
		"Pode acelerar; os arquivos aparecem sem a data real.", nil, true},
	{"--drive-skip-gdocs", "Ocultar Documentos, Planilhas e Apresentações Google", "sim", "",
		"Esses arquivos não aparecem no disco.", nil, true},
	{"--drive-acknowledge-abuse", "Permitir baixar arquivo que o Google marcou como suspeito", "sim", "",
		"Sem isso, o Google recusa o download desses arquivos.", nil, true},
	{"--log-level", "Detalhe do registro", "escolha", "",
		"Em branco: INFO. DEBUG registra tudo e serve para investigar problema.", []string{"INFO", "DEBUG", "NOTICE", "ERROR"}, true},
	{"--log-file", "Arquivo de registro", "arquivo", exemploPasta(`D:\Logs\barao-disco.txt`, "/home/voce/barao-disco.txt"),
		"Caminho completo, com o nome do arquivo. Em branco, o registro fica na pasta do programa.", nil, false},
}

var (
	reTamanho    = regexp.MustCompile(`^(?i)([0-9]+(\.[0-9]+)?(b|[kmgtp]i?b?)?|off)$`)
	reDuracao    = regexp.MustCompile(`^(0|([0-9]+(\.[0-9]+)?(ms|s|m|h|d|w|M|y))+)$`)
	reInteiro    = regexp.MustCompile(`^[0-9]{1,5}$`)
	reNumero     = regexp.MustCompile(`^[0-9]{1,5}(\.[0-9]{1,3})?$`)
	reVelocidade = regexp.MustCompile(`^(?i)([0-9]+(\.[0-9]+)?[bkmgtp]?|off)$`)
)

func parametroDoCatalogo(flag string) *Parametro {
	for i := range catalogo {
		if catalogo[i].Flag == flag {
			return &catalogo[i]
		}
	}
	return nil
}

// validarParams confere cada caixinha preenchida e devolve os valores limpos.
// A mensagem de erro diz qual caixinha está errada e mostra o exemplo.
func validarParams(recebidos map[string]string, servico bool, destino string) (map[string]string, error) {
	limpos := map[string]string{}
	for flag, bruto := range recebidos {
		v := strings.Trim(strings.TrimSpace(bruto), `"`)
		if v == "" {
			continue
		}
		p := parametroDoCatalogo(flag)
		if p == nil {
			return nil, fmt.Errorf("parâmetro desconhecido: %s", flag)
		}
		if strings.ContainsAny(v, "\"\r\n\x00") {
			return nil, fmt.Errorf("%s: o valor tem caractere que não pode", p.Rotulo)
		}
		if servico && !p.Servico {
			return nil, fmt.Errorf("%s não pode ser usado no modo serviço", p.Rotulo)
		}
		errado := func() error {
			return fmt.Errorf("%s: valor não aceito (%s). Exemplo do que se espera: %s", p.Rotulo, v, p.Exemplo)
		}
		switch p.Tipo {
		case "tamanho":
			if !reTamanho.MatchString(v) {
				return nil, errado()
			}
		case "duracao":
			if !reDuracao.MatchString(v) {
				return nil, errado()
			}
		case "inteiro":
			if !reInteiro.MatchString(v) {
				return nil, errado()
			}
		case "numero":
			if !reNumero.MatchString(v) {
				return nil, errado()
			}
		case "velocidade":
			if !reVelocidade.MatchString(v) {
				return nil, errado()
			}
		case "sim":
			if v != "1" && v != "true" && v != "sim" {
				continue // caixinha desmarcada
			}
			v = "1"
		case "escolha":
			ok := false
			for _, o := range p.Opcoes {
				ok = ok || o == v
			}
			if !ok {
				return nil, fmt.Errorf("%s: escolha uma das opções da lista", p.Rotulo)
			}
		case "pasta", "arquivo":
			if !filepath.IsAbs(v) {
				return nil, fmt.Errorf("%s: informe o caminho completo. Exemplo: %s", p.Rotulo, p.Exemplo)
			}
			if p.Tipo == "arquivo" && (strings.HasSuffix(v, `\`) || strings.HasSuffix(v, "/")) {
				return nil, fmt.Errorf("%s: falta o nome do arquivo no fim. Exemplo: %s", p.Rotulo, p.Exemplo)
			}
			if destino != "" {
				a, d := strings.ToLower(filepath.Clean(v)), strings.ToLower(filepath.Clean(destino))
				if a == d || strings.HasPrefix(a, d+`\`) || strings.HasPrefix(a, d+"/") {
					return nil, fmt.Errorf("%s: não pode ficar dentro do próprio disco montado", p.Rotulo)
				}
			}
		default:
			return nil, errors.New("tipo de parâmetro desconhecido")
		}
		limpos[flag] = v
	}
	return limpos, nil
}

// argsParams transforma as caixinhas em parâmetros do Rclone, na ordem do
// catálogo. pular: os que quem chama trata à parte (registro, cache).
func argsParams(valores map[string]string, pular ...string) []string {
	fora := map[string]bool{}
	for _, f := range pular {
		fora[f] = true
	}
	var a []string
	for _, p := range catalogo {
		v, ok := valores[p.Flag]
		if !ok || v == "" || fora[p.Flag] {
			continue
		}
		if p.Tipo == "sim" {
			a = append(a, p.Flag)
		} else {
			a = append(a, p.Flag, v)
		}
	}
	return a
}

// GrupoParams organiza as caixinhas em blocos na tela.
type GrupoParams struct {
	Nome  string   `json:"nome"`
	Flags []string `json:"flags"`
}

var gruposParams = []GrupoParams{
	{"Cache", []string{"--cache-dir", "--vfs-cache-max-size", "--vfs-cache-min-free-space", "--vfs-cache-max-age", "--vfs-write-back"}},
	{"Leitura e vídeo", []string{"--buffer-size", "--vfs-read-ahead", "--vfs-read-chunk-size", "--vfs-read-chunk-size-limit"}},
	{"Pastas e atualização", []string{"--dir-cache-time", "--poll-interval", "--vfs-refresh", "--no-modtime"}},
	{"Envio e velocidade", []string{"--bwlimit", "--transfers", "--drive-chunk-size", "--tpslimit"}},
	{"Arquivos do Google", []string{"--drive-skip-gdocs", "--drive-acknowledge-abuse"}},
	{"Registro", []string{"--log-level", "--log-file"}},
}

// migrarCache passa a pasta e o limite do cache da 0.2/0.3 para as caixinhas.
func migrarCache(m *Montagem) {
	if m.CacheDir == "" && m.CacheMax == "" {
		return
	}
	if m.Params == nil {
		m.Params = map[string]string{}
	}
	if _, ok := m.Params["--cache-dir"]; !ok && m.CacheDir != "" {
		m.Params["--cache-dir"] = m.CacheDir
	}
	if _, ok := m.Params["--vfs-cache-max-size"]; !ok && m.CacheMax != "" {
		m.Params["--vfs-cache-max-size"] = m.CacheMax
	}
	m.CacheDir, m.CacheMax = "", ""
}

// prepararPastas cria a pasta do cache e a do arquivo de registro escolhidos.
func prepararPastas(params map[string]string) error {
	if d := params["--cache-dir"]; d != "" {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return errors.New("não consegui criar a pasta do cache nesse lugar")
		}
	}
	if f := params["--log-file"]; f != "" {
		if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
			return errors.New("não consegui criar a pasta do arquivo de registro")
		}
	}
	return nil
}

// juntarComando mostra a linha de comando completa, do jeito do sistema.
func juntarComando(a []string) string {
	var s string
	if sistema == "windows" {
		s = juntarWin(a)
	} else {
		q := make([]string, len(a))
		for i, x := range a {
			if x == "" || strings.ContainsAny(x, " \t'\"\\$`;&|<>()*?!") {
				q[i] = "'" + strings.ReplaceAll(x, "'", `'\''`) + "'"
			} else {
				q[i] = x
			}
		}
		s = strings.Join(q, " ")
	}
	return strings.ReplaceAll(s, "127.0.0.1:0", "127.0.0.1:<porta automática>")
}

// pedidoDisco é o que a tela manda para testar ou ver o comando.
type pedidoDisco struct {
	ID, Conta, DriveID, DriveNome, PastaID, Destino, Perfil, Extras, Nome string
	Params                                                                map[string]string
	Rede, Auto, Servico                                                   bool
}

func (p *pedidoDisco) paraMontagem() (Montagem, error) {
	estadoMu.Lock()
	if p.ID != "" {
		x := acharMontagem(p.ID)
		if x == nil {
			estadoMu.Unlock()
			return Montagem{}, errors.New("disco não encontrado")
		}
		p.Conta, p.DriveID, p.DriveNome, p.PastaID = x.Conta, x.DriveID, x.DriveNome, x.PastaID
	}
	contaOk := acharConta(p.Conta) != nil
	if soLeituraLocked(p.Conta) { // conta conectada como somente leitura
		p.Perfil = "leitura"
	}
	estadoMu.Unlock()
	if !contaOk {
		return Montagem{}, errors.New("conta não encontrada")
	}
	p.Destino = strings.TrimSpace(p.Destino)
	if sistema == "windows" {
		p.Destino = strings.ToUpper(p.Destino)
	}
	if p.Destino == "" {
		return Montagem{}, errors.New("escolha onde o disco vai aparecer")
	}
	if !rePerfil[p.Perfil] {
		return Montagem{}, errors.New("escolha um tipo de uso")
	}
	if !reDriveID.MatchString(p.DriveID) {
		return Montagem{}, errors.New("drive de equipe inválido")
	}
	if !reDriveID.MatchString(p.PastaID) {
		return Montagem{}, errors.New("pasta inválida")
	}
	if _, err := validarExtras(p.Extras); err != nil {
		return Montagem{}, err
	}
	if err := conferirModoServico(p.Servico, p.Extras); err != nil {
		return Montagem{}, err
	}
	vals, err := validarParams(p.Params, p.Servico && servicoRestrito(), p.Destino)
	if err != nil {
		return Montagem{}, err
	}
	id := p.ID
	if id == "" {
		id = aleatorio(4)
	}
	if p.DriveID == "" && p.PastaID == "" {
		p.DriveNome = "Meu Drive"
	}
	return Montagem{ID: id, Conta: p.Conta, DriveID: p.DriveID, DriveNome: p.DriveNome, PastaID: p.PastaID, Destino: p.Destino,
		Perfil: p.Perfil, Extras: p.Extras, Nome: limparNome(p.Nome), Params: vals, Rede: p.Rede, Auto: p.Auto,
		Servico: p.Servico}, nil
}
