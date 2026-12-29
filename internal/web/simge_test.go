package web

import (
	"image/png"
	"net/http/httptest"
	"strings"
	"testing"
)

// Ana ekran simgesi ve adı, giriş istemeden, kişinin kendi robotuna göre gelir.
func TestSimge(t *testing.T) {
	s, _, cem := ekranSunucusu(t)
	if err := s.st.SetAssistant(t.Context(), cem.ID, "Robin"); err != nil {
		t.Fatal(err)
	}
	al := func(yol string, kod int) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, httptest.NewRequest("GET", yol, nil))
		if w.Code != kod {
			t.Fatalf("%s: %d %s", yol, w.Code, w.Body)
		}
		return w
	}
	if m := al("/manifest.json?k=2", 200).Body.String(); !strings.Contains(m, `"short_name":"Robin"`) || !strings.Contains(m, "/simge.png?k=2") {
		t.Fatal(m)
	}
	im, err := png.Decode(al("/simge.png?k=2&b=192", 200).Body)
	if err != nil || im.Bounds().Dx() != 192 {
		t.Fatal(err)
	}
	if r, g, b, _ := im.At(72, 60).RGBA(); r>>8 != 0 || g>>8 != 0xc2 || b>>8 != 0x34 {
		t.Fatalf("göz Cem'in renginde olmalı: %x %x %x", r>>8, g>>8, b>>8)
	}
	al("/simge.png?k=99&b=192", 404)
	al("/simge.png?k=2&b=9000", 400)
	if h := simgeBilgisi(cem).Harf; h != "K" {
		t.Fatal("ad verilmediyse Kiara:", h)
	}
	for ad, harf := range map[string]string{"ışık": "I", "irem": "İ", "şirin": "Ş", "🤖": "🤖"} {
		cem.Assistant = ad
		if b := simgeBilgisi(cem); b.Harf != harf || harfVar([]rune(harf)[0]) == (ad == "🤖") || b.ciz(180) == nil {
			t.Fatalf("%s: %q", ad, b.Harf)
		}
	}
}
