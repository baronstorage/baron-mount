package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

// Conta é um login do Google guardado no rclone.conf do programa.
type Conta struct {
	Nome   string `json:"nome"`             // nome do remoto no rclone (conta1, conta2...)
	Rotulo string `json:"rotulo"`           // como o usuário chamou
	Chave  string `json:"chave"`            // embutida | padrao | propria | robo (conta de serviço)
	Email  string `json:"email"`            // e-mail da conta Google, lido depois do login (no robô, o e-mail dele)
	Escopo string `json:"escopo,omitempty"` // vazio = acesso total | leitura (só leitura)
}

// Montagem é um disco criado pelo programa.
type Montagem struct {
	ID        string            `json:"id"`
	Conta     string            `json:"conta"`
	DriveID   string            `json:"driveId"`           // vazio = Meu Drive
	DriveNome string            `json:"driveNome"`         // nome do drive de equipe, da pasta, ou "Meu Drive"
	PastaID   string            `json:"pastaId,omitempty"` // pasta montada pelo link; vazio = o drive inteiro
	Nome      string            `json:"nome"`              // nome que o disco mostra no computador; vazio = nome do drive
	Destino   string            `json:"destino"`           // "X:" no Windows, pasta no Linux
	Perfil    string            `json:"perfil"`            // padrao | grandes | leitura
	Extras    string            `json:"extras"`            // parâmetros a mais, do usuário
	Rede      bool              `json:"rede"`              // montar como unidade de rede (Windows)
	Auto      bool              `json:"auto"`              // montar ao entrar no computador
	CacheDir  string            `json:"cacheDir"`          // pasta do cache; vazio = padrão do Rclone
	CacheMax  string            `json:"cacheMax"`          // limite do cache, ex.: 20G; vazio = padrão do tipo de uso
	Servico   bool              `json:"servico"`           // montar por serviço do Windows (antes do login)
	Params    map[string]string `json:"params,omitempty"`  // caixinhas da configuração avançada (--parâmetro: valor)

	PID     int    `json:"pid"`
	RCPorta int    `json:"rcPorta"`
	RCSenha string `json:"rcSenha"`
}

type Estado struct {
	Contas    []Conta    `json:"contas"`
	Montagens []Montagem `json:"montagens"`
	// RcloneProprio: caminho de um Rclone que a pessoa já tinha; vazio = o que o programa baixa.
	RcloneProprio string `json:"rcloneProprio"`
	// PastaRclone: onde o programa guarda o Rclone que ele baixa; vazio = pasta padrão.
	PastaRclone string `json:"pastaRclone"`
	// Idioma: "pt", "en" ou vazio (= idioma do sistema).
	Idioma string `json:"idioma"`
}

var (
	estado   Estado
	estadoMu sync.Mutex
)

func caminhoEstado() string { return filepath.Join(pastaApp(), arqEstado) }

func carregarEstado() {
	estadoMu.Lock()
	defer estadoMu.Unlock()
	b, err := os.ReadFile(caminhoEstado())
	if err != nil {
		return
	}
	_ = json.Unmarshal(b, &estado)
	definirRcloneProprio(estado.RcloneProprio)
	definirPastaRclone(estado.PastaRclone)
	definirIdioma(estado.Idioma)
	for i := range estado.Montagens {
		migrarCache(&estado.Montagens[i])
	}
}

// salvarEstado grava o arquivo; quem chama já segura estadoMu.
func salvarEstado() error {
	b, err := json.MarshalIndent(&estado, "", "  ")
	if err != nil {
		return err
	}
	tmp := caminhoEstado() + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, caminhoEstado())
}

func aleatorio(nBytes int) string {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

func acharConta(nome string) *Conta {
	for i := range estado.Contas {
		if estado.Contas[i].Nome == nome {
			return &estado.Contas[i]
		}
	}
	return nil
}

func acharMontagem(id string) *Montagem {
	for i := range estado.Montagens {
		if estado.Montagens[i].ID == id {
			return &estado.Montagens[i]
		}
	}
	return nil
}
