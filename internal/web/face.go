package web

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/core"
)

// Yüz modları (tabletlerdeki yüz, static/yuz.js).
const (
	FaceIdle      = "bos"        // gözler kırpar, etrafa bakar
	FaceListening = "dinliyor"   // seni duyuyor
	FaceThinking  = "dusunuyor"  // nöron animasyonu
	FaceShowing   = "gosteriyor" // gözler yukarı, altta kart
	FaceSleeping  = "uyuyor"
	FaceHappy     = "mutlu"
)

var faceModes = map[string]bool{
	FaceIdle: true, FaceListening: true, FaceThinking: true,
	FaceShowing: true, FaceSleeping: true, FaceHappy: true,
}

// FaceCommand, yüze giden komuttur. Kind her zaman "yuz": ana ekran bu
// mesajları görev olayı sanmasın diye.
type FaceCommand struct {
	Kind   string   `json:"kind"`
	Mode   string   `json:"mod"`
	Title  string   `json:"baslik,omitempty"`
	Lines  []string `json:"satirlar,omitempty"`
	Secs   int      `json:"sure,omitempty"` // 0 = kendiliğinden kapanmaz
	Sender string   `json:"kim,omitempty"`
	For    int64    `json:"kime,omitempty"`  // 0 = herkesin yüzü, yoksa sadece bu kişinin yüzü
	Alarm  bool     `json:"alarm,omitempty"` // hatırlatma/zamanlayıcı çaldı: panelde de görünür

	Photo string `json:"foto,omitempty"`    // kartta gösterilecek fotoğrafın adresi
	Party bool   `json:"kutlama,omitempty"` // doğum günü: dokunulana kadar durur, başka kart üstüne çıkmaz

	Panel string `json:"panel,omitempty"` // kartın altındaki "Hepsini gör" bu paneli açar

	Private bool `json:"ozel,omitempty"` // LG ekranında gösterilmez (mail)
}

const alarmZili = 3 // zil kaç kez çalsın

// Alarm, araclar.Face'i karşılar: çalan hatırlatma o kişinin yüzünde ve
// listesinde secs saniye durur (dokununca kapanır).
// Önce zil çalar, sonra ne olduğu söylenir.
func (s *Server) Alarm(userID int64, title string, lines []string, secs int) {
	s.SetFace(FaceCommand{Mode: FaceShowing, Title: title, Lines: lines, Secs: secs, For: userID, Alarm: true})
	m := map[string]any{"kind": "zil", "kime": userID, "kac": alarmZili}
	if u, err := s.st.User(context.Background(), userID); err == nil {
		title = strings.Trim(title, "⏰⏲ ")
		if !strings.HasSuffix(title, "!") {
			title += "."
		}
		m["ses"] = s.utter(u, title+" "+strings.Join(lines, " "))
	}
	if b, err := json.Marshal(m); err == nil {
		s.hub.sendTo(userID, b)
	}
}

// Show, akil.Face'i karşılar: komut sadece o kişinin yüz ekranlarında görünür.
func (s *Server) Show(userID int64, mode, title string, lines []string, secs int) {
	s.SetFace(FaceCommand{Mode: mode, Title: title, Lines: lines, Secs: secs, For: userID})
}

func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) > n {
		s = string([]rune(s)[:n])
	}
	return s
}

// SetFace, yüzün modunu değiştirir ve isterse kart gösterir. Bütün kartlar
// (cevaplar, alarmlar, mail, GitHub, POST /api/yuz) buradan geçer.
func (s *Server) SetFace(c FaceCommand) bool {
	if !faceModes[c.Mode] {
		return false
	}
	c.Kind = "yuz"
	c.Title = clip(c.Title, 60)
	// Uzun kart ekranda küçülür ve kayar; bu sınırlar sadece aşırısı içindir.
	if len(c.Lines) > 50 {
		c.Lines = c.Lines[:50]
	}
	for i := range c.Lines {
		c.Lines[i] = clip(c.Lines[i], 600) // en uzun not 500 harf
	}
	if c.Secs < 0 || c.Secs > 600 {
		c.Secs = 0
	}
	b, err := json.Marshal(c)
	if err != nil {
		return false
	}
	s.hub.sendTo(c.For, b)
	return true
}

func (s *Server) face(w http.ResponseWriter, r *http.Request) {
	var c FaceCommand
	if err := readJSON(r, &c); err != nil {
		fail(w, 400, "geçersiz istek")
		return
	}
	c.Sender = userFrom(r).Name
	if !s.SetFace(c) {
		fail(w, 400, "bilinmeyen mod")
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// lookIn, "İsim, renk ve süs" panelinin gönderdiği ve geri aldığı ayardır.
type lookIn struct {
	core.Look
	Screen string `json:"ekran_rengi"` // menü, kartlar, liste, LG ekranı; boşsa değişmez
}

// setLook, giriş yapan kişinin renklerini ve Kiara'sının yüzünü kaydeder.
func (s *Server) setLook(w http.ResponseWriter, r *http.Request) {
	var in lookIn
	if err := readJSON(r, &in); err != nil {
		fail(w, 400, "geçersiz istek")
		return
	}
	u := userFrom(r)
	l, err := s.svc.SetLook(r.Context(), u, in.Look, in.Screen)
	if err != nil {
		failErr(w, err)
		return
	}
	if in.Screen == "" {
		in.Screen = u.Color
	}
	writeJSON(w, 200, lookIn{l, in.Screen})
}

// setLang, giriş yapan kişinin dilini değiştirir (Türkçe / English).
func (s *Server) setLang(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Lang string `json:"dil"`
	}
	if err := readJSON(r, &in); err != nil {
		fail(w, 400, "geçersiz istek")
		return
	}
	lang, err := s.svc.SetLang(r.Context(), userFrom(r), in.Lang)
	if err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]string{"dil": lang})
}
