package araclar

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/store"
)

func TestOzet(t *testing.T) {
	k := kur(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(meteo)) }))
	defer srv.Close()
	h := NewHava("Paris", 48.85, 2.35)
	h.base = srv.URL
	k.t.SetHava(h)
	gorev := func(u store.User, liste, ad string, bitti int64) {
		t.Helper()
		g, err := k.t.st.AddTask(t.Context(), store.Task{List: liste, OwnerID: u.ID, Title: ad, CreatedBy: u.ID, CreatedAt: 1})
		if err != nil {
			t.Fatal(err)
		}
		if bitti > 0 {
			k.t.st.SetDone(t.Context(), g.ID, bitti, u.ID)
		}
	}
	gorev(k.cem, store.ListPersonal, "ödev", 0)
	gorev(k.cem, store.ListPersonal, "kitap", 0)
	gorev(k.cem, store.ListPersonal, "biten", k.now.Unix())
	gorev(k.efe, store.ListPersonal, "gizli iş", 0)
	gorev(k.efe, store.ListFamily, "balkon", 0)
	gorev(k.efe, store.ListShopping, "süt", 0)
	k.t.SetMail(func(id int64) (int, bool, bool) { return 3, false, id == k.cem.ID })

	k.now = time.Date(2026, 12, 25, 8, 0, 0, 0, trt)
	c := k.sor(t, k.cem, "Günaydın!")
	icerir(t, "söz", c, "Günaydın Cem. Hava 5 derece, kapalı. Şemsiyeni al. Bugün 2 görevin var. Aile listesinde 1 görev var. 3 yeni mailin var.")
	kart := k.face.shown[len(k.face.shown)-1]
	icerir(t, "kart", kart, "☀️ Günaydın Cem!|Paris 5°, kapalı, bugün 1°/8°/", "Bugün 2 görevin var: ödev, kitap", "balkon")
	for _, y := range []string{"gizli", "biten", "süt"} {
		if strings.Contains(kart, y) {
			t.Errorf("kartta %q olmamalı: %s", y, kart)
		}
	}
	icerir(t, "en", k.sor(t, k.efe, "good morning Kiara"), "Good morning Efe.", "You have 1 task today.")
	if strings.Contains(k.sor(t, k.efe, "daily summary"), "mail") {
		t.Error("mail bağlı değilken söylenmemeli")
	}
	for _, m := range []string{"bu yazıyı özetle", "günaydın de bana ingilizce"} {
		if ozetRe.MatchString(yeniMetin(m).kat) {
			t.Errorf("%q özet sanıldı", m)
		}
	}

	// sabah kendiliğinden: günde bir kez, kişi kişi, sadece sabah
	bak := func(u store.User) bool {
		t.Helper()
		_, ok, err := k.t.SabahOzeti(t.Context(), u)
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}
	k.now = time.Date(2026, 12, 25, 4, 59, 0, 0, trt)
	if bak(k.cem) {
		t.Error("gece özet çıktı")
	}
	k.now = time.Date(2026, 12, 25, 7, 0, 0, 0, trt)
	if !bak(k.cem) || bak(k.cem) || !bak(k.efe) {
		t.Error("özet kişi başı günde bir kez çıkmalı")
	}
	k.now = k.now.AddDate(0, 0, 1)
	if !bak(k.cem) {
		t.Error("ertesi gün yine çıkmalı")
	}
	k.now = time.Date(2026, 12, 27, 12, 0, 0, 0, trt)
	if bak(k.cem) {
		t.Error("öğlen sabah özeti çıktı")
	}
}

func TestPomodoro(t *testing.T) {
	k := kur(t)
	durum := func(asama string, tur int) {
		t.Helper()
		p := k.face.pomodoro
		if p == nil || p.Asama != asama || p.Tur != tur || p.Kalan != p.Sure {
			t.Fatalf("beklenen %s %d, gelen %+v", asama, tur, p)
		}
	}
	gec := func(d time.Duration) {
		k.now = k.now.Add(d)
		k.t.Tick(t.Context(), t.Logf)
	}
	icerir(t, "başla", k.sor(t, k.cem, "pomodoro başlat"), "25 dakika çalış")
	durum(PomodoroCalis, 1)
	gec(10 * time.Minute)
	icerir(t, "ikinci basış", k.sor(t, k.cem, "pomodoro"), "1. turdasın, molaya 15:00 kaldı")
	icerir(t, "kalan", k.sor(t, k.cem, "zamanlayıcı ne kadar kaldı"), "molaya 15:00")
	gec(15 * time.Minute)
	durum(PomodoroMola, 1)
	for tur := 2; tur <= 4; tur++ {
		gec(5 * time.Minute)
		durum(PomodoroCalis, tur)
		gec(25 * time.Minute)
	}
	if k.face.pomodoro != nil {
		t.Fatalf("4 turdan sonra bitmeli: %+v", k.face.pomodoro)
	}
	if n := len(k.face.alarms); n != 7 || !strings.Contains(k.face.alarms[0], "Mola zamanı") || !strings.Contains(k.face.alarms[6], "4 turu") {
		t.Fatalf("alarmlar: %q", k.face.alarms)
	}

	for _, soz := range []string{"pomodoroyu durdur", "zamanlayıcıyı durdur"} {
		k.sor(t, k.cem, "pomodoro")
		k.sor(t, k.cem, soz)
		if p, _ := k.t.Pomodoro(t.Context(), k.cem.ID); p != nil || k.face.pomodoro != nil {
			t.Errorf("%q durdurmadı", soz)
		}
	}

	// netbook uzun süre kapalı kaldıysa sessizce biter
	k.sor(t, k.cem, "pomodoro")
	k.face.alarms = nil
	gec(3 * time.Hour)
	if k.face.pomodoro != nil || len(k.face.alarms) != 0 {
		t.Errorf("eski pomodoro sürdü: %+v %v", k.face.pomodoro, k.face.alarms)
	}
}
