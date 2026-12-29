package web

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/araclar"
	"github.com/ecedeliormanli/kiara-desk-assistant/internal/ses"
	"github.com/ecedeliormanli/kiara-desk-assistant/internal/store"
)

// Zamanlı kartların API'si. Herkes sadece kendi kartlarını görür ve değiştirir.

type kartJSON struct {
	ID      int64  `json:"id"`
	Ad      string `json:"ad"`      // kişinin yazdığı başlık, boş olabilir
	Gorunen string `json:"gorunen"` // listede görünen ad
	Yazi    string `json:"yazi"`
	Hava    bool   `json:"hava"`
	UV      bool   `json:"uv"`
	Ozet    bool   `json:"ozet"`
	Basla   string `json:"basla"` // "07:15"
	Bitir   string `json:"bitir"`
	Gunler  int    `json:"gunler"` // bit 0 = pazar; 0 = bir kez, Tarih gününde
	Tarih   string `json:"tarih"`
	Alarm   bool   `json:"alarm"`
	Acik    bool   `json:"acik"`
	Gecti   bool   `json:"gecti"` // bir kerelik kartın vakti geçti
}

func saatYaz(dk int) string {
	return time.Date(2000, 1, 1, 0, dk, 0, 0, time.UTC).Format("15:04")
}

// saatOku: "07:15" → 435. Bitiş olarak yazılan 00:00 gece yarısıdır.
func saatOku(s string, bitis bool) (int, bool) {
	if len(s) > 5 { // bazı tarayıcılar saniyeyi de yollar
		s = s[:5]
	}
	v, err := time.Parse("15:04", s)
	if err != nil {
		return 0, false
	}
	dk := v.Hour()*60 + v.Minute()
	if bitis && dk == 0 {
		dk = 24 * 60
	}
	return dk, true
}

func (s *Server) kartlar(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r)
	cs, err := s.st.Cards(r.Context(), u.ID)
	if err != nil {
		failErr(w, err)
		return
	}
	out := []kartJSON{}
	for _, c := range cs {
		out = append(out, kartJSON{c.ID, c.Title, araclar.KartAdi(c, u.English()), c.Text, c.Weather, c.UV, c.Brief,
			saatYaz(c.Start), saatYaz(c.End), c.Days, c.Date, c.Alarm, c.Enabled, s.tools.KartGecti(c)})
	}
	writeJSON(w, 200, out)
}

func (s *Server) kartKaydet(w http.ResponseWriter, r *http.Request) {
	var in kartJSON
	if err := readJSON(r, &in); err != nil {
		fail(w, 400, "geçersiz istek")
		return
	}
	basla, ok1 := saatOku(in.Basla, false)
	bitir, ok2 := saatOku(in.Bitir, true)
	if !ok1 || !ok2 {
		fail(w, 400, "saati 07:15 gibi yaz")
		return
	}
	u := userFrom(r)
	c, err := s.tools.KartKaydet(r.Context(), store.Card{ID: in.ID, UserID: u.ID, Title: in.Ad, Text: in.Yazi, Weather: in.Hava, UV: in.UV, Brief: in.Ozet,
		Start: basla, End: bitir, Days: in.Gunler, Date: in.Tarih, Alarm: in.Alarm, Enabled: in.Acik})
	if errors.Is(err, araclar.ErrKart) {
		fail(w, 400, err.Error())
		return
	}
	if err != nil {
		failErr(w, err)
		return
	}
	s.kartHaber(u.ID, false, "")
	writeJSON(w, 200, map[string]int64{"id": c.ID})
}

func (s *Server) kartSil(w http.ResponseWriter, r *http.Request) {
	id, ok := taskID(r)
	if !ok {
		fail(w, 400, "geçersiz istek")
		return
	}
	u := userFrom(r)
	if err := s.st.DeleteCard(r.Context(), u.ID, id); err != nil {
		failErr(w, err)
		return
	}
	s.kartHaber(u.ID, false, "")
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// simdikiKartlar: yüz, şu an gözlerin altında duracak kartları buradan alır.
func (s *Server) simdikiKartlar(w http.ResponseWriter, r *http.Request) {
	ks, err := s.tools.SimdikiKartlar(r.Context(), userFrom(r))
	if err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 200, ks)
}

func (s *Server) kartDene(w http.ResponseWriter, r *http.Request) {
	id, ok := taskID(r)
	if !ok {
		fail(w, 400, "geçersiz istek")
		return
	}
	k, err := s.tools.KartDene(r.Context(), userFrom(r), id)
	if err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 200, k)
}

// kartHaber, kişinin ekranlarına "kartlarına yeniden bak" der; soz varsa
// alarmdan sonra (alarm yoksa hemen) okunur.
func (s *Server) kartHaber(userID int64, cal bool, soz string) {
	m := map[string]any{"kind": "kart", "kime": userID, "cal": cal}
	if soz != "" {
		if u, err := s.st.User(context.Background(), userID); err == nil {
			m["ses"] = s.utter(u, soz)
		}
	}
	if b, err := json.Marshal(m); err == nil {
		s.hub.sendTo(userID, b)
	}
}

var zilSesi = sync.OnceValue(func() []byte { return ses.Bell().WAV() })

// zil, kart alarmının sesidir: netbook'ta üretilir, Google'a gitmez.
func (s *Server) zil(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	serveWAV(w, r, zilSesi())
}
