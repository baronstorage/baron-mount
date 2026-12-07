package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const chaveDesinstalar = `HKCU\Software\Microsoft\Windows\CurrentVersion\Uninstall\BaronMount`

func versaoInstalada() string {
	out, err := rodarOculto(10*time.Second, "reg", "query", chaveDesinstalar, "/v", "DisplayVersion")
	if err != nil {
		return ""
	}
	for _, l := range strings.Split(out, "\n") {
		if f := strings.Fields(l); len(f) >= 3 && f[0] == "DisplayVersion" {
			return f[2]
		}
	}
	return ""
}

// powershell roda um comando curto, passando os caminhos por variáveis de
// ambiente (assim nenhum caminho precisa de aspas dentro do comando).
func powershell(comando string, env ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", comando)
	cmd.Env = append(os.Environ(), env...)
	esconder(cmd, false)
	return cmd.Run()
}

const psPastas = `$pastas=@([Environment]::GetFolderPath('Programs')); if($env:BM_AREA -eq '1'){ $pastas+=[Environment]::GetFolderPath('Desktop') }; `

func criarAtalhos(exe string, areaDeTrabalho bool) error {
	area := "0"
	if areaDeTrabalho {
		area = "1"
	}
	return powershell(psPastas+`$s=New-Object -ComObject WScript.Shell; foreach($d in $pastas){ $l=$s.CreateShortcut((Join-Path $d 'Baron Mount.lnk')); $l.TargetPath=$env:BM_EXE; $l.WorkingDirectory=$env:BM_DIR; $l.IconLocation=$env:BM_EXE+',0'; $l.Description='Baron Mount'; $l.Save() }`,
		"BM_EXE="+exe, "BM_DIR="+filepath.Dir(exe), "BM_AREA="+area)
}

func removerAtalhos() {
	_ = powershell(psPastas+`foreach($d in $pastas){ Remove-Item -LiteralPath (Join-Path $d 'Baron Mount.lnk') -ErrorAction SilentlyContinue }`, "BM_AREA=1")
}

const instalacaoPossivel = true

// instalarNoComputador roda quando a pessoa clica em "Instalar" (ou
// "Atualizar a instalação"): copia o programa para a pasta dele, cria os
// atalhos e o registra em "Aplicativos instalados", sem pedir administrador.
func instalarNoComputador() error {
	v := versaoInstalada()
	if v != "" && compararVersao(v, versao) > 0 {
		return errors.New("já está instalada uma versão mais nova (" + v + ")")
	}
	exe := filepath.Join(pastaApp(), nomeExeCopia)
	eu, _ := os.Executable()
	if !strings.EqualFold(copiaFixa(), exe) {
		return errors.New("não consegui copiar o programa para a pasta dele")
	}
	if !strings.EqualFold(eu, exe) {
		h1, e1 := hashArquivo(eu)
		h2, e2 := hashArquivo(exe)
		if e1 != nil || e2 != nil || h1 != h2 {
			return errors.New("o Baron Mount instalado está aberto; feche a janela dele e tente de novo")
		}
	}
	if err := criarAtalhos(exe, v == ""); err != nil {
		return errors.New("não consegui criar os atalhos do programa")
	}
	tam := "0"
	if st, err := os.Stat(exe); err == nil {
		tam = strconv.FormatInt(st.Size()/1024, 10)
	}
	valores := [][3]string{
		{"DisplayName", "REG_SZ", "Baron Mount"},
		{"DisplayVersion", "REG_SZ", versao},
		{"Publisher", "REG_SZ", "Baron Storage"},
		{"DisplayIcon", "REG_SZ", exe + ",0"},
		{"InstallLocation", "REG_SZ", filepath.Dir(exe)},
		{"UninstallString", "REG_SZ", `"` + exe + `" --desinstalar`},
		{"URLInfoAbout", "REG_SZ", urlSite()},
		{"NoModify", "REG_DWORD", "1"},
		{"NoRepair", "REG_DWORD", "1"},
		{"EstimatedSize", "REG_DWORD", tam},
	}
	for _, x := range valores {
		if out, err := rodarOculto(10*time.Second, "reg", "add", chaveDesinstalar, "/v", x[0], "/t", x[1], "/d", x[2], "/f"); err != nil {
			registrar("instalação: registro %s: %s", x[0], strings.TrimSpace(out))
			return errors.New("não consegui registrar o programa no Windows")
		}
	}
	lerInstalacao()
	registrar("instalado no computador: versão %s", versao)
	return nil
}

// removerInstalacao tira atalhos e o registro em "Aplicativos instalados" e
// pede ao Windows para apagar, logo depois que o programa fechar, a pasta
// inteira (tudo) ou só o programa instalado (mantendo discos e contas).
func removerInstalacao(tudo bool) error {
	removerAtalhos()
	_, _ = rodarOculto(10*time.Second, "reg", "delete", chaveDesinstalar, "/f")
	versaoInstaladaCache.Store("")
	pasta := pastaApp()
	if os.Getenv("BARAO_PASTA") != "" {
		return nil
	}
	if b := filepath.Base(pasta); b != nomePastaNova() && b != pastaAntiga {
		return nil // só apaga a pasta que é do programa
	}
	apagar := `rmdir /s /q "` + pasta + `"`
	if !tudo {
		apagar = `del /f /q "` + filepath.Join(pasta, nomeExeCopia) + `"`
	}
	cmd := exec.Command("cmd.exe")
	esconder(cmd, true)
	cmd.SysProcAttr.CmdLine = `cmd.exe /c "ping -n 5 127.0.0.1 >nul & ` + apagar + `"`
	return cmd.Start()
}
