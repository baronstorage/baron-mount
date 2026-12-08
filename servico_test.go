package main

import (
	"strings"
	"testing"
)

func TestExtrasServico(t *testing.T) {
	bons := []string{"", "--bwlimit 8M", "--vfs-read-chunk-size=64M --dir-cache-time 1h", "--read-only", `--bwlimit "10M"`}
	for _, s := range bons {
		if _, err := extrasServico(s); err != nil {
			t.Errorf("deveria aceitar %q: %v", s, err)
		}
	}
	ruins := []string{"--config C:\\x.conf", "--rc", "--rc-no-auth", "--log-file C:\\Windows\\x", "--cache-dir C:\\x",
		"solto", "--bwlimit 8M outro", "--exclude-from C:\\x", "-o FileSecurity=x", "--drive-service-account-file x",
		"--password-command calc.exe", "--bwlimit=8M --rc-addr=:5572"}
	for _, s := range ruins {
		if _, err := extrasServico(s); err == nil {
			t.Errorf("deveria recusar %q", s)
		}
	}
}

func TestSecaoDrive(t *testing.T) {
	conf := "[outra]\ntype = local\n\n[conta1]\ntype = drive\nscope = drive\ntoken = {\"access_token\":\"a\"}\nteam_drive = XYZ\nservice_account_file = C:\\x.json\nclient_id = abc\n\n[conta2]\ntype = alias\nremote = C:\\\n"
	s, err := secaoDrive([]byte(conf), "conta1")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(s, "[conta1]\ntype = drive\n") || !strings.Contains(s, "token = {\"access_token\":\"a\"}") {
		t.Errorf("seção inesperada:\n%s", s)
	}
	for _, proibido := range []string{"team_drive", "service_account_file", "local", "alias", "conta2", "outra"} {
		if strings.Contains(s, proibido) {
			t.Errorf("não devia copiar %q:\n%s", proibido, s)
		}
	}
	if _, err := secaoDrive([]byte(conf), "conta2"); err == nil {
		t.Error("devia recusar login que não é do Google Drive")
	}
	if _, err := secaoDrive([]byte(conf), "conta9"); err == nil {
		t.Error("devia recusar conta que não existe")
	}
	if _, err := secaoDrive([]byte("[conta1]\ntype = drive\n"), "conta1"); err == nil {
		t.Error("devia recusar login sem código de acesso")
	}
}

func TestCitarWin(t *testing.T) {
	casos := map[string]string{
		"simples":                      "simples",
		"":                             `""`,
		"com espaco":                   `"com espaco"`,
		`C:\Program Files\x\`:          `"C:\Program Files\x\\"`,
		`C:\semespaco\`:                `C:\semespaco\`,
		`a"b`:                          `"a\"b"`,
		`a\"b`:                         `"a\\\"b"`,
		"FileSecurity=D:P(A;;FA;;;WD)": "FileSecurity=D:P(A;;FA;;;WD)",
	}
	for entrada, esperado := range casos {
		if g := citarWin(entrada); g != esperado {
			t.Errorf("citarWin(%q) = %s, esperado %s", entrada, g, esperado)
		}
	}
}

func pedidoBom() []string {
	return pedidoServico{ID: "0a1b2c3d", Conta: "conta1", Drive: "0AGrBpKs5th2jUk9PVA", Destino: "x:", Perfil: "grandes",
		Nome: "Meu acervo: fotos", Params: map[string]string{"--cache-dir": `D:\Cache Barao`, "--vfs-cache-max-size": "5G"}, Extras: "--bwlimit 8M",
		Conf: `C:\Users\Fulano de Tal\AppData\Local\BaronMount\rclone.conf`, Rclone: `C:\Users\Fulano de Tal\AppData\Local\BaronMount\bin\rclone.exe`}.args()
}

func TestPedidoELinha(t *testing.T) {
	a := pedidoBom()
	if strings.Contains(strings.Join(a, " "), `"`) {
		t.Fatal("pedido não pode ter aspas")
	}
	// Só confere os campos que não dependem de caminho do Windows quando o teste roda em outro sistema.
	m, err := lerChaves(a)
	if err != nil {
		t.Fatal(err)
	}
	if m["nome"] != "Meu acervo: fotos" || m["p--cache-dir"] != `D:\Cache Barao` || m["p--vfs-cache-max-size"] != "5G" || m["rede"] != "0" {
		t.Errorf("chaves inesperadas: %v", m)
	}
	p := pedidoServico{ID: "0a1b2c3d", Conta: "conta1", Drive: "0AGrBpKs5th2jUk9PVA", Destino: "X:", Perfil: "grandes",
		Nome: "Meu acervo fotos", Params: map[string]string{"--vfs-cache-max-size": "5G"}, Extras: "--bwlimit 8M", Rede: true}
	l, err := argsServico(p, `C:\Program Files\BaronMount\rclone.exe`, `C:\Program Files\BaronMount\service\0a1b2c3d\rclone.conf`,
		`C:\Program Files\BaronMount\service\0a1b2c3d\cache`, `C:\Program Files\BaronMount\logs\service-0a1b2c3d.log`)
	if err != nil {
		t.Fatal(err)
	}
	linha := juntarWin(l)
	esperado := `"C:\Program Files\BaronMount\rclone.exe" mount conta1: X: --config "C:\Program Files\BaronMount\service\0a1b2c3d\rclone.conf" --cache-dir "C:\Program Files\BaronMount\service\0a1b2c3d\cache" --log-file "C:\Program Files\BaronMount\logs\service-0a1b2c3d.log" --log-level INFO --log-file-max-size 10M --log-file-max-backups 2 --drive-team-drive 0AGrBpKs5th2jUk9PVA --vfs-cache-mode full --vfs-cache-max-age 24h --dir-cache-time 1000h --poll-interval 15s --vfs-refresh --vfs-cache-max-size 5G --volname "Meu acervo fotos" --network-mode -o FileSecurity=D:P(A;;FA;;;WD) --bwlimit 8M`
	if linha != esperado {
		t.Errorf("linha do serviço:\n%s\nesperado:\n%s", linha, esperado)
	}
	p.Perfil = "leitura"
	l, _ = argsServico(p, "r.exe", "c", "k", "l")
	if s := juntarWin(l); strings.Contains(s, "FileSecurity") || !strings.Contains(s, "--read-only") {
		t.Errorf("só leitura não devia liberar gravação: %s", s)
	}
	for _, ruim := range [][]string{
		{"id=XYZ"}, {"id=0a1b2c3d", "conta=../x"}, {"id=0a1b2c3d", "conta=conta1", "destino=C:"},
		{"id=0a1b2c3d", "conta=conta1", "destino=X:", "perfil=padrao", "extras=--rc"},
		{"id=0a1b2c3d", "conta=conta1", "destino=X:", "perfil=padrao", "nome=a\"b"},
	} {
		if _, err := lerPedidoServico(ruim); err == nil {
			t.Errorf("devia recusar %v", ruim)
		}
	}
}

