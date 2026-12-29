package web

import (
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMuzik(t *testing.T) {
	s, efe, _ := ekranSunucusu(t)
	kok := t.TempDir()
	os.WriteFile(filepath.Join(kok, "gizli.txt"), []byte("sır"), 0o600)
	dir := filepath.Join(kok, "muzik")
	if err := s.SetMuzik(dir); err != nil {
		t.Fatal(err)
	}
	if err := s.st.AddSession(t.Context(), "x", efe.ID); err != nil {
		t.Fatal(err)
	}
	h := s.Handler()
	iste := func(yontem, yol, govde string, giris bool, bas ...string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(yontem, yol, strings.NewReader(govde))
		if giris {
			r.Header.Set("Cookie", cookieName+"=x")
		}
		if len(bas) == 2 {
			r.Header.Set(bas[0], bas[1])
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	bekle := func(ne string, w *httptest.ResponseRecorder, kod int) {
		t.Helper()
		if w.Code != kod {
			t.Fatalf("%s: %d bekleniyordu, %d %s", ne, kod, w.Code, w.Body)
		}
	}
	ad := url.QueryEscape("Barış Manço - Gülpembe #1.mp3")
	bekle("girişsiz yükleme", iste("POST", "/api/muzik?ad="+ad, "0123456789", false), 401)
	bekle("yükleme", iste("POST", "/api/muzik?ad="+ad, "0123456789", true), 200)
	bekle("aynı ad", iste("POST", "/api/muzik?ad="+ad, "x", true), 409)
	bekle("boş", iste("POST", "/api/muzik?ad=bos.mp3", "", true), 400)
	for _, kotu := range []string{"../gizli.mp3", "a/b.mp3", ".gizli.mp3", "sayfa.html", "", "x\n.mp3"} {
		bekle(kotu, iste("POST", "/api/muzik?ad="+url.QueryEscape(kotu), "x", true), 400)
	}
	var l []sarki
	json.Unmarshal(iste("GET", "/api/muzik", "", true).Body.Bytes(), &l)
	if len(l) != 1 || l[0].Ad != "Barış Manço - Gülpembe #1" {
		t.Fatalf("%+v", l)
	}
	w := iste("GET", l[0].Adres, "", false, "Range", "bytes=2-4") // çerezsiz, ileri sarma
	bekle("çalma", w, 206)
	if w.Body.String() != "234" || w.Header().Get("Content-Type") != "audio/mpeg" {
		t.Fatalf("%q %v", w.Body, w.Header())
	}
	yol, _, _ := strings.Cut(l[0].Adres, "?")
	bekle("anahtarsız", iste("GET", yol, "", false), 401)
	bekle("dışarı", iste("GET", "/api/muzik/..%2Fgizli.txt?k="+s.muzik.anahtar, "", true), 400)
	bekle("girişsiz silme", iste("POST", yol+"/sil", "", false), 401)
	bekle("silme", iste("POST", yol+"/sil", "", true), 200)
	if es, _ := os.ReadDir(dir); len(es) != 0 {
		t.Fatalf("klasör boş olmalı: %v", es)
	}
}
