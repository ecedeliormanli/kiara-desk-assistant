package araclar

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/store"
)

type fakeFace struct {
	shown  []string
	alarms []string

	pomodoro *PomodoroDurum
}

func (f *fakeFace) Show(userID int64, mode, title string, lines []string, secs int) {
	f.shown = append(f.shown, title+"|"+strings.Join(lines, "/"))
}
func (f *fakeFace) Alarm(userID int64, title string, lines []string, secs int) {
	f.alarms = append(f.alarms, title+"|"+strings.Join(lines, "/"))
}
func (f *fakeFace) Brief(userID int64, title string, lines []string) {
	f.shown = append(f.shown, title+"|"+strings.Join(lines, "/"))
}
func (f *fakeFace) Pomodoro(userID int64, d *PomodoroDurum) { f.pomodoro = d }

var trt = time.FixedZone("TRT", 3*3600)

type kurulum struct {
	t    *Tools
	face *fakeFace
	efe  store.User
	cem  store.User
	now  time.Time
}

func kur(t *testing.T) *kurulum {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "k.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	ctx := context.Background()
	efe, _ := st.AddUser(ctx, "Efe", "#e91e63", "x")
	st.SetLang(ctx, efe.ID, store.LangEN)
	efe, _ = st.User(ctx, efe.ID)
	cem, _ := st.AddUser(ctx, "Cem", "#1e88e5", "x")
	k := &kurulum{face: &fakeFace{}, efe: efe, cem: cem, now: time.Date(2026, 12, 25, 10, 0, 0, 0, trt)}
	k.t = New(st, k.face)
	k.t.SetClock(func() time.Time { return k.now })
	return k
}

func (k *kurulum) sor(t *testing.T, u store.User, msg string) string {
	t.Helper()
	c, ok, err := k.t.Handle(context.Background(), u, msg)
	if err != nil {
		t.Fatalf("%q: %v", msg, err)
	}
	if !ok {
		return "<claude>"
	}
	return c
}

func icerir(t *testing.T, msg, got string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(got, w) {
			t.Errorf("%q → %q, içinde %q yok", msg, got, w)
		}
	}
}

func TestClaudeyaGidenler(t *testing.T) {
	k := kur(t)
	for _, msg := range []string{
		"bugün ne yapsam", "süt al görevini ekle", "I'm not sure about this",
		"saat 5'te toplantı var, görev ekle", "naber kızım", "GitHub'da ne var",
	} {
		if got := k.sor(t, k.cem, msg); got != "<claude>" {
			t.Errorf("%q araçlara takıldı: %q", msg, got)
		}
	}
}

func TestSaatTarihHesap(t *testing.T) {
	k := kur(t)
	cases := []struct {
		u    store.User
		msg  string
		want []string
	}{
		{k.cem, "Saat kaç?", []string{"Saat 10:00."}},
		{k.cem, "SAAT KAC", []string{"10:00"}},
		{k.efe, "what time is it", []string{"It's 10:00."}},
		{k.cem, "bugün günlerden ne", []string{"25 Aralık 2026, Cuma"}},
		{k.efe, "what's the date", []string{"Friday, December 25, 2026"}},
		{k.cem, "12*3+4", []string{"= 40"}},
		{k.cem, "2,5 çarpı 4 kaç eder", []string{"= 10"}},
		{k.cem, "100 bölü 8", []string{"= 12,5"}},
		{k.efe, "100 divided by 8", []string{"= 12.5"}},
		{k.cem, "(2+3)*4-1", []string{"= 19"}},
		{k.cem, "2^10", []string{"= 1024"}},
		{k.cem, "5/0", []string{"Sıfıra bölemem"}},
		{k.cem, "hesapla elma", []string{"anlayamadım"}},
	}
	for _, c := range cases {
		icerir(t, c.msg, k.sor(t, c.u, c.msg), c.want...)
	}
	if len(k.face.shown) == 0 || !strings.HasPrefix(k.face.shown[0], "Kiara|") {
		t.Errorf("yüz kartı yok: %v", k.face.shown)
	}
}

