package web

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/akil"
	"github.com/ecedeliormanli/kiara-desk-assistant/internal/core"
	"github.com/ecedeliormanli/kiara-desk-assistant/internal/store"
)

// Ev sayfası: aile mesajları, alışkanlıklar, ev işi sırası, yemek menüsü (static/ev.js).

// cevapla, işin sonucunu JSON olarak yazar; v nil ise sadece "tamam" der.
func cevapla(w http.ResponseWriter, v any, err error) {
	if err != nil {
		failErr(w, err)
		return
	}
	if v == nil {
		v = map[string]bool{"ok": true}
	}
	writeJSON(w, 200, v)
}

// oku, isteğin gövdesini okur; bozuksa cevabı kendisi yazar.
func oku(w http.ResponseWriter, r *http.Request, v any) bool {
	if readJSON(r, v) != nil {
		fail(w, 400, "geçersiz istek")
		return false
	}
	return true
}

func numara(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, ok := taskID(r)
	if !ok {
		fail(w, 400, "geçersiz istek")
	}
	return id, ok
}

// ---- Aile mesajları ----

// yolla, mesajı kaydeder ve alıcıların ekranlarını dürter. Mesajın kendisi canlı
// akışa konmaz (LG ekranı da dinler); ekran /api/ev/mesaj/yeni'den alır. O an
// kapalı olan ekran da açılınca oradan bulur.
func (s *Server) yolla(ctx context.Context, from store.User, to int64, text, source string) ([]store.User, error) {
	kime, err := s.svc.SendMessage(ctx, from, to, text, source)
	for _, u := range kime {
		if b, e := json.Marshal(map[string]any{"kind": "aile_mesaji", "kime": u.ID}); e == nil {
			s.hub.sendTo(u.ID, b)
		}
	}
	return kime, err
}

func (s *Server) mesajYolla(w http.ResponseWriter, r *http.Request) {
	var in struct {
		To   int64  `json:"kime"` // 0: herkese
		Text string `json:"yazi"`
	}
	if !oku(w, r, &in) {
		return
	}
	_, err := s.yolla(r.Context(), userFrom(r), in.To, in.Text, core.SourceScreen)
	cevapla(w, nil, err)
}

func (s *Server) mesajlar(w http.ResponseWriter, r *http.Request) {
	ms, err := s.svc.Messages(r.Context(), userFrom(r))
	cevapla(w, ms, err)
}

func (s *Server) yeniMesajlar(w http.ResponseWriter, r *http.Request) {
	ms, err := s.svc.Unread(r.Context(), userFrom(r))
	cevapla(w, ms, err)
}

// mesajSoyle: ekran mesajı gösterdi; bir kez zil çalar, robot da okur. Söz, cevaplarla
// aynı ücret freninden geçer. Sesi seçilmemiş kişide sadece zil çalar.
func (s *Server) mesajSoyle(w http.ResponseWriter, r *http.Request) {
	id, ok := numara(w, r)
	if !ok {
		return
	}
	u := userFrom(r)
	soz, err := s.svc.SpokenMessage(r.Context(), u, id)
	if err == nil && soz != "" {
		if b, e := json.Marshal(map[string]any{"kind": "zil", "kime": u.ID, "kac": 1, "ses": s.utter(u, soz)}); e == nil {
			s.hub.sendTo(u.ID, b)
		}
	}
	cevapla(w, nil, err)
}

func (s *Server) mesajGoruldu(w http.ResponseWriter, r *http.Request) {
	if id, ok := numara(w, r); ok {
		cevapla(w, nil, s.svc.ReadMessage(r.Context(), userFrom(r), id))
	}
}

// mesajCumlesi: Kiara'ya söylenen "Cem'e yemek hazır de". Claude'a gitmez.
func (s *Server) mesajCumlesi(ctx context.Context, u store.User, msg string) (akil.Answer, bool, error) {
	to, text, ok, err := s.svc.ParseMessage(ctx, u, msg)
	if err != nil || !ok {
		return akil.Answer{}, false, err
	}
	kime, err := s.yolla(ctx, u, to, text, core.SourceKiara)
	if err != nil {
		return akil.Answer{}, false, err
	}
	adlar := make([]string, len(kime))
	for i, k := range kime {
		adlar[i] = k.Name
	}
	cevap := "Mesajını yolladım (" + strings.Join(adlar, ", ") + "): " + text
	if u.English() {
		cevap = "Message sent (" + strings.Join(adlar, ", ") + "): " + text
	}
	s.SetFace(FaceCommand{Mode: FaceShowing, Title: u.Assistant, Lines: []string{cevap}, Secs: 20, For: u.ID, Private: true})
	return akil.Answer{Text: cevap}, true, nil
}

// ---- Alışkanlıklar ----

func (s *Server) aliskanliklar(w http.ResponseWriter, r *http.Request) {
	hs, err := s.svc.Habits(r.Context(), userFrom(r))
	cevapla(w, hs, err)
}

func (s *Server) aliskanlikEkle(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"ad"`
	}
	if oku(w, r, &in) {
		cevapla(w, nil, s.svc.AddHabit(r.Context(), userFrom(r), in.Name))
	}
}

func (s *Server) aliskanlikGunu(w http.ResponseWriter, r *http.Request) {
	id, ok := numara(w, r)
	var in core.HabitDay
	if ok && oku(w, r, &in) {
		cevapla(w, nil, s.svc.SetHabitDay(r.Context(), userFrom(r), id, in.Day, in.Done))
	}
}

func (s *Server) aliskanlikSil(w http.ResponseWriter, r *http.Request) {
	if id, ok := numara(w, r); ok {
		cevapla(w, nil, s.svc.DeleteHabit(r.Context(), userFrom(r), id))
	}
}

// ---- Ev işleri ----

func (s *Server) evIsleri(w http.ResponseWriter, r *http.Request) {
	cs, err := s.svc.Chores(r.Context())
	cevapla(w, cs, err)
}

func (s *Server) evIsiEkle(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name   string  `json:"ad"`
		People []int64 `json:"sira"`
	}
	if oku(w, r, &in) {
		cevapla(w, nil, s.svc.AddChore(r.Context(), userFrom(r), in.Name, in.People))
	}
}

func (s *Server) evIsiDevret(w http.ResponseWriter, r *http.Request) {
	if id, ok := numara(w, r); ok {
		cevapla(w, nil, s.svc.PassChore(r.Context(), id))
	}
}

func (s *Server) evIsiSil(w http.ResponseWriter, r *http.Request) {
	if id, ok := numara(w, r); ok {
		cevapla(w, nil, s.svc.DeleteChore(r.Context(), id))
	}
}

// ---- Yemek menüsü ----

func (s *Server) yemekler(w http.ResponseWriter, r *http.Request) {
	m, err := s.svc.MealWeek(r.Context(), userFrom(r), r.URL.Query().Get("gun"))
	cevapla(w, m, err)
}

func (s *Server) yemekYaz(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Day         string   `json:"gun"`
		Name        string   `json:"ad"` // boş: o günün yemeği silinir
		Ingredients []string `json:"malzemeler"`
	}
	if oku(w, r, &in) {
		cevapla(w, nil, s.svc.SetMeal(r.Context(), userFrom(r), in.Day, in.Name, in.Ingredients))
	}
}

func (s *Server) eksikMalzeme(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"ad"`
	}
	if oku(w, r, &in) {
		cevapla(w, nil, s.svc.BuyMissing(r.Context(), userFrom(r), in.Name))
	}
}
