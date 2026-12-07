package main

// Instalação no computador. No Windows, na primeira vez que abre, o programa
// se copia para a pasta dele, cria atalhos no Menu Iniciar e na Área de
// Trabalho e aparece em "Aplicativos instalados", com a opção de desinstalar
// (que abre a tela de desinstalação dentro do próprio programa).

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// Como no AnyDesk: o programa roda direto do arquivo baixado e só se instala
// se a pessoa clicar em "Instalar". A versão instalada é lida uma vez ao abrir
// (e de novo depois de instalar), não a cada atualização da tela.
var versaoInstaladaCache atomic.Value // string

func lerInstalacao() { versaoInstaladaCache.Store(versaoInstalada()) }

// situacaoInstalacao diz à tela o que mostrar: botão Instalar, Atualizar ou
// a marca de instalado.
func situacaoInstalacao() map[string]any {
	v, _ := versaoInstaladaCache.Load().(string)
	return map[string]any{"possivel": instalacaoPossivel, "versao": v, "estaVersao": versao}
}

// compararVersao devolve -1, 0 ou 1 (versões no formato 0.8.0).
func compararVersao(a, b string) int {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(pa) || i < len(pb); i++ {
		var x, y int
		if i < len(pa) {
			x, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			y, _ = strconv.Atoi(pb[i])
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}

// desinstalar tira o programa do computador. Com "tudo", também remove os
// discos (e os serviços), as contas, o cache delas e a pasta do programa.
// Sem "tudo", mantém discos e contas: os discos do modo serviço continuam
// funcionando, os outros deixam de subir sozinhos, e tudo volta se a pessoa
// abrir o Baron Mount de novo.
func desinstalar(tudo bool) error {
	_ = definirInicioAutomatico(false)
	removerInicioAntigo()
	if !tudo {
		return removerInstalacao(false)
	}
	estadoMu.Lock()
	type disco struct{ id, destino string }
	var discos []disco
	for _, m := range estado.Montagens {
		discos = append(discos, disco{m.ID, m.Destino})
	}
	var contas []string
	for _, c := range estado.Contas {
		contas = append(contas, c.Nome)
	}
	estadoMu.Unlock()

	for _, d := range discos {
		if err := removerDisco(d.id); err != nil {
			return errors.New("não consegui remover o disco " + d.destino + ": " + err.Error())
		}
	}
	_ = definirInicioAutomatico(false)
	if rcloneProprioAtual() == "" && dirRclone() != pastaRclonePadrao() {
		_ = os.Remove(filepath.Join(dirRclone(), nomeRclone))
	}
	limparCacheDasContas(contas)
	return removerInstalacao(true)
}

// limparCacheDasContas apaga o cache que o Rclone guarda para as contas do
// programa (na pasta de cache do usuário, a não ser que o disco tenha uma
// pasta própria). O Rclone chama a pasta pelo nome da conta, às vezes com
// um complemento entre chaves.
func limparCacheDasContas(contas []string) {
	base, err := os.UserCacheDir()
	if err != nil || len(contas) == 0 {
		return
	}
	for _, sub := range []string{"vfs", "vfsMeta"} {
		dir := filepath.Join(base, "rclone", sub)
		itens, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, it := range itens {
			for _, c := range contas {
				if it.Name() == c || strings.HasPrefix(it.Name(), c+"{") {
					_ = os.RemoveAll(filepath.Join(dir, it.Name()))
				}
			}
		}
	}
}

// encerrarDepois fecha o programa depois que a tela recebeu a resposta.
func encerrarDepois() {
	go func() {
		time.Sleep(3 * time.Second)
		os.Exit(0)
	}()
}
