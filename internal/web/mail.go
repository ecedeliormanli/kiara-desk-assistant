package web

import (
	"context"
	"fmt"
	"net/http"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/mail"
)

// SetMail, mail takibini bağlar (internal/mail). Herkes sadece kendi mailini görür.
func (s *Server) SetMail(w *mail.Watcher) { s.mail = w }

func (s *Server) mailbox(w http.ResponseWriter, r *http.Request) {
	st := mail.State{}
	if s.mail != nil {
		st = s.mail.State(userFrom(r).ID)
	}
	if st.List == nil {
		st.List = []mail.Message{}
	}
	writeJSON(w, 200, st)
}

// mailCard, kartı sadece o kişinin kendi oturumlarına yollar. LG ekranında
// çıkmaz: orada PIN yok, yanından geçen herkes okur.
func (s *Server) mailCard(userID int64, trTitle, enTitle string, lines func(en bool) []string, secs int) {
	u, err := s.st.User(context.Background(), userID)
	if err != nil {
		return
	}
	title := trTitle
	if u.English() {
		title = enTitle
	}
	s.SetFace(FaceCommand{Mode: FaceShowing, Title: title, Lines: lines(u.English()), Secs: secs, For: userID, Private: true})
}

// NewMail, mail.Notifier'ı karşılar: yeni gelenlerin kimden olduğu ve konusu.
// Sesli okunmaz, böylece Google ses harfi harcanmaz.
func (s *Server) NewMail(userID int64, news []mail.Message) {
	tr, en := "Yeni mail", "New mail"
	if len(news) > 1 {
		tr, en = fmt.Sprintf("%d yeni mail", len(news)), fmt.Sprintf("%d new emails", len(news))
	}
	s.mailCard(userID, tr, en, func(en bool) []string {
		var out []string
		for _, m := range news[:min(len(news), 4)] {
			if m.Subject == "" {
				if m.Subject = "(konu yok)"; en {
					m.Subject = "(no subject)"
				}
			}
			out = append(out, m.From+": "+m.Subject)
		}
		return out
	}, 20)
}

// MailLocked: Google şifresi değişince uygulama şifreleri de silinir; sessizce durmasın.
func (s *Server) MailLocked(userID int64) {
	s.mailCard(userID, "Maillerine bakamıyorum", "I can't check your mail", func(en bool) []string {
		if en {
			return []string{"Google no longer accepts the app password. A new one is needed."}
		}
		return []string{"Google uygulama şifresini kabul etmiyor. Yenisi gerekiyor."}
	}, 60)
}
