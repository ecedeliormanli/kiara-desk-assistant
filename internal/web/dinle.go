package web

import (
	"context"
	"errors"
	"io"
	"log"
	"net/http"
	"time"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/kulak"
)

// SetEar, Kiara'nın kulağını bağlar.
func (s *Server) SetEar(e *kulak.Ear) { s.ear = e }

// listen: gövdedeki kaydı (sıkıştırılmış ya da WAV) yazıya çevirir. Cevap vermez; sayfa duyulan
// yazıyı gösterir ve yazılmış mesaj gibi /api/kiara'ya yollar.
func (s *Server) listen(w http.ResponseWriter, r *http.Request) {
	if s.ear == nil {
		fail(w, http.StatusServiceUnavailable, "kulağım henüz bağlı değil (anahtar yok)")
		return
	}
	wav, err := io.ReadAll(http.MaxBytesReader(w, r.Body, kulak.MaxBytes))
	if err != nil {
		fail(w, http.StatusBadRequest, "ses kaydı anlaşılamadı")
		return
	}
	size := len(wav)
	wav = kulak.Unpack(wav)
	ctx, cancel := context.WithTimeout(r.Context(), askTimeout)
	defer cancel()
	t := time.Now()
	text, err := s.ear.Listen(ctx, userFrom(r), wav)
	switch {
	case errors.Is(err, kulak.ErrBadAudio):
		fail(w, http.StatusBadRequest, "ses kaydı anlaşılamadı")
	case errors.Is(err, kulak.ErrFull):
		log.Printf("dinleme durdu: %v", err)
		fail(w, http.StatusTooManyRequests, "şimdilik dinleme hakkım doldu, bana yazabilirsin")
	case err != nil:
		log.Printf("dinleyemedim: %v", err)
		fail(w, http.StatusBadGateway, "şu an duyamıyorum, birazdan tekrar dene")
	default:
		// ne söylendiği günlüğe yazılmaz
		log.Printf("dinledim: %d KB, %d ms, %d harf", size/1024, time.Since(t).Milliseconds(), len([]rune(text)))
		writeJSON(w, 200, map[string]string{"duydum": text})
	}
}