func TestZamanlayici(t *testing.T) {
	k := kur(t)
	icerir(t, "5 dakika kur", k.sor(t, k.cem, "5 dakika kur"), "5 dakika kurdum", "10:05")
	icerir(t, "kalan", k.sor(t, k.cem, "zamanlayıcıda ne kadar kaldı"), "5:00 kaldı")
	icerir(t, "en", k.sor(t, k.efe, "set a timer for ten minutes"), "10 minutes timer set", "10:10")
	icerir(t, "yarim", k.sor(t, k.efe, "yarım saatlik zamanlayıcı"), "30 minutes")
	icerir(t, "1 saat 30", k.sor(t, k.efe, "timer 1 saat 30 dk"), "1 hour 30 minutes")
	icerir(t, "pomodoro", k.sor(t, k.efe, "pomodoro başlat"), "25 minutes")
	// geri sorma
	icerir(t, "soru", k.sor(t, k.cem, "zamanlayıcı kur"), "Kaç dakika")
	icerir(t, "cevap", k.sor(t, k.cem, "3"), "3 dakika kurdum")
	icerir(t, "soru2", k.sor(t, k.cem, "zamanlayıcı kur"), "Kaç dakika")
	icerir(t, "vazgec", k.sor(t, k.cem, "vazgeç"), "vazgeçtim")

	k.now = k.now.Add(5 * time.Minute)
	k.t.Tick(context.Background(), t.Logf)
	if len(k.face.alarms) != 2 || !strings.Contains(k.face.alarms[1], "Süre doldu!|5 dakika bitti") {
		t.Fatalf("alarm: %v", k.face.alarms)
	}
	k.t.Tick(context.Background(), t.Logf)
	if len(k.face.alarms) != 2 {
		t.Fatalf("iki kez çaldı: %v", k.face.alarms)
	}
	icerir(t, "yeni", k.sor(t, k.cem, "on beş dakikalık sayaç"), "15 dakika kurdum")
	icerir(t, "iptal", k.sor(t, k.cem, "zamanlayıcıyı iptal et"), "durdurdum")
	icerir(t, "iptal2", k.sor(t, k.cem, "zamanlayıcıyı durdur"), "Kurulu zamanlayıcı yok")
}

func TestHatirlatma(t *testing.T) {
	k := kur(t)
	cases := []struct {
		u    store.User
		msg  string
		want []string
	}{
		{k.cem, "yarın sabah 9'da annemi aramayı hatırlat", []string{"yarın 09:00", ": annemi aramayı"}},
		{k.cem, "20 dakika sonra çayı hatırlat", []string{"bugün 10:20", ": çayı"}},
		{k.cem, "bana saat 15:30'da ilacımı içmemi hatırlat", []string{"bugün 15:30", ": ilacımı içmemi"}},
		{k.cem, "akşam 8'de çöpü çıkarmayı hatırlat", []string{"bugün 20:00", "çöpü çıkarmayı"}},
		{k.cem, "8'de çöpü hatırlat", []string{"bugün 20:00"}}, // sabah 10'da "8'de" = akşam 8
		{k.cem, "hatirlat yarin 7de kosu", []string{"yarın 07:00", ": kosu"}},
		{k.efe, "remind me in 2 hours to check the oven", []string{"today at 12:00", ": check the oven"}},
		{k.efe, "remind me tomorrow at 7 pm to call dad", []string{"tomorrow at 19:00", ": call dad"}},
		{k.cem, "yarın 7'ye alarm kur", []string{"yarın 07:00", "Alarm"}},
	}
	for _, c := range cases {
		icerir(t, c.msg, k.sor(t, c.u, c.msg), c.want...)
	}
	// geri sorma: zaman eksik
	icerir(t, "eksik zaman", k.sor(t, k.cem, "faturayı ödemeyi hatırlat"), "Ne zaman")
	icerir(t, "zaman", k.sor(t, k.cem, "yarın öğlen"), "yarın 13:00", "faturayı ödemeyi")
	// geri sorma: ne eksik
	icerir(t, "eksik ne", k.sor(t, k.cem, "10 dakika sonra hatırlat"), "Neyi")
	icerir(t, "ne", k.sor(t, k.cem, "fırını kapat"), "bugün 10:10", "fırını kapat")

	icerir(t, "eksik ikisi", k.sor(t, k.efe, "hatırlat"), "What should I remind you of, and when")
	icerir(t, "ikisi", k.sor(t, k.efe, "20 dakika sonra çayı"), "10:20", "çayı")
	icerir(t, "ikisi iptal", k.sor(t, k.efe, "cancel reminder 1"), "çayı")
	liste := k.sor(t, k.cem, "hatırlatmalarım")
	icerir(t, "liste", liste, "1) bugün 10:10: fırını kapat", "annemi aramayı")
	icerir(t, "iptal", k.sor(t, k.cem, "1. hatırlatmayı iptal et"), "İptal ettim: fırını kapat")
	icerir(t, "iptal belirsiz", k.sor(t, k.cem, "hatırlatmayı iptal et"), "Hangisini")

	// Efe'nin hatırlatmaları Cem'e karışmaz
	icerir(t, "efe liste", k.sor(t, k.efe, "my reminders"), "check the oven", "call dad")
	if strings.Contains(k.sor(t, k.efe, "my reminders"), "annemi") {
		t.Error("Cem'in hatırlatması Efe'de görünüyor")
	}

	k.now = k.now.Add(20 * time.Minute)
	k.t.Tick(context.Background(), t.Logf)
	if len(k.face.alarms) != 1 || !strings.Contains(k.face.alarms[0], "çayı") {
		t.Fatalf("alarm: %v", k.face.alarms)
	}
}

