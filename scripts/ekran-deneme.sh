#!/usr/bin/env bash
# Geliştirme bilgisayarında çalışır: havalı ekranı LG'de 45 saniye dener ve hız raporunu yazar.
# Hiçbir şey kurmaz; bitince LG'nin ekranı eski haline döner.
set -euo pipefail
if [ -z "${KIARA_HOST:-}" ]; then
	echo "KIARA_HOST yok. Örnek: KIARA_HOST=<kullanici>@<netbook-ip> ./scripts/ekran-deneme.sh" >&2
	exit 2
fi
HOST="$KIARA_HOST"
cd "$(dirname "$0")/.."

echo "==> Derleniyor (linux/386)..."
mkdir -p build
GOOS=linux GOARCH=386 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o build/kiara-ekran ./cmd/kiara-ekran

echo "==> LG'ye gönderiliyor ($HOST)..."
scp build/kiara-ekran "$HOST":/tmp/

echo "==> Şimdi LG'nin ekranına bak! (sudo şifresi sorabilir, deneme 45 saniye)"
ssh -t "$HOST" 'sudo /tmp/kiara-ekran -deneme; rm -f /tmp/kiara-ekran'
