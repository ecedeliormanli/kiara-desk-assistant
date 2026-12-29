package web

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/akil"
	"github.com/ecedeliormanli/kiara-desk-assistant/internal/araclar"
	"github.com/ecedeliormanli/kiara-desk-assistant/internal/store"
)

// SetTools, yapay zekasız araçları (saat, zamanlayıcı, hatırlatma, not,
// hesap, hava) bağlar. Bunlar Claude'a hiç gitmez.
func (s *Server) SetTools(t *araclar.Tools) {
	s.tools = t
	t.SetKartHaber(s.kartHaber)
}

var errNoBrain = errors.New("beyin yok")

// answer: önce aile mesajı ("Cem'e yemek hazır de") ve yapay zekasız araçlar; cümle onlara ait değilse Claude.
func (s *Server) answer(ctx context.Context, u store.User, msg string) (akil.Answer, error) {
	if a, ok, err := s.mesajCumlesi(ctx, u, msg); ok || err != nil {
		return a, err
	}
	if s.tools != nil {
		text, ok, err := s.tools.Handle(ctx, u, msg)
		if err != nil {
			return akil.Answer{}, err
		}
		if ok {
			return akil.Answer{Text: text}, nil
		}
	}
	if s.brain == nil {
		return akil.Answer{}, errNoBrain
	}
	return s.brain.Ask(ctx, u, msg)
}

// askTimeout: netbook yavaş, Wi-Fi zayıf; model cevabı için bu kadar bekleriz.
const askTimeout = 60 * time.Second

func (s *Server) noBrain(w http.ResponseWriter) bool {
	if s.brain != nil {
		return false
	}
	fail(w, http.StatusServiceUnavailable, "Kiara'nın beyni henüz bağlı değil (API anahtarı yok)")
	return true
}

// ask: kişi Kiara'ya bir şey yazdı.
func (s *Server) ask(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Message string `json:"mesaj"`
	}
	if err := readJSON(r, &in); err != nil {
		fail(w, 400, "geçersiz istek")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), askTimeout)
	defer cancel()
	a, err := s.answer(ctx, userFrom(r), in.Message)
	if errors.Is(err, errNoBrain) {
		s.noBrain(w)
		return
	}
	if err != nil {
		failErr(w, err)
		return
	}
	a.Voice = s.Say(userFrom(r), a.Text)
	writeJSON(w, 200, a)
}

// confirm: ekrandaki Evet/Hayır (şimdilik sadece görev silme).
func (s *Server) confirm(w http.ResponseWriter, r *http.Request) {
	if s.noBrain(w) {
		return
	}
	var in struct {
		ID  int64 `json:"id"`
		Yes bool  `json:"evet"`
	}
	if err := readJSON(r, &in); err != nil {
		fail(w, 400, "geçersiz istek")
		return
	}
	a, err := s.brain.Confirm(r.Context(), userFrom(r), in.ID, in.Yes)
	if err != nil {
		failErr(w, err)
		return
	}
	a.Voice = s.Say(userFrom(r), a.Text)
	writeJSON(w, 200, a)
}
