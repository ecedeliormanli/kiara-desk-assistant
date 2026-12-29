// Package kulak, Kiara'nın dinlemesidir: tabletin kaydettiği sesi yazıya
// çevirir. Kullanım freni buradadır: her istek ÖNCE veritabanına sayılır ve
// günlük sınır dolunca servise hiç gidilmez.
package kulak

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/ses"
	"github.com/ecedeliormanli/kiara-desk-assistant/internal/store"
)

const (
	// MaxDayRequests, herkes birlikte bir günde servise gidecek en çok kayıttır.
	// Groq'un ücretsiz hakkı günde 100 istek; bu sayı yükseltilemez.
	MaxDayRequests = 100
	// MaxBytes, tabletten kabul edilen en büyük kayıttır (25 sn, 16 kHz, 16 bit).
	MaxBytes = 25*16000*2 + 1024

	minSeconds = 0.3
	maxSeconds = 25
	quiet      = 0.003 // en gürültülü 50 ms bile bunun altındaysa boş kayıttır
)

var (
	// ErrBadAudio: gelen şey dinlenebilir bir kayıt değil.
	ErrBadAudio = errors.New("ses kaydı anlaşılamadı")
	// ErrFull: bugünkü dinleme hakkı doldu ya da servis biraz beklememizi istiyor.
	ErrFull = errors.New("dinleme hakkı doldu")
)

// Ear, sayaçlı dinleyicidir.
type Ear struct {
	st    *store.Store
	groq  *Groq
	limit int64
	now   func() time.Time
}

// New: dayLimit sadece düşürmek içindir (1..MaxDayRequests).
func New(st *store.Store, g *Groq, dayLimit int64) (*Ear, error) {
	if dayLimit < 1 || dayLimit > MaxDayRequests {
		return nil, fmt.Errorf("günlük dinleme sınırı 1 ile %d arasında olmalı", MaxDayRequests)
	}
	return &Ear{st: st, groq: g, limit: dayLimit, now: time.Now}, nil
}

// Listen, kaydı yazıya çevirir. Konuşma yoksa boş yazı döner.
func (e *Ear) Listen(ctx context.Context, u store.User, wav []byte) (string, error) {
	s, err := ses.ParseWAV(wav)
	if err != nil || s.Seconds() > maxSeconds {
		return "", ErrBadAudio
	}
	if s.Seconds() < minSeconds || loudest(s) < quiet {
		return "", nil // boş kayıt için istek harcanmaz
	}
	// Türkçe kullananla Türkçe konuşulur. İngilizce Kiara'yla iki dil de
	// konuşulabilir (kişi Türkçe konuşup İngilizce cevap alır): dili servis bulur.
	lang := "tr"
	if u.English() {
		lang = ""
	}
	h, err := e.once(ctx, u, s, wav, lang)
	if err != nil {
		return "", err
	}
	if lang == "" && !h.junk && h.text != "" && h.lang != "turkish" && h.lang != "english" {
		// Kısa Türkçe cümleyi başka dil sandı (ör. Azerice): bir kez Türkçe diye sor.
		if h, err = e.once(ctx, u, s, wav, "tr"); err != nil {
			return "", err
		}
	}
	if h.junk || invented(h.text) {
		return "", nil
	}
	return h.text, nil
}

// once: say, sonra tek istek.
func (e *Ear) once(ctx context.Context, u store.User, s ses.Sound, wav []byte, lang string) (heard, error) {
	ms := int64(math.Ceil(s.Seconds() * 1000))
	err := e.st.ReserveSTT(ctx, e.now().Format("2006-01-02"), u.ID, ms, e.limit)
	if errors.Is(err, store.ErrSTTDay) {
		return heard{}, fmt.Errorf("%w: %w", ErrFull, err)
	}
	if err != nil {
		return heard{}, err
	}
	h, err := e.groq.transcribe(ctx, wav, lang)
	if errors.Is(err, errBusy) {
		return heard{}, fmt.Errorf("%w: %w", ErrFull, err)
	}
	return h, err
}

// loudest, kaydın en gürültülü 50 ms'sinin gücüdür (RMS).
func loudest(s ses.Sound) float64 {
	n := s.Rate / 20
	top := 0.0
	for i := 0; i < len(s.Samples); i += n {
		part := s.Samples[i:min(i+n, len(s.Samples))]
		sum := 0.0
		for _, v := range part {
			sum += v * v
		}
		top = math.Max(top, sum/float64(len(part)))
	}
	return math.Sqrt(top)
}

// Whisper, sessizlikte ve gürültüde altyazılardan ezberlediği bu cümleleri uydurur.
var inventions = []string{
	"altyazı m.k", "altyazı mk", "izlediğiniz için teşekkür ederim", "izlediğiniz için teşekkürler",
	"abone olmayı unutmayın", "bir sonraki videoda görüşmek üzere", "thanks for watching", "thank you for watching",
	"subtitles by the amara.org community", "you",
}

func invented(text string) bool {
	t := strings.Trim(strings.ToLower(strings.ReplaceAll(text, "İ", "i")), " .!…,-\n\t")
	if t == "" {
		return true
	}
	for _, s := range inventions {
		if t == s {
			return true
		}
	}
	return false
}
