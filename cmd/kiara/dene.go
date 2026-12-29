package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/kulak"
	"github.com/ecedeliormanli/kiara-desk-assistant/internal/ses"
	"github.com/ecedeliormanli/kiara-desk-assistant/internal/store"
)

// tryVoice, sesi açmadan önce yapılan denemedir: bugünkü sınırı 40 harfe
// indirir, bir cümle söyletir ve ikincisinin Google'a GİTMEDİĞİNİ gösterir.
// Harfler gerçek sayaca yazılır.
func tryVoice(args []string) error {
	fs := flag.NewFlagSet("ses-dene", flag.ExitOnError)
	voiceSpec := ayar(fs, "sesler", "KIARA_SESLER", seslerAciklama+"; listedeki ilk ses denenir")
	url := fs.String("ses-adres", ses.GoogleURL, "ses servisi (sadece denemeler için değiştirilir)")
	st, err := openDB(fs, args)
	if err != nil {
		return err
	}
	defer st.Close()
	key := strings.TrimSpace(os.Getenv("KIARA_GOOGLE_TTS_KEY"))
	if key == "" {
		return errors.New("KIARA_GOOGLE_TTS_KEY yok")
	}
	voice, err := firstVoice(*voiceSpec)
	if err != nil {
		return err
	}
	ctx := context.Background()
	used := func() (n, requests int64, err error) {
		us, err := st.TTSUsageFor(ctx, time.Now().Format("2006-01-02"))
		for _, u := range us {
			n += u.Chars
			requests += u.Requests
		}
		return n, requests, err
	}
	before, r0, err := used()
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "kiara-ses")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	limits := ses.Limits{Month: ses.MaxMonthChars, Day: before + 40}
	sp, err := ses.New(st, ses.NewGoogle(key, *url), map[string]ses.Voice{"deneme": voice}, limits, dir)
	if err != nil {
		return err
	}
	const sentence = "Hello, this is Kiara."
	u := store.User{Name: "deneme"}
	t := time.Now()
	b, err := sp.Speak(ctx, u, sentence)
	if err != nil {
		return fmt.Errorf("ses gelmedi: %w", err)
	}
	fmt.Printf("1) Google sesi geldi: %d KB, %.1f saniyede\n", len(b)/1024, time.Since(t).Seconds())
	if _, err = sp.Speak(ctx, u, "This sentence must never reach Google."); !errors.Is(err, store.ErrTTSDay) {
		return fmt.Errorf("FREN TUTMADI, sesi açma: %v", err)
	}
	after, r1, err := used()
	if err != nil {
		return err
	}
	if after-before != int64(len(sentence)) || r1-r0 != 1 {
		return fmt.Errorf("SAYAÇ YANLIŞ, sesi açma: %d harf, %d istek", after-before, r1-r0)
	}
	fmt.Printf("2) Fren tuttu: ikinci cümle gönderilmedi. Sayaç: bugün %d harf\n", after)
	return nil
}

// firstVoice, -sesler listesindeki ilk kişinin sesidir.
func firstVoice(spec string) (ses.Voice, error) {
	vs, err := ses.ParseVoices(spec)
	if err != nil {
		return ses.Voice{}, err
	}
	name, _, _ := strings.Cut(strings.TrimLeft(spec, ", "), "=")
	v, ok := vs[strings.ToLower(strings.TrimSpace(name))]
	if !ok {
		return ses.Voice{}, errors.New("ses seçilmemiş: KIARA_SESLER ya da -sesler boş")
	}
	return v, nil
}

// tryEar, dinlemeyi açmadan önce yapılan denemedir: hazır bir cümleyi yazıya
// çevirtir, sınır dolunca ikincisinin servise GİTMEDİĞİNİ gösterir.
func tryEar(args []string) error {
	fs := flag.NewFlagSet("dinle-dene", flag.ExitOnError)
	url := fs.String("dinle-adres", kulak.GroqURL, "sesten yazıya servisi (sadece denemeler için değiştirilir)")
	model := fs.String("dinle-model", kulak.GroqModel, "sesten yazıya modeli")
	st, err := openDB(fs, args)
	if err != nil {
		return err
	}
	defer st.Close()
	key := strings.TrimSpace(os.Getenv("KIARA_GROQ_KEY"))
	if key == "" {
		return errors.New("KIARA_GROQ_KEY yok")
	}
	ctx := context.Background()
	used := func() (n int64, err error) {
		us, err := st.STTUsageFor(ctx, time.Now().Format("2006-01-02"))
		for _, u := range us {
			n += u.Requests
		}
		return n, err
	}
	before, err := used()
	if err != nil {
		return err
	}
	ear, err := kulak.New(st, kulak.NewGroq(key, *url, *model), before+1)
	if err != nil {
		return err
	}
	wav, _, err := ses.Sample()
	if err != nil {
		return err
	}
	u := store.User{Name: "deneme", Lang: "en"}
	t := time.Now()
	text, err := ear.Listen(ctx, u, wav)
	if err != nil {
		return fmt.Errorf("dinleyemedim: %w", err)
	}
	fmt.Printf("1) Duydum: %q (%.1f saniyede)\n", text, time.Since(t).Seconds())
	if _, err = ear.Listen(ctx, u, wav); !errors.Is(err, store.ErrSTTDay) {
		return fmt.Errorf("FREN TUTMADI, dinlemeyi açma: %v", err)
	}
	after, err := used()
	if err != nil {
		return err
	}
	if after-before != 1 {
		return fmt.Errorf("SAYAÇ YANLIŞ, dinlemeyi açma: %d istek", after-before)
	}
	fmt.Printf("2) Fren tuttu: ikinci kayıt gönderilmedi. Sayaç: bugün %d / %d kayıt\n", after, kulak.MaxDayRequests)
	return nil
}
