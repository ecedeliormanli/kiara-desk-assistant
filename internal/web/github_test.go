package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/github"
	"github.com/ecedeliormanli/kiara-desk-assistant/internal/store"
)

// GitHub sayfası sadece Efe'ye açılır; kırık olan en üsttedir.
func TestGithubSayfasi(t *testing.T) {
	s, efe, cem := ekranSunucusu(t)
	al := func(u store.User) string {
		t.Helper()
		if err := s.st.AddSession(t.Context(), "t"+u.Name, u.ID); err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest("GET", "/api/github", nil)
		r.AddCookie(&http.Cookie{Name: cookieName, Value: "t" + u.Name})
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		s.st.DeleteSession(t.Context(), "t"+u.Name)
		if w.Code != 200 {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
		return w.Body.String()
	}
	if b := al(efe); !strings.Contains(b, `"var":false`) {
		t.Fatalf("takip kapalıyken sayfa yok: %s", b)
	}
	var snap *github.Snapshot
	s.lg.ayar.GitHub = func() *github.Snapshot { return snap }
	if b := al(efe); !strings.Contains(b, `"var":true`) || strings.Contains(b, "bakis") {
		t.Fatalf("daha bakılmadı: %s", b)
	}
	now := time.Now()
	snap = &github.Snapshot{At: now.Add(-time.Hour),
		Open: []github.PR{
			{Repo: "efe/kiara", Number: 1, Title: "bekleyen", Checks: github.ChecksPassed},
			{Repo: "efe/gizli", Number: 2, Title: "bozuk", Checks: github.ChecksFailed},
		},
		Recent: []github.PR{{Repo: "efe/kiara", Number: 3, Title: "eskisi", MergedAt: now.Add(-3 * 24 * time.Hour)}},
	}
	b := al(efe)
	if strings.Index(b, "bozuk") > strings.Index(b, "bekleyen") || !strings.Contains(b, `"eski":true`) ||
		!strings.Contains(b, `"vakit":"`+now.Add(-3*24*time.Hour).Format("02.01")+`"`) {
		t.Fatal(b)
	}
	if b := al(cem); !strings.Contains(b, `"var":false`) || strings.Contains(b, "efe/") {
		t.Fatalf("Cem görmemeli: %s", b)
	}
}

// Boş -github-kisi "herkes" demek değildir: takip açık kalsa bile kimse görmez.
func TestGithubSahibiYok(t *testing.T) {
	s, efe, cem := ekranSunucusu(t)
	s.lg.ayar.Kisi = ""
	s.lg.ayar.GitHub = func() *github.Snapshot {
		return &github.Snapshot{At: time.Now(), Open: []github.PR{{Repo: "efe/gizli", Number: 1, Title: "gizli iş"}}}
	}
	for _, u := range []store.User{efe, cem, {ID: efe.ID}} {
		if s.lg.ayar.sahibi(u) {
			t.Fatalf("%q sahip sayıldı", u.Name)
		}
		s.st.AddSession(t.Context(), "t", u.ID)
		for _, yol := range []string{"/api/github", "/api/gosterge"} {
			r := httptest.NewRequest("GET", yol, nil)
			r.AddCookie(&http.Cookie{Name: cookieName, Value: "t"})
			w := httptest.NewRecorder()
			s.Handler().ServeHTTP(w, r)
			if b := w.Body.String(); w.Code != 200 || strings.Contains(b, "gizli") || strings.Contains(b, `"sahibi":true`) {
				t.Fatalf("%s: %d %s", yol, w.Code, b)
			}
		}
		s.st.DeleteSession(t.Context(), "t")
	}
	d, err := s.ekranDurumu(t.Context())
	if err != nil || d.GitHub || len(d.Isler) != 0 || len(d.Gorevler) != 0 {
		t.Fatalf("LG ekranı: %+v %v", d, err)
	}
}

// GitHub kartının düğmesi sayfayı açar; LG ekranı kartı eskisi gibi tanır.
func TestGithubKarti(t *testing.T) {
	s, efe, _ := ekranSunucusu(t)
	e, lg := s.hub.subscribe(efe.ID), s.hub.subscribe(0)
	s.GitHubKarti(efe, github.Change{Title: github.TitleMerged, Lines: []string{"kiara", "#9 Ses"}})
	if b := string(<-e); !strings.Contains(b, `"panel":"github"`) {
		t.Fatal(b)
	}
	if m, ok := s.ekranMesaji(t.Context(), <-lg); !ok || m.Tur != "birlesti" {
		t.Fatalf("%+v", m)
	}
}