func TestNotlar(t *testing.T) {
	k := kur(t)
	icerir(t, "bos", k.sor(t, k.cem, "notlarım"), "Hiç notun yok")
	icerir(t, "ekle", k.sor(t, k.cem, "not al: Pazartesi kırtasiye"), "Not aldım: Pazartesi kırtasiye")
	icerir(t, "ekle2", k.sor(t, k.cem, "wifi şifresi kapının arkasında diye not al"), "Not aldım: wifi şifresi kapının arkasında")
	icerir(t, "soru", k.sor(t, k.cem, "not al"), "Ne not alayım")
	icerir(t, "cevap", k.sor(t, k.cem, "süt bitti"), "Not aldım: süt bitti")
	// soru sorulmuşken menüden bir düğmeye basılırsa düğme çalışır, not olmaz
	k.sor(t, k.cem, "not al")
	icerir(t, "dugme", k.sor(t, k.cem, "notlarım"), "Notların")
	icerir(t, "liste", k.sor(t, k.cem, "notlarımı göster"), "1) Pazartesi kırtasiye", "3) süt bitti")
	icerir(t, "sil", k.sor(t, k.cem, "2. notu sil"), "Sildim: wifi")
	icerir(t, "liste2", k.sor(t, k.cem, "notlar"), "2) süt bitti")
	icerir(t, "en", k.sor(t, k.efe, "note: buy film"), "Noted: buy film")
	if strings.Contains(k.sor(t, k.efe, "my notes"), "süt") {
		t.Error("Cem'in notu Efe'de görünüyor")
	}
}

const meteo = `{"current":{"temperature_2m":4.6,"apparent_temperature":1.2,"weather_code":3},
"daily":{"weather_code":[61,0],"temperature_2m_max":[8.4,10.1],"temperature_2m_min":[1.2,-2.5],
"precipitation_probability_max":[70,0],"uv_index_max":[1.6,6.3]}}`

func TestHava(t *testing.T) {
	k := kur(t)
	icerir(t, "konumsuz", k.sor(t, k.cem, "hava nasıl"), "konum ayarlanmadı")

	n := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n++
		if r.URL.Query().Get("latitude") != "48.8500" {
			t.Errorf("konum: %s", r.URL.RawQuery)
		}
		w.Write([]byte(meteo))
	}))
	defer srv.Close()
	h := NewHava("Paris", 48.85, 2.35)
	h.base = srv.URL
	h.now = func() time.Time { return k.now }
	k.t.SetHava(h)

	if _, ok, _ := k.t.Handle(t.Context(), k.efe, "Peki yarın?"); ok {
		t.Error("hava konuşulmadan \"peki yarın\" hava sorusu sayılmamalı")
	}
	icerir(t, "hava", k.sor(t, k.cem, "hava nasıl"), "Şu an Paris 5°, kapalı (hissedilen 1°)", "Bugün 1°/8°, yağmurlu, yağmur ihtimali %70", "UV en fazla 2 (düşük)", "Şemsiye al")
	icerir(t, "devam", k.sor(t, k.cem, "Peki yarın?"), "Yarın Paris: -3°/10°, açık")
	icerir(t, "yarin", k.sor(t, k.cem, "yarın hava nasıl olacak"), "Yarın Paris: -3°/10°, açık", "UV en fazla 6 (yüksek)")
	icerir(t, "uv", k.sor(t, k.cem, "bugün UV kaç"), "Bugün UV en fazla 2 (düşük). Güneş kremi gerekmez.")
	icerir(t, "uv yarin", k.sor(t, k.cem, "yarın güneş kremi lazım mı"), "Yarın UV en fazla 6 (yüksek)", "⚠️")
	icerir(t, "en", k.sor(t, k.efe, "what's the weather like"), "It's 5° and overcast in Paris", "UV up to 2 (low)")
	if n != 1 {
		t.Errorf("önbellek çalışmıyor: %d istek", n)
	}

	// sabah UV kartı: herkese, kendi dilinde, günde bir kez
	k.t.SetUVSaat("08:30")
	k.face.shown = nil
	k.now = time.Date(2026, 12, 26, 8, 0, 0, 0, trt)
	if _, ok := k.t.uvZamani(""); ok {
		t.Error("08:00'de UV kartı çıktı")
	}
	k.now = time.Date(2026, 12, 26, 8, 31, 0, 0, trt)
	gun, ok := k.t.uvZamani("")
	if !ok {
		t.Fatal("08:31'de UV zamanı gelmedi")
	}
	if _, ok := k.t.uvZamani(gun); ok {
		t.Error("UV kartı iki kez")
	}
	k.t.SabahUV(context.Background(), t.Logf)
	if len(k.face.shown) != 2 || !strings.Contains(k.face.shown[0], "UV today") || !strings.Contains(k.face.shown[1], "Bugün UV") {
		t.Errorf("UV kartları: %v", k.face.shown)
	}
}
