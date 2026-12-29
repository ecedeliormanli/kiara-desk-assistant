package web

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/araclar"
	"github.com/ecedeliormanli/kiara-desk-assistant/internal/core"
	"github.com/ecedeliormanli/kiara-desk-assistant/internal/ekran"
	"github.com/ecedeliormanli/kiara-desk-assistant/internal/ekran/veri"
	"github.com/ecedeliormanli/kiara-desk-assistant/internal/github"
	"github.com/ecedeliormanli/kiara-desk-assistant/internal/store"
)

func ekranSunucusu(t *testing.T) (*Server, store.User, store.User) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "k.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	ctx := context.Background()
	efe, err := st.AddUser(ctx, "Efe", "#ff70b5", "x")
	if err != nil {
		t.Fatal(err)
	}
	cem, err := st.AddUser(ctx, "Cem", "#00c234", "x")
	if err != nil {
		t.Fatal(err)
	}
	h := NewHub()
	s := New(core.New(st, h), h)
	s.SetEkran(EkranAyar{Kisi: "Efe", Butce: 3})
	return s, efe, cem
}

func TestEkranSadeceBuMakineden(t *testing.T) {
	s, _, _ := ekranSunucusu(t)
	for _, c := range []struct{ addr, fwd string }{
		{"10.0.0.35:5000", ""}, {"100.64.0.2:5000", ""}, {"127.0.0.1:5000", "8.8.8.8"},
	} {
		r := httptest.NewRequest("GET", "/api/ekran", nil)
		r.RemoteAddr = c.addr
		if c.fwd != "" {
			r.Header.Set("X-Forwarded-For", c.fwd)
		}
		for _, yol := range []string{"GET /api/ekran", "POST /api/ekran/yaz", "POST /api/ekran/onay"} {
			r.Method, r.URL.Path, _ = strings.Cut(yol, " ")
			w := httptest.NewRecorder()
			s.Handler().ServeHTTP(w, r)
			if w.Code != 403 {
				t.Fatalf("%v %s için 403 bekleniyordu: %d", c, yol, w.Code)
			}
		}
	}
}

// Akış açılınca kutular gelir; Cem'in kişisel görevinin başlığı LG'ye hiç gitmez.
func TestEkranAkisi(t *testing.T) {
	s, efe, cem := ekranSunucusu(t)
	srv := httptest.NewServer(s.Handler())
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	resp, err := srv.Client().Get(srv.URL + "/api/ekran")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	context.AfterFunc(ctx, func() { resp.Body.Close() })
	sc := bufio.NewScanner(resp.Body)
	oku := func(tur string) veri.Mesaj {
		for sc.Scan() {
			if strings.Contains(sc.Text(), "gizli hediye") {
				t.Fatalf("Cem'in kişisel görevi sızdı: %s", sc.Text())
			}
			var m veri.Mesaj
			if b, ok := strings.CutPrefix(sc.Text(), "data: "); ok && json.Unmarshal([]byte(b), &m) == nil && m.Tur == tur {
				return m
			}
		}
		t.Fatalf("%q mesajı gelmedi", tur)
		return veri.Mesaj{}
	}
	if d := oku(veri.TurDurum).Durum; d == nil || d.Butce != 3 || len(d.Gorevler) != 0 {
		t.Fatalf("ilk durum yanlış: %+v", d)
	}
	add := func(u store.User, list, title string) {
		if _, err := s.svc.AddTask(ctx, u, list, title, core.SourceScreen); err != nil {
			t.Fatal(err)
		}
	}
	add(cem, store.ListPersonal, "gizli hediye")
	if m := oku(veri.TurOlay); m.Metin != "Cem listesini güncelledi" {
		t.Fatalf("beklenmeyen: %q", m.Metin)
	}
	add(cem, store.ListFamily, "ekmek")
	if m := oku(veri.TurOlay); !strings.Contains(m.Metin, "ekmek") {
		t.Fatalf("aile görevi görünmeli: %q", m.Metin)
	}
	add(efe, store.ListPersonal, "süt")
	oku(veri.TurOlay)
	if d := oku(veri.TurDurum).Durum; len(d.Gorevler) != 2 {
		t.Fatalf("Efe'nin 2 görevi olmalı: %+v", d.Gorevler)
	}
	s.Show(cem.ID, FaceShowing, "Robin", []string{"gizli hediye cevabı"}, 5)
	s.Show(efe.ID, FaceThinking, "", nil, 0)
	if m := oku(veri.TurYuz); m.Mod != FaceThinking {
		t.Fatalf("Efe'nin yüzü gelmeli: %+v", m)
	}
	s.Show(efe.ID, FaceShowing, github.TitleMerged, []string{"kiara", "#9 Ses"}, 30)
	if m := oku(veri.TurBirlesti); m.Metin != "kiara #9 Ses" {
		t.Fatalf("kutlama yanlış: %+v", m)
	}
	// Dil değişince ekran hemen İngilizceye döner; olaylar ve kutlama da.
	if _, err := s.svc.SetLang(ctx, efe, store.LangEN); err != nil {
		t.Fatal(err)
	}
	oku(veri.TurOlay)
	if d := oku(veri.TurDurum).Durum; d.Dil != veri.EN {
		t.Fatalf("dil İngilizce olmalı: %+v", d)
	}
	add(efe, store.ListFamily, "çay")
	if m := oku(veri.TurOlay); m.Metin != `Efe added "çay" to the family list` {
		t.Fatalf("İngilizce olay yanlış: %q", m.Metin)
	}
	add(cem, store.ListPersonal, "gizli hediye 2")
	if m := oku(veri.TurOlay); m.Metin != "Cem updated their list" {
		t.Fatalf("İngilizce gizli olay yanlış: %q", m.Metin)
	}
	s.Show(efe.ID, FaceShowing, github.TitleIn(github.TitleMerged, true), []string{"kiara", "#10"}, 30)
	oku(veri.TurBirlesti)
}

