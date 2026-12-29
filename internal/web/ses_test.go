package web

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/core"
	"github.com/ecedeliormanli/kiara-desk-assistant/internal/ses"
	"github.com/ecedeliormanli/kiara-desk-assistant/internal/store"
)

// Cevabın sesini sadece sahibi duyar; kimse istemezse Google'a hiç gidilmez;
// aynı cevap iki kez istenirse bir kez ödenir; başarısız istek tekrarlanmaz.
func TestVoiceEndpoint(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(filepath.Join(t.TempDir(), "k.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	efe, _ := st.AddUser(ctx, "Efe", "#e91e63", "x")
	cem, _ := st.AddUser(ctx, "Cem", "#388bfd", "x")
	st.AddSession(ctx, "efe", efe.ID)
	st.AddSession(ctx, "cem", cem.ID)

	wav, err := os.ReadFile("../ses/deneme.wav")
	if err != nil {
		t.Fatal(err)
	}
	requests, status := 0, 200
	google := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.WriteHeader(status)
		fmt.Fprintf(w, `{"audioContent":%q}`, base64.StdEncoding.EncodeToString(wav))
	}))
	defer google.Close()

	hub := NewHub()
	s := New(core.New(st, hub), hub)
	h := s.Handler()
	get := func(url, who string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", url, nil)
		r.AddCookie(&http.Cookie{Name: cookieName, Value: who})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}

	if s.Say(efe, "hello") != "" {
		t.Fatal("anahtar yokken ses kapalı olmalı")
	}
	if w := get("/api/ses/deneme", "efe"); w.Code != 200 || w.Header().Get("Content-Type") != "audio/wav" {
		t.Fatalf("deneme sesi: %d", w.Code)
	} else if b := w.Body.Bytes(); b[20] != 1 || b[34] != 16 { // e-tab sadece düz PCM'i doğru hızda çalar
		t.Fatalf("ses PCM olmalı: biçim %d, %d bit", b[20], b[34])
	}

	vs, _ := ses.ParseVoices("Efe=Leda:en:jarvis")
	sp, err := ses.New(st, ses.NewGoogle("k", google.URL), vs, ses.Limits{Month: 20, Day: 20}, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s.SetSpeaker(sp)
	ch := hub.subscribe(0)
	if s.Say(cem, "merhaba") != "" {
		t.Fatal("sesi seçilmemiş kişi")
	}
	url := s.Say(efe, "hello you")
	if m := string(<-ch); !strings.Contains(m, url) || !strings.Contains(m, `"kind":"ses"`) {
		t.Fatal(m)
	}
	if requests != 0 {
		t.Fatal("kimse dinlemeden istek gitti")
	}
	if w := get(url, "cem"); w.Code != 404 {
		t.Fatalf("başkasının sesi: %d", w.Code)
	}
	for i := 0; i < 2; i++ {
		if w := get(url, "efe"); w.Code != 200 || !strings.HasPrefix(w.Body.String(), "RIFF") {
			t.Fatalf("ses: %d", w.Code)
		}
	}
	status = 500
	url = s.Say(efe, "oh no")
	for i := 0; i < 3; i++ {
		if w := get(url, "efe"); w.Code != 503 {
			t.Fatalf("hata: %d", w.Code)
		}
	}
	if requests != 2 {
		t.Fatalf("%d istek", requests)
	}
	if w := get(s.Say(efe, "this one is over the limit"), "efe"); w.Code != 429 || requests != 2 {
		t.Fatalf("fren: %d, %d istek", w.Code, requests)
	}
}
