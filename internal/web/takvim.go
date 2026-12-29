package web

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/core"
)

func (s *Server) takvim(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	c, err := s.svc.Calendar(r.Context(), userFrom(r), q.Get("ilk"), q.Get("son"))
	if err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 200, c)
}

// notlar, takvime girmeden görülen notlar ve bekleyen hatırlatmalardır; ekleme ve silme takvimle ortaktır.
func (s *Server) notlar(w http.ResponseWriter, r *http.Request) {
	n, err := s.svc.Notebook(r.Context(), userFrom(r))
	if err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 200, n)
}

func (s *Server) takvimeEkle(w http.ResponseWriter, r *http.Request) {
	var in core.CalAdd
	if err := readJSON(r, &in); err != nil {
		fail(w, 400, "geçersiz istek")
		return
	}
	u := userFrom(r)
	if err := s.svc.AddToCalendar(r.Context(), u, in); err != nil {
		failErr(w, err)
		return
	}
	if in.Kind == core.CalReminder {
		s.kartHaber(u.ID, false, "") // bütün gün süren, bugünse hemen kart olur
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) takvimdenSil(w http.ResponseWriter, r *http.Request) {
	id, ok := taskID(r)
	if !ok {
		fail(w, 400, "geçersiz istek")
		return
	}
	u, tur := userFrom(r), r.PathValue("tur")
	if err := s.svc.RemoveFromCalendar(r.Context(), u, tur, id); err != nil {
		failErr(w, err)
		return
	}
	if tur == core.CalReminder {
		s.kartHaber(u.ID, false, "") // kartı da kalksın
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

const (
	kutlamaSaati  = 7 // bu saatten önce kimse uyandırılmaz
	kutlamaAralik = 15 * time.Second
)

// RunKutlama, doğum günlerinde herkesi yılda bir kez, o gün ekranı ilk
// açıkken kutlar. ctx bitene kadar döner.
func (s *Server) RunKutlama(ctx context.Context, logf func(string, ...any)) {
	tick := time.NewTicker(kutlamaAralik)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			if time.Now().Hour() >= kutlamaSaati {
				s.kutla(ctx, logf)
			}
		}
	}
}

func (s *Server) kutla(ctx context.Context, logf func(string, ...any)) {
	for id := range s.hub.acik() {
		u, err := s.st.User(ctx, id)
		if err != nil {
			continue
		}
		gs, err := s.svc.Greetings(ctx, u)
		if err != nil {
			logf("doğum günleri okunamadı: %v", err)
		}
		var soz []string
		for _, g := range gs {
			c := FaceCommand{Mode: FaceShowing, Title: g.Title, Lines: g.Lines, For: u.ID, Party: true}
			if g.PhotoID != 0 {
				c.Photo = fotoAdresi(g.PhotoID)
			}
			s.SetFace(c)
			soz = append(soz, strings.TrimPrefix(g.Title, "🎂 ")+" "+strings.Join(g.Lines, " "))
			logf("%s için doğum günü kartı: %s", u.Name, g.Title)
		}
		s.Say(u, strings.Join(soz, " "))
	}
}
