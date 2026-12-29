#!/usr/bin/env bash
# Geliştirme bilgisayarında çalışır: Kiara'yı netbook için (32-bit) derler, gönderir ve yeniden başlatır.
#
# KIARA_HOST: netbook'un SSH adresi, <kullanici>@<netbook-ip>.
#
#   ./scripts/deploy.sh                Kiara'nın beyni (LG ekranı daha önce açıldıysa onu da günceller)
#   ./scripts/deploy.sh ekran          ayrıca LG'nin havalı ekranını açar, her açılışta kendisi başlar
#   ./scripts/deploy.sh ekran-kapat    havalı ekranı kapatır, LG'ye normal giriş ekranı döner
set -euo pipefail
if [ -z "${KIARA_HOST:-}" ]; then
	echo "KIARA_HOST yok. Örnek: KIARA_HOST=<kullanici>@<netbook-ip> ./scripts/deploy.sh" >&2
	exit 2
fi
HOST="$KIARA_HOST"
cd "$(dirname "$0")/.."

EKRAN="${1:-}"
case "$EKRAN" in
"" | ekran) ;;
ekran-kapat)
	ssh -t "$HOST" 'sudo systemctl disable --now kiara-ekran && sudo systemctl enable --now getty@tty1 && echo "Havalı ekran kapandı."'
	exit
	;;
*)
	echo "bilinmeyen seçenek: $EKRAN (ekran ya da ekran-kapat)" >&2
	exit 2
	;;
esac

echo "==> Derleniyor (linux/386)..."
mkdir -p build
for p in kiara kiara-ekran; do
	GOOS=linux GOARCH=386 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o "build/$p" "./cmd/$p"
done

echo "==> Netbook'a gönderiliyor ($HOST)..."
scp -C build/kiara build/kiara-ekran deploy/kiara.service deploy/kiara-ekran.service "$HOST":/tmp/

echo "==> Kuruluyor (sudo şifresi sorabilir)..."
ssh -t "$HOST" "EKRAN='$EKRAN' ADRES='${HOST#*@}'"'
set -e
id kiara >/dev/null 2>&1 || sudo useradd --system --home-dir /var/lib/kiara --shell /usr/sbin/nologin kiara
sudo install -m 755 /tmp/kiara /tmp/kiara-ekran /usr/local/bin/
sudo install -m 644 /tmp/kiara.service /tmp/kiara-ekran.service /etc/systemd/system/
rm -f /tmp/kiara /tmp/kiara-ekran /tmp/kiara.service /tmp/kiara-ekran.service
sudo systemctl daemon-reload
sudo systemctl enable --quiet kiara
sudo systemctl restart kiara
if [ "$EKRAN" = ekran ]; then
	# tty1 artık havalı ekranın; giriş ekranı Ctrl+Alt+F2 ile açılır.
	sudo systemctl disable --quiet getty@tty1
	sudo systemctl enable --quiet kiara-ekran
fi
if systemctl is-enabled --quiet kiara-ekran 2>/dev/null; then
	sudo systemctl reset-failed kiara-ekran 2>/dev/null || true
	sudo systemctl restart kiara-ekran
fi
sleep 3
systemctl is-active --quiet kiara && echo "Kiara çalışıyor: http://$ADRES"
if systemctl is-enabled --quiet kiara-ekran 2>/dev/null; then
	if systemctl is-active --quiet kiara-ekran; then
		echo "LG ekranı açık. Giriş için LG klavyesinde Ctrl+Alt+F2, geri dönmek için Ctrl+Alt+F1."
	else
		echo "LG ekranı AÇILAMADI, sebebi:"
		sudo journalctl -u kiara-ekran -n 8 --no-pager
	fi
fi
'
