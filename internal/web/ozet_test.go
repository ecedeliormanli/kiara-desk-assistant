package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/araclar"
)

func TestSabahOzetiVePomodoro(t *testing.T) {
	s, efe, cem := ekranSunucusu(t)
	tools := araclar.New(s.st, s)
	sabah := time.Date(2026, 12, 28, 8, 0, 0, 0, time.Local)
	tools.SetClock(func() time.Time { return sabah })
	s.SetTools(tools)
	for tok, u := range map[string]int64{"efe": efe.ID, "cem": cem.ID} {
		if err := s.st.AddSession(t.Context(), tok, u); err != nil {
			t.Fatal(err)
		}
	}
	iste := func(kim, yontem, yol string) string {
		t.Helper()
		r := httptest.NewRequest(yontem, yol, nil)
		r.AddCookie(&http.Cookie{Name: cookieName, Value: kim})
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatalf("%s: %d %s", yol, w.Code, w.Body)
		}
		return strings.TrimSpace(w.Body.String())
	}
	if a := iste("cem", "POST", "/api/ozet/sabah"); !strings.Contains(a, cem.Name) {
		t.Fatalf("sabah özeti: %s", a)
	}
	if a := iste("cem", "POST", "/api/ozet/sabah"); a != "null" {
		t.Fatalf("ikinci kez çıktı: %s", a)
	}

	ch := s.hub.subscribe(cem.ID)
	if _, _, err := tools.Handle(t.Context(), cem, "pomodoro"); err != nil {
		t.Fatal(err)
	}
	if m := string(<-ch); !strings.Contains(m, `"kind":"pomodoro"`) || !strings.Contains(m, `"kalan":1500`) {
		t.Fatalf("yüze giden: %s", m)
	}
	<-ch // cevap kartı
	if a := iste("cem", "GET", "/api/pomodoro"); !strings.Contains(a, `"asama":"calis"`) {
		t.Fatalf("cem: %s", a)
	}
	if a := iste("efe", "GET", "/api/pomodoro"); a != "null" {
		t.Fatalf("Cem'in pomodorosu Efe'de görünmemeli: %s", a)
	}

	// süre dolunca: mola sayacı, kart, zil
	sabah = sabah.Add(25 * time.Minute)
	tools.Tick(t.Context(), t.Logf)
	for _, bekle := range []string{`"asama":"mola"`, `"alarm":true`, `"kac":3`} {
		if m := string(<-ch); !strings.Contains(m, bekle) {
			t.Fatalf("%s bekleniyordu: %s", bekle, m)
		}
	}
}
