//go:build !windows && !linux

package main

import "errors"

// Fora do Windows e do Linux não há modo serviço.
func modoServicoDisponivel() bool        { return false }
func servicoRestrito() bool              { return false }
func servicoAtivo(*Montagem) bool        { return false }
func caminhoLogServico(id string) string { return caminhoLog(id) }
func modoServico([]string) int           { return 2 }
func iniciarServico(Montagem) error {
	return errors.New("o modo serviço só existe no Windows")
}
func pararServico(Montagem, bool) error { return nil }
func previaServico(Montagem) ([]string, error) {
	return nil, errors.New("o modo serviço só existe no Windows")
}