func TestEkranIsleri(t *testing.T) {
	is := ekranIsleri(&github.Snapshot{
		Open: []github.PR{
			{Repo: "efe/a", Number: 1, Checks: github.ChecksPassed},
			{Repo: "efe/b", Number: 2, Checks: github.ChecksRunning},
			{Repo: "efe/c", Number: 3, Checks: github.ChecksFailed},
		},
		Merged: []github.PR{{Repo: "efe/d", Number: 4, MergedAt: time.Now()}},
	}, false)
	var ad []string
	for _, i := range is {
		ad = append(ad, i.Ad)
	}
	if got := strings.Join(ad, ","); got != "c #3,b #2,a #1,d #4" {
		t.Fatal(got)
	}
	if !is[0].Onem || !is[1].Canli || !strings.HasPrefix(is[3].Durum, "birleşti ") {
		t.Fatalf("%+v", is)
	}
}

func TestEkranKlavyesi(t *testing.T) {
	s, efe, _ := ekranSunucusu(t)
	s.SetTools(araclar.New(s.st, s))
	srv := httptest.NewServer(s.Handler())
	defer srv.Close()
	c := ekran.Sor(context.Background(), srv.URL+"/api/ekran", ekran.Istek{Mesaj: "12 çarpı 3 kaç eder"})
	if c.Hata != "" || !strings.Contains(c.Metin, "36") {
		t.Fatalf("araç cevabı beklenirdi (%s için): %+v", efe.Name, c)
	}
	// Beyin bağlı değilken anlaşılır bir hata dönmeli.
	if c := ekran.Sor(context.Background(), srv.URL+"/api/ekran", ekran.Istek{Mesaj: "bana bir masal anlat"}); c.Hata == "" {
		t.Fatalf("hata beklenirdi: %+v", c)
	}
}

// Tabletteki gösterge: kişi kendi görevlerini görür; Efe'nin kişisel görevi,
// GitHub işleri ve harcama başkasına gitmez.
func TestGosterge(t *testing.T) {
	s, efe, cem := ekranSunucusu(t)
	s.lg.ayar.GitHub = func() *github.Snapshot {
		return &github.Snapshot{At: time.Now(), Open: []github.PR{{Repo: "efe/gizli-depo", Number: 1}}}
	}
	ctx := context.Background()
	for _, g := range []struct {
		u           store.User
		liste, isim string
	}{{efe, store.ListPersonal, "Efe'nin sırrı"}, {cem, store.ListPersonal, "ödev"}, {efe, store.ListFamily, "ekmek"}} {
		if _, err := s.svc.AddTask(ctx, g.u, g.liste, g.isim, core.SourceScreen); err != nil {
			t.Fatal(err)
		}
	}
	al := func(u store.User) string {
		if err := s.st.AddSession(ctx, "t"+u.Name, u.ID); err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest("GET", "/api/gosterge", nil)
		r.Header.Set("Cookie", cookieName+"=t"+u.Name)
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
		return w.Body.String()
	}
	n := al(cem)
	for _, yok := range []string{"sırrı", "gizli-depo", `"butce":3`, `"sahibi":true`} {
		if strings.Contains(n, yok) {
			t.Fatalf("Cem bunu görmemeli: %s\n%s", yok, n)
		}
	}
	if !strings.Contains(n, "ödev") || !strings.Contains(n, "ekmek") || !strings.Contains(n, "Efe listesini güncelledi") {
		t.Fatal(n)
	}
	if e := al(efe); !strings.Contains(e, "gizli-depo") || !strings.Contains(e, "sırrı") || strings.Contains(e, "ödev") {
		t.Fatal(e)
	}
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/api/gosterge", nil))
	if w.Code != 401 {
		t.Fatal("girişsiz verilmemeli")
	}
}

// Başkasının kişisel görevi canlı yayınla da kimsenin yüzüne gitmez; LG'ye gider ama başlığı orada gizlenir.
func TestKisiselGorevSizmaz(t *testing.T) {
	s, efe, cem := ekranSunucusu(t)
	efeninki, ceminki, lg := s.hub.subscribe(efe.ID), s.hub.subscribe(cem.ID), s.hub.subscribe(0)
	if _, err := s.svc.AddTask(t.Context(), cem, store.ListPersonal, "gizli hediye", core.SourceScreen); err != nil {
		t.Fatal(err)
	}
	if len(efeninki) != 0 || len(ceminki) != 1 || len(lg) != 1 {
		t.Fatalf("efe %d, cem %d, lg %d", len(efeninki), len(ceminki), len(lg))
	}
	if b := string(<-ceminki); !strings.Contains(b, "gizli hediye") || !strings.Contains(b, `"detail_en":"Cem added `) {
		t.Fatal(b)
	}
}
