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

// ajustarCaminhosAntigos troca, no estado.json, os caminhos que apontavam
// para a pasta antiga (Rclone, cache, registros).
func ajustarCaminhosAntigos(antiga, nova string) {
	arq := filepath.Join(nova, "estado.json")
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
