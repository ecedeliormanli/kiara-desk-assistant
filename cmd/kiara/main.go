// kiara, Kiara'nın beynidir: netbook'ta çalışan tek program.
//
//	kiara serve                         sunucuyu başlatır
//	kiara kullanici-ekle -ad Efe -renk "#e91e63" -pin 1234
//	kiara pin-degistir  -ad Efe -pin 4321
//	kiara renk-degistir -ad Efe -renk "#ff70b5" -goz "#ff2d78"   ekran + göz rengi
//	kiara kullanicilar
//	kiara yedekle -dosya /tmp/kiara.db
//	kiara mail-ekle     -ad Efe         Gmail bildirimi; uygulama şifresini sorar
//	kiara mail-sil      -ad Efe
//	kiara harcama                       bu ayın Claude harcaması, ses ve dinleme sayaçları
//	kiara ses-dene                      gerçek Google sesini ve ücret frenini dener
//	kiara dinle-dene                    gerçek Groq'u ve kullanım frenini dener
//	kiara gizli-uret                    MCP için rastgele gizli adres üretir
//
// Gizli anahtarlar koda yazılmaz; ortam değişkeninden gelir (netbook'ta
// /etc/kiara/kiara.env, sadece root okuyabilir):
//
//	ANTHROPIC_API_KEY     Kiara'nın beyni (yoksa sadece ekran olarak çalışır)
//	KIARA_GITHUB_TOKEN    GitHub takibi, salt-okunur (yoksa kapalı)
//	KIARA_GOOGLE_TTS_KEY  Kiara'nın sesi (yoksa sadece yazar)
//	KIARA_GROQ_KEY        Kiara'nın kulağı, kartsız ücretsiz hesap (yoksa dinleyemez)
//	KIARA_MCP_SECRET      claude.ai bağlayıcısının gizli adresi (yoksa MCP kapalı);
//	                      üretmek için: kiara gizli-uret
//
// Eve özel ayarlar da (kişiler, konum, sesler) aynı dosyadan gelir; koda
// yazılmaz. Listesi: .env.example ve kiara serve -h.
package main

import (
	"crypto/rand"
	"encoding/hex"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/store"
)

const defaultDB = "/var/lib/kiara/kiara.db"

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	cmd, args := os.Args[1], os.Args[2:]
	var err error
	switch cmd {
	case "serve":
		err = serve(args)
	case "kullanici-ekle":
		err = addUser(args)
	case "pin-degistir":
		err = changePin(args)
	case "renk-degistir":
		err = changeColor(args)
	case "kullanicilar":
		err = listUsers(args)
	case "yedekle":
		err = backupOnce(args)
	case "harcama":
		err = spending(args)
	case "mail-ekle":
		err = addMail(args)
	case "mail-sil":
		err = removeMail(args)
	case "ses-dene":
		err = tryVoice(args)
	case "dinle-dene":
		err = tryEar(args)
	case "gizli-uret":
		b := make([]byte, 24)
		rand.Read(b)
		fmt.Println(hex.EncodeToString(b))
	default:
		usage()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "hata:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, `kullanım: kiara <komut> [seçenekler]
  serve            sunucuyu başlat
  kullanici-ekle   -ad Efe -renk "#e91e63" -pin 1234
  pin-degistir     -ad Efe -pin 4321
  renk-degistir    -ad Efe -renk "#ff70b5" -goz "#ff2d78" (ekran + göz rengi)
  kullanicilar     kullanıcıları listele
  yedekle          -dosya yol.db
  mail-ekle        -ad Efe (Gmail adresini ve uygulama şifresini sorar)
  mail-sil         -ad Efe
  harcama          bu ayın Claude harcaması (kişi kişi), ses ve dinleme sayaçları
  ses-dene         gerçek Google sesini ve ücret frenini 40 harfle dene
  dinle-dene       gerçek Groq'u ve kullanım frenini tek kayıtla dene
  gizli-uret       MCP için rastgele gizli adres üret`)
	os.Exit(2)
}

func openDB(fs *flag.FlagSet, args []string) (*store.Store, error) {
	db := fs.String("db", defaultDB, "veritabanı dosyası")
	if err := fs.Parse(args); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(*db), 0o750); err != nil {
		return nil, err
	}
	return store.Open(*db)
}
