package web

import (
	"bytes"
	"encoding/json"
	"image"
	"image/jpeg"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/core"
	"github.com/ecedeliormanli/kiara-desk-assistant/internal/store"
)

func jpg(t *testing.T, g, y int) string {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, image.NewGray(image.Rect(0, 0, g, y)), nil); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func TestFoto(t *testing.T) {
	s, efe, cem := ekranSunucusu(t)
	dir := t.TempDir()
	if err := s.SetFoto(dir); err != nil {
		t.Fatal(err)
	}
	s.st.AddSession(t.Context(), "efe", efe.ID)
	s.st.AddSession(t.Context(), "cem", cem.ID)
	h := s.Handler()
	iste := func(kim, yontem, yol, govde string, kod int) string {
		t.Helper()
		r := httptest.NewRequest(yontem, yol, strings.NewReader(govde))
		if kim != "" {
			r.Header.Set("Cookie", cookieName+"="+kim)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != kod {
			t.Fatalf("%s %s %s: %d bekleniyordu, %d %s", kim, yontem, yol, kod, w.Code, w.Body)
		}
		return w.Body.String()
	}
	iste("", "POST", "/api/foto", jpg(t, 10, 10), 401)
	iste("efe", "POST", "/api/foto", "<script>", 400)
	iste("efe", "POST", "/api/foto", jpg(t, fotoEnUzun+1, 10), 400)
	iste("efe", "POST", "/api/foto", strings.Repeat("x", fotoEnBuyuk+1), 413)
	var f fotoOut
	json.Unmarshal([]byte(iste("efe", "POST", "/api/foto", jpg(t, 1280, 720), 200)), &f)
	if f.Aile || !f.Benim {
		t.Fatalf("söylenmedikçe kişisel olmalı: %+v", f)
	}
	iste("efe", "GET", f.Adres, "", 200)
	if c, err := jpeg.DecodeConfig(strings.NewReader(iste("efe", "GET", f.Kucuk, "", 200))); err != nil || c.Width != kucukKenar || c.Height != kucukKenar {
		t.Fatalf("%+v %v", c, err)
	}
	iste("", "GET", f.Adres, "", 401)
	iste("cem", "GET", f.Adres, "", 404)
	iste("cem", "GET", f.Kucuk, "", 404)
	iste("efe", "GET", "/api/foto/..%2Fk.db", "", 404)
	iste("efe", "GET", "/api/foto/01.jpg", "", 404)
	if l := iste("cem", "GET", "/api/foto", "", 200); strings.TrimSpace(l) != "[]" {
		t.Fatal(l)
	}
	iste("cem", "POST", "/api/foto/1/aile", `{"aile":true}`, 404)
	iste("efe", "POST", "/api/foto/1/aile", `{"aile":true}`, 200)
	iste("cem", "GET", f.Adres, "", 200)
	iste("cem", "POST", "/api/foto/1/sil", "", 404)
	iste("efe", "POST", "/api/foto/1/sil", "", 200)
	if es, _ := os.ReadDir(dir); len(es) != 0 {
		t.Fatalf("klasör boş olmalı: %v", es)
	}
	// Silinen numara yenisine verilmez.
	json.Unmarshal([]byte(iste("efe", "POST", "/api/foto?aile=1", jpg(t, 40, 90), 200)), &f)
	if f.ID != 2 || !f.Aile {
		t.Fatalf("%+v", f)
	}
}

// Doğum günü kartı sadece açık ekranlara, bir kez gider.
func TestKutlama(t *testing.T) {
	s, efe, cem := ekranSunucusu(t)
	p, _ := s.st.AddPhoto(t.Context(), store.Photo{OwnerID: efe.ID, Shared: true})
	err := s.svc.AddToCalendar(t.Context(), efe, core.CalAdd{Kind: core.CalBirthday, Day: time.Now().Format("2006-01-02"), Text: "Cem", PhotoID: p.ID})
	if err != nil {
		t.Fatal(err)
	}
	ch := s.hub.subscribe(cem.ID)
	s.kutla(t.Context(), t.Logf)
	s.kutla(t.Context(), t.Logf)
	var c FaceCommand
	json.Unmarshal(<-ch, &c)
	if !c.Party || c.Photo != "/api/foto/1.jpg" || c.For != cem.ID || !strings.Contains(c.Title, "İyi ki doğdun Cem") || len(ch) != 0 {
		t.Fatalf("%+v, bekleyen %d", c, len(ch))
	}
	ch = s.hub.subscribe(efe.ID) // Efe'nin ekranı sonradan açıldı
	s.kutla(t.Context(), t.Logf)
	if len(ch) != 1 {
		t.Fatal("Efe'ye de gelmeli")
	}
}