func TestValidarParams(t *testing.T) {
	bons := map[string]string{"--buffer-size": "64M", "--vfs-cache-max-age": "1h30m", "--bwlimit": "10M", "--transfers": "8",
		"--tpslimit": "8.5", "--vfs-refresh": "1", "--log-level": "DEBUG", "--cache-dir": "/mnt/cache",
		"--log-file": "/srv/logs/x.txt", "--vfs-read-chunk-size-limit": "off", "--no-modtime": ""}
	v, err := validarParams(bons, false, "/home/x/ponto")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := v["--no-modtime"]; ok {
		t.Error("caixinha vazia não devia entrar")
	}
	esperado := "--cache-dir /mnt/cache --vfs-cache-max-age 1h30m --buffer-size 64M --vfs-read-chunk-size-limit off --bwlimit 10M --transfers 8 --tpslimit 8.5 --vfs-refresh"
	if got := strings.Join(argsParams(v, "--log-file", "--log-level"), " "); got != esperado {
		t.Errorf("args:\n%s\nesperado:\n%s", got, esperado)
	}
	ruins := []map[string]string{{"--buffer-size": "muito"}, {"--transfers": "8.5"}, {"--vfs-cache-max-age": "1 hora"},
		{"--cache-dir": "relativa"}, {"--log-file": "/srv/pasta/"}, {"--log-level": "TUDO"}, {"--config": "/x"},
		{"--cache-dir": "/home/x/ponto/cache"}, {"--buffer-size": "6\"4M"}}
	for _, r := range ruins {
		if _, err := validarParams(r, false, "/home/x/ponto"); err == nil {
			t.Errorf("devia recusar %v", r)
		}
	}
	if _, err := validarParams(map[string]string{"--log-file": "/srv/x.txt"}, true, "X:"); err == nil {
		t.Error("arquivo de registro escolhido não vale no modo serviço")
	}
	if _, err := validarExtras("--buffer-size 8M"); err == nil {
		t.Error("parâmetro com caixinha própria não devia ir no texto livre")
	}
	if _, err := validarExtras("--vfs-read-chunk-streams 4"); err != nil {
		t.Errorf("texto livre devia aceitar parâmetro sem caixinha: %v", err)
	}
}

func TestMigrarCache(t *testing.T) {
	m := Montagem{CacheDir: "/c", CacheMax: "7G"}
	migrarCache(&m)
	if m.Params["--cache-dir"] != "/c" || m.Params["--vfs-cache-max-size"] != "7G" || m.CacheDir != "" || m.CacheMax != "" {
		t.Errorf("migração errada: %+v", m)
	}
}
