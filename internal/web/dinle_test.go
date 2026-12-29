package web

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/kulak"
)

func TestDinle(t *testing.T) {
	s, efe, _ := ekranSunucusu(t)
	s.st.AddSession(t.Context(), "efe", efe.ID)
	h := s.Handler()
	yolla := func(kim string, b []byte) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/api/dinle", bytes.NewReader(b))
		r.AddCookie(&http.Cookie{Name: cookieName, Value: kim})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	wav, err := os.ReadFile("../ses/deneme.wav")
	if err != nil {
		t.Fatal(err)
	}
	if w := yolla("yabancı", wav); w.Code != 401 {
		t.Fatalf("girişsiz: %d", w.Code)
	}
	if w := yolla("efe", wav); w.Code != 503 {
		t.Fatalf("anahtarsız: %d", w.Code)
	}
	istek := 0
	groq := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		istek++
		fmt.Fprint(w, `{"text":"saat kaç","language":"turkish"}`)
	}))
	defer groq.Close()
	ear, err := kulak.New(s.st, kulak.NewGroq("x", groq.URL, kulak.GroqModel), 1)
	if err != nil {
		t.Fatal(err)
	}
	s.SetEar(ear)
	if w := yolla("efe", []byte("bozuk")); w.Code != 400 {
		t.Fatalf("bozuk: %d", w.Code)
	}
	if w := yolla("efe", make([]byte, kulak.MaxBytes+1)); w.Code != 400 {
		t.Fatalf("çok büyük: %d", w.Code)
	}
	if w := yolla("efe", wav); w.Code != 200 || !strings.Contains(w.Body.String(), `"duydum":"saat kaç"`) {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if w := yolla("efe", wav); w.Code != 429 || istek != 1 {
		t.Fatalf("fren: %d, %d istek", w.Code, istek)
	}
}
