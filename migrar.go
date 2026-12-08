package main

// Até a versão 0.5.0 o programa se chamava Barão Montador e guardava tudo
// numa pasta com esse nome. A partir da 0.6.0 o nome é Baron Mount: na
// primeira abertura a pasta antiga é renomeada para a nova, com logins,
// discos e o Rclone já baixado.

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

func existe(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// escolherPasta usa a pasta nova; enquanto ela não existir e a antiga
// existir (por exemplo, se a mudança falhou porque um disco antigo ainda
// está ligado), segue usando a antiga para não perder nada.
func escolherPasta(nova, antiga string) string {
	if !existe(nova) && existe(antiga) {
		return antiga
	}
	return nova
}

// migrarNomeAntigo devolve true se a pasta mudou de nome agora.
func migrarNomeAntigo() bool {
	if os.Getenv("BARAO_PASTA") != "" {
		return false
	}
	atual := pastaApp()
	if filepath.Base(atual) != pastaAntiga {
		return false
	}
	nova := filepath.Join(filepath.Dir(atual), nomePastaNova())
	if err := os.Rename(atual, nova); err != nil {
		return false // tenta de novo na próxima abertura
	}
	removerInicioAntigo()
	if exeAntigo != "" {
		_ = os.Remove(filepath.Join(nova, exeAntigo))
	}
	ajustarCaminhosAntigos(atual, nova)
	return true
}

// ajustarCaminhosAntigos troca, no arquivo de estado, os caminhos que apontavam
// para a pasta antiga (Rclone, cache, registros).
func ajustarCaminhosAntigos(antiga, nova string) {
	arq := filepath.Join(nova, arqEstadoAntigo)
	b, err := os.ReadFile(arq)
	if err != nil {
		return
	}
	de, _ := json.Marshal(antiga)
	para, _ := json.Marshal(nova)
	novo := bytes.ReplaceAll(b, de[1:len(de)-1], para[1:len(para)-1])
	if !bytes.Equal(novo, b) {
		_ = os.WriteFile(arq, novo, 0o600)
	}
}

// ---------- nomes de arquivo em inglês (0.10.0) ----------
//
// Até a 0.9.0 os arquivos do programa tinham nome em português
// (estado.json, montador.log, logs/disco-ID.log). Como o programa é usado
// fora do Brasil, os nomes passaram para o inglês. Na primeira abertura os
// arquivos antigos são renomeados; o que não puder ser renomeado agora (um
// registro em uso por um disco ligado) continua sendo lido pelo nome antigo
// e some na próxima vez que o disco for ligado.

const (
	arqEstado         = "state.json"
	arqEstadoAntigo   = "estado.json"
	arqRegistro       = "baron-mount.log"
	arqRegistroAntigo = "montador.log"
)

func logAntigo(id string) string  { return filepath.Join(pastaLogs(), "disco-"+id+".log") }
func erroAntigo(id string) string { return filepath.Join(pastaLogs(), "disco-"+id+".erro") }

// novoOuAntigo devolve o arquivo de nome novo; só quando ele ainda não
// existe e o antigo existe, devolve o antigo.
func novoOuAntigo(novo, antigo string) string {
	if !existe(novo) && existe(antigo) {
		return antigo
	}
	return novo
}

func removerLogsAntigos(id string) {
	_ = os.Remove(logAntigo(id))
	_ = os.Remove(erroAntigo(id))
}

// renomearSeDer troca o nome sem nunca apagar nada: se o novo já existe,
// ou se a troca falhar, fica como está.
func renomearSeDer(antigo, novo string) {
	if existe(antigo) && !existe(novo) {
		_ = os.Rename(antigo, novo)
	}
}

// migrarNomesDeArquivo roda a cada abertura, antes de ler o estado.
func migrarNomesDeArquivo() {
	base := pastaApp()
	renomearSeDer(filepath.Join(base, arqEstadoAntigo), filepath.Join(base, arqEstado))
	renomearSeDer(filepath.Join(base, arqRegistroAntigo), filepath.Join(base, arqRegistro))
	itens, err := os.ReadDir(pastaLogs())
	if err != nil {
		return
	}
	for _, it := range itens {
		n := it.Name()
		switch {
		case strings.HasPrefix(n, "teste-"): // sobra de teste de montagem
			_ = os.Remove(filepath.Join(pastaLogs(), n))
		case strings.HasPrefix(n, "disco-") && strings.HasSuffix(n, ".log"):
			renomearSeDer(filepath.Join(pastaLogs(), n), filepath.Join(pastaLogs(), "disk-"+strings.TrimPrefix(n, "disco-")))
		case strings.HasPrefix(n, "disco-") && strings.HasSuffix(n, ".erro"):
			renomearSeDer(filepath.Join(pastaLogs(), n), filepath.Join(pastaLogs(), "disk-"+strings.TrimSuffix(strings.TrimPrefix(n, "disco-"), ".erro")+".err"))
		}
	}
}
