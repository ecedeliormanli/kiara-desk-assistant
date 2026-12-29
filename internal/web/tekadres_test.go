package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

// Tek adres: "/" ile eski "/yuz.html" aynı sayfayı verir.
func TestTekSayfa(t *testing.T) {
	s, _, _ := ekranSunucusu(t)
	al := func(yol string) string {
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, httptest.NewRequest("GET", yol, nil))
		if w.Code != 200 || w.Header().Get("Cache-Control") != "no-cache" {
			t.Fatalf("%s: %d %v", yol, w.Code, w.Header())
		}
		return w.Body.String()
	}
	if a := al("/"); a != al("/yuz.html") || !strings.Contains(a, `id="yuz"`) || !strings.Contains(a, `id="pano"`) {
		t.Fatal("iki adres aynı sayfayı vermeli, içinde hem yüz hem liste olmalı")
	}
}

// Kişi değişince önceki kişinin oturumu kapanır.
func TestKisiDegisince(t *testing.T) {
	s, efe, cem := ekranSunucusu(t)
	h, _ := bcrypt.GenerateFromPassword([]byte("1234"), bcrypt.MinCost)
	giris := func(id string, eski *http.Cookie) *http.Cookie {
		r := httptest.NewRequest("POST", "/api/login", strings.NewReader(`{"user_id":`+id+`,"pin":"1234"}`))
		if eski != nil {
			r.AddCookie(eski)
		}
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatalf("giriş: %d %s", w.Code, w.Body)
		}
		return w.Result().Cookies()[0]
	}
	for _, u := range []int64{efe.ID, cem.ID} {
		if err := s.st.SetPin(t.Context(), u, string(h)); err != nil {
			t.Fatal(err)
		}
	}
	c1 := giris("1", nil)
	c2 := giris("2", c1)
	if _, err := s.st.SessionUser(t.Context(), c1.Value); err == nil {
		t.Fatal("Efe'nin eski oturumu kapanmalıydı")
	}
	if u, err := s.st.SessionUser(t.Context(), c2.Value); err != nil || u.ID != cem.ID {
		t.Fatalf("Cem girmiş olmalı: %+v %v", u, err)
	}
}

func TestTabletSayaci(t *testing.T) {
	l := &lgEkran{}
	bagla := func(ua, yol string) func() {
		r := httptest.NewRequest("GET", yol, nil)
		r.Header.Set("User-Agent", ua)
		return l.baglandi(r)
	}
	bagla("Mozilla/5.0 (Linux; Android 14; Pixel) Mobile", "/api/events") // telefon sayılmaz
	kopar := bagla("Mozilla/5.0 (Linux; Android 4.2.2; e-tab 4) Chrome/42", "/api/events?tablet=1")
	bagla("Mozilla/5.0 (iPad; CPU OS 5_1_1)", "/api/events?tablet=1")
	if l.etab != 1 || l.ipad != 1 {
		t.Fatalf("etab %d ipad %d", l.etab, l.ipad)
	}
	if kopar(); l.etab != 0 {
		t.Fatal("kopunca düşmeli")
	}
}

// "İsim, renk ve süs" paneli: ekran ve göz rengi tek istekte kaydedilir, LG ekranı da ona uyar.
func TestRenkler(t *testing.T) {
	s, efe, _ := ekranSunucusu(t)
	if err := s.st.AddSession(t.Context(), "tok", efe.ID); err != nil {
		t.Fatal(err)
	}
	kaydet := func(govde, bekle string, kod int) {
		t.Helper()
		r := httptest.NewRequest("POST", "/api/me/gorunum", strings.NewReader(govde))
		r.AddCookie(&http.Cookie{Name: cookieName, Value: "tok"})
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		if w.Code != kod || !strings.Contains(w.Body.String(), bekle) {
			t.Fatalf("%s: %d %s", govde, w.Code, w.Body)
		}
	}
	kaydet(`{"ekran_rengi":"#b388ff","goz_rengi":"#ff2d78","kirpik":true}`, `{"goz_rengi":"#ff2d78","kirpik":true,"ekran_rengi":"#b388ff"}`, 200)
	kaydet(`{"goz_sekli":"kare"}`, `{"goz_sekli":"kare","ekran_rengi":"#b388ff"}`, 200) // ekran rengi korunur
	kaydet(`{"ekran_rengi":"mor"}`, "ekran rengi", 400)
	if d, err := s.ekranDurumu(t.Context()); err != nil || d.Renk != "#b388ff" {
		t.Fatalf("LG ekranının rengi: %+v %v", d, err)
	}
}
