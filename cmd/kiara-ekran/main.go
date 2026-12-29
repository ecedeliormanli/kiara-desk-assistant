// kiara-ekran, LG netbook'un kendi ekranına Kiara'nın havalı ekranını çizer.
//
//	kiara-ekran            servis: gerçek verileri Kiara sunucusundan alır
//	kiara-ekran -deneme    örnek verilerle 45 sn oynatır, sonra hız raporu yazar
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"runtime"
	"runtime/debug"
	"syscall"
	"time"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/ekran"
)

// Çekirdek konsol geçiş işaretlerini ayarı yapan iş parçacığına yollar;
// o yüzden main hep programın ana iş parçacığında kalmalı.
func init() { runtime.LockOSThread() }

func main() {
	deneme := flag.Bool("deneme", false, "örnek verilerle dene, hızı ölç")
	sonuc := flag.String("sonuc", "/tmp/kiara-ekran-sonuc.txt", "deneme raporunun yazılacağı dosya")
	fps := flag.Int("fps", 20, "saniyede kaç kare")
	adres := flag.String("adres", "http://127.0.0.1/api/ekran", "Kiara sunucusunun ekran akışı")
	konsol := flag.String("konsol", "/dev/tty1", "ekranın konsolu")
	gece := flag.String("gece", "2-8", "gece modu saatleri; boşsa hiç uyumaz")
	sessiz := flag.Duration("gece-sessiz", 30*time.Minute, "gece modu için bu kadar olaysız geçmeli")
	flag.Parse()
	ayar := ekran.Ayar{GeceSessiz: *sessiz}
	if *gece != "" {
		if n, _ := fmt.Sscanf(*gece, "%d-%d", &ayar.GeceBas, &ayar.GeceBit); n != 2 {
			fmt.Fprintln(os.Stderr, "-gece 2-8 biçiminde olmalı")
			os.Exit(2)
		}
	}
	if *fps < 1 || *fps > 60 {
		flag.Usage()
		os.Exit(2)
	}
	// Aynı bilgisayarda Kiara'nın beyni de çalışıyor: ona yer bırak.
	runtime.GOMAXPROCS(1)
	debug.SetGCPercent(50)
	syscall.Setpriority(syscall.PRIO_PROCESS, 0, 10)
	var err error
	if *deneme {
		err = denemeYap(*fps, *sonuc)
	} else {
		err = servis(*fps, *adres, *konsol, ayar)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "hata:", err)
		os.Exit(1)
	}
}

func denemeYap(fps int, dosya string) error {
	// Zayıf Wi-Fi'da SSH koparsa da deneme bitsin ve konsol geri gelsin.
	signal.Ignore(syscall.SIGHUP, syscall.SIGPIPE)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, ekran.DenemeSuresi)
	defer cancel()

	fb, err := ekran.OpenFramebuffer()
	if err != nil {
		return err
	}
	defer fb.Close()
	r, err := func() (ekran.Rapor, error) {
		kon, err := ekran.OpenConsole("")
		if err != nil {
			return ekran.Rapor{}, err
		}
		defer kon.Close()
		fb.Black()
		now := time.Now()
		var o ekran.Olcer
		s := ekran.NewSahne(ekran.NewCanvas(), ekran.Ayar{Baslik: "DENEME, ÖRNEK VERİLER"}, o.Oku, now)
		return ekran.Dongu(ctx, s, fb, fps, kon.Visible, ekran.Deneme(s, now)), nil
	}()
	if err != nil {
		return err
	}
	r.Ekran = fb.Describe()
	os.WriteFile(dosya, []byte(r.String()), 0o644)
	fmt.Print(r)
	return nil
}

func servis(fps int, adres, konsol string, ayar ekran.Ayar) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	fb, err := ekran.OpenFramebuffer()
	if err != nil {
		return err
	}
	defer fb.Close()
	kon, err := ekran.OpenConsole(konsol)
	if err != nil {
		return err
	}
	defer kon.Close()
	tuslar, err := kon.RawKeys()
	if err != nil {
		return err
	}
	fb.Black()
	log.Printf("ekran açık: %s, saniyede %d kare", fb.Describe(), fps)

	haber := make(chan ekran.Haber, 32)
	go ekran.Dinle(ctx, adres, haber)
	var o ekran.Olcer
	s := ekran.NewSahne(ekran.NewCanvas(), ayar, o.Oku, time.Now())
	cevap := make(chan ekran.Cevap, 4)
	s.Klavye(func(i ekran.Istek) {
		go func() { cevap <- ekran.Sor(ctx, adres, i) }()
	})
	var basilan []byte
	r := ekran.Dongu(ctx, s, fb, fps, kon.Visible, func() {
		basilan = basilan[:0]
		for {
			select {
			case h := <-haber:
				s.Haber(h)
			case c := <-cevap:
				s.Cevapla(c)
			case k := <-tuslar:
				basilan = append(basilan, k)
			default:
				s.Tuslar(basilan) // hangi tuş olursa olsun gece modundan da çıkarır
				return
			}
		}
	})
	r.Ekran = fb.Describe()
	log.Printf("ekran kapandı\n%s", r)
	return nil
}
