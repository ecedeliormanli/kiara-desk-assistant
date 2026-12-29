package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"math"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/akil"
	"github.com/ecedeliormanli/kiara-desk-assistant/internal/araclar"
	"github.com/ecedeliormanli/kiara-desk-assistant/internal/core"
	"github.com/ecedeliormanli/kiara-desk-assistant/internal/ekran/veri"
	"github.com/ecedeliormanli/kiara-desk-assistant/internal/github"
	"github.com/ecedeliormanli/kiara-desk-assistant/internal/kulak"
	"github.com/ecedeliormanli/kiara-desk-assistant/internal/mail"
	"github.com/ecedeliormanli/kiara-desk-assistant/internal/mcpsrv"
	"github.com/ecedeliormanli/kiara-desk-assistant/internal/ses"
	"github.com/ecedeliormanli/kiara-desk-assistant/internal/web"
)

func serve(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	addr := fs.String("adres", ":80", "dinlenecek adres")
	backupDir := fs.String("yedek-klasoru", "/var/lib/kiara/yedek", "gece yedeklerinin klasörü")
	keep := fs.Int("yedek-sayisi", 7, "saklanacak gece yedeği sayısı")
	model := fs.String("model", akil.HaikuModel, "Claude modeli")
	budget := fs.Float64("ay-butce", 3, "Kiara'nın aylık Claude bütçesi, dolar (0 = sınırsız)")
	daily := fs.Int("gunluk-sinir", 20, "kişi başı günlük mesaj sınırı (0 = sınırsız)")
	unlimited := ayar(fs, "sinirsiz", "KIARA_SINIRSIZ", "günlük sınıra takılmayanlar, virgülle (boş = sınır herkese)")
	english := ayar(fs, "ingilizce", "KIARA_INGILIZCE", "dilini henüz seçmemişlerden İngilizce başlayacaklar, virgülle (herkes menüden değiştirebilir)")
	ghOwner := ayar(fs, "github-kisi", "KIARA_GITHUB_KISI", "GitHub bilgilerini ve harcamayı görebilen, netbook ekranı kendisine ait olan tek kişi (boş = GitHub takibi kapalı)")
	ghEvery := fs.Duration("github-aralik", 5*time.Minute, "GitHub'a ne sıklıkla bakılsın")
	mcpAddr := fs.String("mcp-adres", "127.0.0.1:8787", "claude.ai bağlayıcısının (MCP) kapısı; sadece tünel buraya bağlanır")
	mcpUser := ayar(fs, "mcp-kisi", "KIARA_MCP_KISI", "claude.ai'den gelen istekler kimin adına (boş = MCP kapalı)")
	yer := ayar(fs, "konum-adi", "KIARA_KONUM_ADI", "hava durumunun yeri (boş = hava kapalı)")
	enlem := ayar(fs, "enlem", "KIARA_ENLEM", "hava durumu için enlem, ör. 48.85 (boş = hava kapalı)")
	boylam := ayar(fs, "boylam", "KIARA_BOYLAM", "hava durumu için boylam, ör. 2.35 (boş = hava kapalı)")
	uvSaat := fs.String("uv-saat", "08:30", "her gün herkesin yüzüne UV kartı (SS:DD, boş = kapalı)")
	voiceSpec := ayar(fs, "sesler", "KIARA_SESLER", seslerAciklama+" (boş = ses kapalı)")
	voiceMonth := fs.Int64("ses-ay-sinir", ses.MaxMonthChars, "aylık ses harf sınırı (yükseltilemez, sadece düşürülür)")
	voiceDay := fs.Int64("ses-gun-sinir", ses.MaxDayChars, "günlük ses harf sınırı (yükseltilemez, sadece düşürülür)")
	voiceDir := fs.String("ses-klasoru", "/var/lib/kiara/ses", "söylenmiş cümlelerin saklandığı klasör")
	muzikDir := fs.String("muzik-klasoru", "/var/lib/kiara/muzik", "şarkıların durduğu klasör")
	fotoDir := fs.String("foto-klasoru", "/var/lib/kiara/foto", "fotoğrafların durduğu klasör")
	voiceURL := fs.String("ses-adres", ses.GoogleURL, "ses servisi (sadece denemeler için değiştirilir)")
	mailEvery := fs.Duration("mail-aralik", 2*time.Minute, "Gmail'e ne sıklıkla bakılsın")
	earDay := fs.Int64("dinle-gun-sinir", kulak.MaxDayRequests, "günde en çok kaç kayıt yazıya çevrilsin (yükseltilemez, sadece düşürülür)")
	earModel := fs.String("dinle-model", kulak.GroqModel, "sesten yazıya modeli")
	earURL := fs.String("dinle-adres", kulak.GroqURL, "sesten yazıya servisi (sadece denemeler için değiştirilir)")
	st, err := openDB(fs, args)
	if err != nil {
		return err
	}
	defer st.Close()

	hub := web.NewHub()
	svc := core.New(st, hub)
	ws := web.New(svc, hub)
	srv := &http.Server{
		Addr:              *addr,
		Handler:           ws.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	lg := web.EkranAyar{Kisi: *ghOwner, Butce: *budget}

	st.SetDefaultEnglish(*english) // dilini henüz seçmemiş olanlar için

	tools := araclar.New(st, ws)
	havaYeri := "kapalı"
	if h, err := havaKur(*yer, *enlem, *boylam); err != nil {
		log.Printf("HAVA KAPALI: %v", err)
	} else if h != nil {
		tools.SetHava(h)
		havaYeri = h.Yer
	}
	if err := tools.SetUVSaat(*uvSaat); err != nil {
		return err
	}
	ws.SetTools(tools)
	lg.Hava = func(en bool) *veri.Hava { return ekranHavasi(tools.Hava(), time.Now(), en) }
	log.Printf("Araçlar açık (saat, zamanlayıcı, hatırlatma, not, hesap, hava: %s; sabah UV kartı: %s)", havaYeri, *uvSaat)

	var gh *github.Client
	if tok := strings.TrimSpace(os.Getenv("KIARA_GITHUB_TOKEN")); tok != "" && *ghOwner == "" {
		log.Print("GitHub takibi kapalı: kimin göreceği belli değil (KIARA_GITHUB_KISI ya da -github-kisi)")
	} else if tok != "" {
		gh = github.New(tok)
		lg.GitHub = gh.Last
		log.Printf("GitHub takibi açık (%s için, %s'de bir)", *ghOwner, *ghEvery)
	}

	// Hesap eklemek yeniden başlatma istemez: kiara mail-ekle
	mw := mail.NewWatcher(st, mailKeyPath(fs), mail.Server{Addr: mail.GmailAddr}, *mailEvery, ws)
	ws.SetMail(mw)
	tools.SetMail(mw.Fresh)

	ws.SetEkran(lg)
	if err := ws.SetMuzik(*muzikDir); err != nil {
		log.Printf("MÜZİK KAPALI: %v", err)
	}
	if err := ws.SetFoto(*fotoDir); err != nil {
		log.Printf("FOTOĞRAFLAR KAPALI: %v", err)
	}

	if secret := strings.TrimSpace(os.Getenv("KIARA_MCP_SECRET")); *mcpUser == "" {
		log.Print("claude.ai bağlayıcısı (MCP) kapalı: kimin adına çalışacağı belli değil (KIARA_MCP_KISI ya da -mcp-kisi)")
	} else if secret != "" {
		cfg := mcpsrv.Config{Secret: secret, User: *mcpUser, Face: ws}
		if gh != nil {
			cfg.GitHub = gh
		}
		h, err := mcpsrv.Handler(svc, cfg)
		if err != nil {
			return err
		}
		ms := &http.Server{Addr: *mcpAddr, Handler: h, ReadHeaderTimeout: 10 * time.Second}
		go func() {
			<-ctx.Done()
			ms.Close()
		}()
		go func() {
			if err := ms.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				log.Printf("MCP kapısı açılamadı: %v", err)
			}
		}()
		log.Printf("claude.ai bağlayıcısı (MCP) açık: %s, %s adına", *mcpAddr, *mcpUser)
	}

	if key := strings.TrimSpace(os.Getenv("ANTHROPIC_API_KEY")); key != "" {
		brain := akil.New(svc, akil.NewClaude(key, *model), ws)
		brain.SetLimits(akil.Limits{MonthlyUSD: *budget, DailyMessages: *daily, Unlimited: akil.UnlimitedNames(*unlimited)})
		if gh != nil {
			brain.SetGitHub(gh, *ghOwner)
		}
		ws.SetBrain(brain)
		log.Printf("Kiara'nın beyni bağlı (%s, aylık bütçe %.2f $, günlük sınır %d)", *model, *budget, *daily)
	} else {
		log.Print("ANTHROPIC_API_KEY yok: Kiara sadece ekran olarak çalışıyor")
	}

	if key := strings.TrimSpace(os.Getenv("KIARA_GOOGLE_TTS_KEY")); key != "" && *voiceSpec == "" {
		log.Print("Ses kapalı: kimseye ses seçilmemiş (KIARA_SESLER ya da -sesler)")
	} else if key != "" {
		// Ses açılamazsa Kiara yine çalışır, sadece yazar.
		vs, err := ses.ParseVoices(*voiceSpec)
		var sp *ses.Speaker
		if err == nil {
			sp, err = ses.New(st, ses.NewGoogle(key, *voiceURL), vs, ses.Limits{Month: *voiceMonth, Day: *voiceDay}, *voiceDir)
		}
		if err != nil {
			log.Printf("SES KAPALI: %v", err)
		} else {
			ws.SetSpeaker(sp)
			log.Printf("Kiara'nın sesi açık (ücret freni: ayda %d, günde %d harf)", *voiceMonth, *voiceDay)
		}
	} else {
		log.Print("KIARA_GOOGLE_TTS_KEY yok: Kiara sadece yazıyor")
	}

	if key := strings.TrimSpace(os.Getenv("KIARA_GROQ_KEY")); key != "" {
		ear, err := kulak.New(st, kulak.NewGroq(key, *earURL, *earModel), *earDay)
		if err != nil {
			log.Printf("DİNLEME KAPALI: %v", err)
		} else {
			ws.SetEar(ear)
			log.Printf("Kiara'nın kulağı açık (fren: günde %d kayıt)", *earDay)
		}
	} else {
		log.Print("KIARA_GROQ_KEY yok: Kiara dinleyemiyor")
	}

	// Arka plan işleri en son başlar: açılışta çalan bir hatırlatma da sesli
	// olsun, hiçbiri yarım kurulmuş sunucuyu görmesin.
	go nightlyBackups(ctx, st, *backupDir, *keep)
	go tools.Run(ctx, log.Printf)
	go mw.Run(ctx, log.Printf)
	go ws.RunKutlama(ctx, log.Printf)
	if gh != nil {
		go gh.Watch(ctx, *ghEvery, func(ch github.Change) {
			if u, err := st.UserByName(ctx, *ghOwner); err == nil {
				ws.GitHubKarti(u, ch)
			}
		}, log.Printf)
	}

	go func() {
		<-ctx.Done()
		sh, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		srv.Shutdown(sh)
	}()
	log.Printf("Kiara uyandı, %s adresinde dinliyorum (saat dilimi %s)", *addr, time.Local)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	log.Print("Kiara uyuyor, iyi geceler")
	return nil
}

// ekranHavasi, araçların önbelleğindeki havayı LG ekranına uyarlar. Ağa çıkmaz;
// 3 saatten eskiyse göstermez.
func ekranHavasi(h *araclar.Hava, now time.Time, en bool) *veri.Hava {
	if h == nil {
		return nil
	}
	t, alindi, ok := h.Son()
	if !ok || now.Sub(alindi) > 3*time.Hour {
		return nil
	}
	return &veri.Hava{Derece: int(math.Round(t.Sicaklik)), Metin: araclar.Durum(t.Kod, en), UV: t.Bugun.UV}
}
