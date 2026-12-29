package web

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/ses"
	"github.com/ecedeliormanli/kiara-desk-assistant/internal/store"
)

const (
	voiceKeep    = 10 * time.Minute // cevap bu kadar süre dinlenebilir
	voiceMax     = 50
	voiceTimeout = 40 * time.Second
)

// utterance, söylenmeyi bekleyen bir cevaptır. Ses, bir ekran isteyince
// üretilir: kimse dinlemiyorsa hiç harf harcanmaz.
type utterance struct {
	user store.User
	text string
	at   time.Time

	once sync.Once // başarısız istek yeniden denenmez (her deneme harf harcar)
	wav  []byte
	err  error
}

type voices struct {
	mu      sync.Mutex
	speaker *ses.Speaker // nil: Google anahtarı yok, ses kapalı
	waiting map[string]*utterance
}

// SetSpeaker, Kiara'nın sesini açar.
func (s *Server) SetSpeaker(sp *ses.Speaker) { s.voices.speaker = sp }

// Say, metni kişinin açık yüz ekranlarında seslendirir ve sesin adresini
// döner. Ses kapalıysa ya da kişinin sesi seçilmediyse hiçbir şey yapmaz.
func (s *Server) Say(u store.User, text string) string {
	url := s.utter(u, text)
	if url == "" {
		return ""
	}
	msg, err := json.Marshal(map[string]any{"kind": "ses", "kime": u.ID, "adres": url})
	if err == nil {
		s.hub.sendTo(u.ID, msg)
	}
	return url
}

// utter, metni söylenmeye hazırlar ama ekranlara haber vermez; adresini
// alan ekran isterse çalar.
func (s *Server) utter(u store.User, text string) string {
	sp := s.voices.speaker
	if sp == nil || text == "" || !sp.HasVoice(u) {
		return ""
	}
	b := make([]byte, 12)
	rand.Read(b)
	id := hex.EncodeToString(b)
	now := time.Now()

	s.voices.mu.Lock()
	if s.voices.waiting == nil {
		s.voices.waiting = map[string]*utterance{}
	}
	oldest := ""
	for k, w := range s.voices.waiting {
		if now.Sub(w.at) > voiceKeep {
			delete(s.voices.waiting, k)
		} else if oldest == "" || w.at.Before(s.voices.waiting[oldest].at) {
			oldest = k
		}
	}
	if len(s.voices.waiting) >= voiceMax {
		delete(s.voices.waiting, oldest)
	}
	s.voices.waiting[id] = &utterance{user: u, text: text, at: now}
	s.voices.mu.Unlock()

	return "/api/ses/" + id
}

// voice, bir cevabın sesini verir. Sadece cevabın sahibi dinleyebilir.
func (s *Server) voice(w http.ResponseWriter, r *http.Request) {
	s.voices.mu.Lock()
	sp, x := s.voices.speaker, s.voices.waiting[r.PathValue("id")]
	s.voices.mu.Unlock()
	if sp == nil || x == nil || x.user.ID != userFrom(r).ID || time.Since(x.at) > voiceKeep {
		fail(w, http.StatusNotFound, "ses bulunamadı")
		return
	}
	x.once.Do(func() {
		// Ekran bağlantıyı kesse de iş bitsin: harfler zaten sayıldı.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), voiceTimeout)
		defer cancel()
		t := time.Now()
		x.wav, x.err = sp.Speak(ctx, x.user, x.text)
		if x.err != nil {
			log.Printf("ses yok, sadece yazı: %v", x.err)
		} else {
			log.Printf("ses hazır: %d KB, %d ms", len(x.wav)/1024, time.Since(t).Milliseconds())
		}
	})
	switch {
	case x.err == nil:
		serveWAV(w, r, x.wav)
	case errors.Is(x.err, store.ErrTTSMonth), errors.Is(x.err, store.ErrTTSDay):
		fail(w, http.StatusTooManyRequests, "ses hakkım doldu, şimdilik yazıyla cevap veriyorum")
	default:
		fail(w, http.StatusServiceUnavailable, "şu an ses veremiyorum")
	}
}

// voiceSample: tabletin ses çalabildiğini ve netbook'un hızını dener. Google'a gitmez.
func (s *Server) voiceSample(w http.ResponseWriter, r *http.Request) {
	b, d, err := ses.Sample()
	if err != nil {
		failErr(w, err)
		return
	}
	log.Printf("ses denemesi: efekt %d ms sürdü", d.Milliseconds())
	serveWAV(w, r, b)
}

// serveWAV düz PCM verir. μ-law ile küçültme: Android 4.2 onu hep 8 kHz sanıp ağır çekimde çalar.
func serveWAV(w http.ResponseWriter, r *http.Request, b []byte) {
	w.Header().Set("Content-Type", "audio/wav")
	w.Header().Set("Cache-Control", "private, max-age=600")
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(b)) // iPad parça parça ister
}
