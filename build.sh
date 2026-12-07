#!/bin/bash
# Gera o programa para Windows e para Linux na pasta dist/.
# Para embutir a chave de acesso do Google do Barão (opcional):
#   CHAVE_ID=... CHAVE_SEGREDO=... ./build.sh
set -e
cd "$(dirname "$0")"
export PATH="$HOME/sdk/go/bin:$PATH" GOTOOLCHAIN=local CGO_ENABLED=0
X=""
[ -n "$CHAVE_ID" ] && X="-X main.chaveID=$CHAVE_ID -X main.chaveSegredo=$CHAVE_SEGREDO"
# confere a sintaxe do código da tela (ui/index.html), se houver Node neste computador
if command -v node >/dev/null; then
  T=$(mktemp --suffix=.js)
  python3 -c "import sys; s=open('ui/index.html',encoding='utf-8').read(); i=s.index('<script>')+8; open(sys.argv[1],'w',encoding='utf-8').write(s[i:s.index('</script>',i)])" "$T"
  node --check "$T"; rm -f "$T"
fi
go vet ./...
go test ./...
GOOS=windows GOARCH=amd64 go vet ./...
# ícone e dados do programa no .exe (ferramenta go-winres; sem ela o .exe sai sem ícone)
WINRES=${WINRES:-$(command -v go-winres || true)}
V=$(grep -o 'const versao = "[^"]*"' main.go | cut -d'"' -f2)
if [ -n "$WINRES" ]; then
  "$WINRES" simply --arch amd64 --manifest gui --icon winres/icone.png --product-name "Baron Mount" \
    --file-description "Baron Mount" --product-version "$V" --file-version "$V" \
    --copyright "© 2026 Baron Storage" --original-filename BaronMount.exe
else
  echo "aviso: go-winres não encontrado; o .exe vai sair sem ícone"
fi
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-H windowsgui -s -w $X" -o dist/BaronMount.exe .
GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w $X" -o dist/baron-mount-linux .
GOOS=linux GOARCH=arm64 go build -trimpath -ldflags "-s -w $X" -o dist/baron-mount-linux-arm64 .
ls -la dist/
sha256sum dist/BaronMount.exe dist/baron-mount-linux dist/baron-mount-linux-arm64
