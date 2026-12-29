package web

import (
	"encoding/json"
	"net/http"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/araclar"
)

const ozetKarti = 90 // saniye

// Brief, araclar.Face'i karşılar: istenen günün özeti kişinin yüzünde kart
// olur. Mail sayısı da yazdığı için PIN'siz LG ekranında çıkmaz.
func (s *Server) Brief(userID int64, title string, lines []string) {
	s.SetFace(FaceCommand{Mode: FaceShowing, Title: title, Lines: lines, Secs: ozetKarti, For: userID, Private: true})
}

// sabahOzeti: kişi sabah ekrana dokundu. Bugünün özeti daha gösterilmediyse
// sadece dokunduğu ekrana döner; o ekran boşalınca gösterir ve okur.
func (s *Server) sabahOzeti(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r)
	if s.tools == nil {
		writeJSON(w, 200, nil)
		return
	}
	o, ok, err := s.tools.SabahOzeti(r.Context(), u)
	if err != nil {
		failErr(w, err)
		return
	}
	if !ok {
		writeJSON(w, 200, nil)
		return
	}
	writeJSON(w, 200, map[string]any{"baslik": o.Baslik, "satirlar": o.Satirlar, "sure": ozetKarti, "ses": s.utter(u, o.Soz)})
}

// Pomodoro, araclar.Face'i karşılar: yüzdeki sayacı başlatır, değiştirir ya da (nil) kaldırır.
func (s *Server) Pomodoro(userID int64, d *araclar.PomodoroDurum) {
	if b, err := json.Marshal(map[string]any{"kind": "pomodoro", "kime": userID, "pomodoro": d}); err == nil {
		s.hub.sendTo(userID, b)
	}
}

func (s *Server) pomodoro(w http.ResponseWriter, r *http.Request) {
	if s.tools == nil {
		writeJSON(w, 200, nil)
		return
	}
	d, err := s.tools.Pomodoro(r.Context(), userFrom(r).ID)
	if err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 200, d)
}
