package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Mesaj sadece alıcıya gider: LG ekranında içi görünmez, başkası göremez.
func TestAileMesajiUclari(t *testing.T) {
	s, efe, cem := ekranSunucusu(t)
	s.st.AddSession(t.Context(), "efe", efe.ID)
	s.st.AddSession(t.Context(), "cem", cem.ID)
	iste := func(kim, yontem, yol, govde string) string {
		t.Helper()
		r := httptest.NewRequest(yontem, yol, strings.NewReader(govde))
		r.AddCookie(&http.Cookie{Name: cookieName, Value: kim})
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatalf("%s %s: %d %s", yontem, yol, w.Code, w.Body)
		}
		return w.Body.String()
	}
	lg := s.hub.subscribe(0)
	if c := iste("efe", "POST", "/api/kiara", `{"mesaj":"Cem'e gizli sürpriz var de"}`); !strings.Contains(c, "Mesajını yolladım (Cem)") {
		t.Fatal(c)
	}
	durtu := false
	for len(lg) > 0 {
		b := string(<-lg)
		durtu = durtu || strings.Contains(b, `"kind":"aile_mesaji"`)
		if m, ok := s.ekranMesaji(t.Context(), []byte(b)); ok && strings.Contains(m.Metin+strings.Join(m.Satirlar, " "), "gizli") {
			t.Fatalf("mesaj LG ekranına sızdı: %s", b)
		}
	}
	if !durtu {
		t.Fatal("alıcının ekranı dürtülmedi")
	}
	if c := iste("efe", "GET", "/api/ev/mesaj/yeni", ""); strings.TrimSpace(c) != "[]" {
		t.Fatalf("yollayana geri gelmemeli: %s", c)
	}
	if c := iste("cem", "GET", "/api/ev/mesaj/yeni", ""); !strings.Contains(c, "gizli sürpriz var") {
		t.Fatal(c)
	}
	iste("cem", "POST", "/api/ev/mesaj/1/goruldu", "")
	if c := iste("efe", "GET", "/api/ev/mesaj", ""); !strings.Contains(c, `"goruldu":true`) {
		t.Fatal(c)
	}
}
