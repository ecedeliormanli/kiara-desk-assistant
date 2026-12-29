package ses

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/store"
)

// fakeGoogle, gelen istekleri ve harfleri sayar: "Google bize ne yazardı?"
type fakeGoogle struct {
	*httptest.Server
	requests, chars atomic.Int64
	status          int
	last            atomic.Value // son istenen ses adı
}

func newFake(t *testing.T) *fakeGoogle {
	f := &fakeGoogle{status: 200}
	tone := Sound{Rate: 24000, Samples: make([]float64, 2400)}
	for i := range tone.Samples {
		tone.Samples[i] = 0.3 * math.Sin(float64(i)/10)
	}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Input struct{ Text string }
			Voice struct{ Name string }
		}
		json.NewDecoder(r.Body).Decode(&in)
		f.requests.Add(1)
		f.chars.Add(countChars(in.Input.Text))
		f.last.Store(in.Voice.Name)
		if f.status == 307 {
			w.Header().Set("Location", f.URL+"/tekrar")
		}
		w.WriteHeader(f.status)
		if f.status == 200 {
			json.NewEncoder(w).Encode(map[string]any{"audioContent": tone.WAV()})
		}
	}))
	t.Cleanup(f.Close)
	return f
}

type env struct {
	db   string
	dir  string
	user store.User
	fake *fakeGoogle
	now  time.Time
}

func newEnv(t *testing.T) *env {
	d := t.TempDir()
	return &env{db: filepath.Join(d, "k.db"), dir: filepath.Join(d, "ses"), fake: newFake(t),
		user: store.User{ID: 1, Name: "Efe"}, now: time.Date(2027, 1, 10, 12, 0, 0, 0, time.UTC)}
}

// open, Kiara'yı yeniden başlatmak gibidir: aynı veritabanı, yeni program.
func (e *env) open(t *testing.T, l Limits) (*Speaker, *store.Store) {
	t.Helper()
	st, err := store.Open(e.db)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	vs, err := ParseVoices("Efe=Leda:en:jarvis,Cem=Enceladus:tr")
	if err != nil {
		t.Fatal(err)
	}
	s, err := New(st, NewGoogle("k", e.fake.URL), vs, l, e.dir)
	if err != nil {
		t.Fatal(err)
	}
	s.now = func() time.Time { return e.now }
	return s, st
}

func digits(n int) string {
	return strings.Repeat("7", n-3) + string([]byte{byte('0' + n%10), '1', '2'})
}

func TestMonthlyBrakeSurvivesRestartAndCountsEveryone(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	l := Limits{Month: 100, Day: 60}
	s, st := e.open(t, l)
	cem := store.User{ID: 2, Name: "Cem"}
	if _, err := s.Speak(ctx, e.user, digits(40)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Speak(ctx, cem, digits(21)); !errors.Is(err, store.ErrTTSDay) {
		t.Fatalf("günlük fren herkesi birlikte saymalı: %v", err)
	}
	st.Close()

	e.now = e.now.AddDate(0, 0, 1)
	s, _ = e.open(t, l)
	if _, err := s.Speak(ctx, cem, digits(60)); err != nil { // tam 100: sınır dahil
		t.Fatal(err)
	}
	e.now = e.now.AddDate(0, 0, 1)
	for i := 4; i < 20; i++ {
		if _, err := s.Speak(ctx, e.user, digits(i)); !errors.Is(err, store.ErrTTSMonth) {
			t.Fatalf("aylık fren tutmadı: %v", err)
		}
	}
	if r, c := e.fake.requests.Load(), e.fake.chars.Load(); r != 2 || c != 100 {
		t.Fatalf("Google'a %d istek, %d harf gitti", r, c)
	}
	e.now = time.Date(2027, 2, 1, 0, 1, 0, 0, time.UTC)
	if _, err := s.Speak(ctx, e.user, digits(10)); err != nil {
		t.Fatalf("yeni ayda ses geri gelmeli: %v", err)
	}
}

// Bozuk bir döngü: aynı anda yüzlerce farklı cümle. Google'a giden harf
// günlük sınırı asla geçmemeli.
func TestRunawayLoopStops(t *testing.T) {
	e := newEnv(t)
	s, _ := e.open(t, Limits{Month: 1000, Day: 300})
	done := make(chan bool)
	for i := 0; i < 200; i++ {
		go func() {
			s.Speak(context.Background(), e.user, "x"+strings.Repeat("a", i%13)+strings.Repeat("b", i/13))
			done <- true
		}()
	}
	for i := 0; i < 200; i++ {
		<-done
	}
	if c := e.fake.chars.Load(); c > 300 || c < 200 {
		t.Fatalf("%d harf gitti", c)
	}
}

func TestFailuresStillCountAndAreNotRetried(t *testing.T) {
	for _, status := range []int{500, 429, 307} {
		e := newEnv(t)
		e.fake.status = status
		s, st := e.open(t, Limits{Month: 100, Day: 100})
		if _, err := s.Speak(context.Background(), e.user, "hello you"); err == nil {
			t.Fatal("hata bekleniyordu")
		}
		us, _ := st.TTSUsageFor(context.Background(), "2027-01")
		if e.fake.requests.Load() != 1 || len(us) != 1 || us[0].Chars != 9 {
			t.Fatalf("%d: istek %d, sayaç %+v", status, e.fake.requests.Load(), us)
		}
	}
}

func TestNoCountNoRequest(t *testing.T) {
	e := newEnv(t)
	s, st := e.open(t, Limits{Month: 100, Day: 100})
	st.Close() // veritabanı bozuldu: sayamıyorsa konuşmamalı
	if _, err := s.Speak(context.Background(), e.user, "hello"); err == nil || e.fake.requests.Load() != 0 {
		t.Fatalf("sayaç yokken istek gitti: %v", err)
	}
}

func TestClockGoingBackIsRefused(t *testing.T) {
	e := newEnv(t)
	s, _ := e.open(t, Limits{Month: 100, Day: 100})
	ctx := context.Background()
	if _, err := s.Speak(ctx, e.user, "hello"); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []time.Time{e.now.AddDate(0, -1, 0), time.Date(2024, 9, 10, 0, 0, 0, 0, time.UTC)} {
		e.now = bad
		if _, err := s.Speak(ctx, e.user, "hello again"); !errors.Is(err, store.ErrTTSClock) {
			t.Fatalf("%v: %v", bad, err)
		}
	}
}

func TestUnsafeLimitsRefused(t *testing.T) {
	if MaxDayChars*31 >= 1_000_000 {
		t.Fatal("günlük tavan tek başına ayı bedava sınırın altında tutmalı")
	}
	for _, l := range []Limits{{0, 0}, {0, 10}, {10, 0}, {-1, 10}, {MaxMonthChars + 1, 10}, {10, MaxDayChars + 1}} {
		if _, err := New(nil, nil, nil, l, t.TempDir()); err == nil {
			t.Errorf("%+v kabul edildi", l)
		}
	}
}

func TestCacheIsFreeAndVoicePerPerson(t *testing.T) {
	e := newEnv(t)
	s, _ := e.open(t, Limits{Month: 1000, Day: 1000})
	ctx := context.Background()
	for i := 0; i < 3; i++ {
		if _, err := s.Speak(ctx, e.user, "Good morning, the list is empty."); err != nil {
			t.Fatal(err)
		}
	}
	if e.fake.requests.Load() != 1 || e.fake.last.Load() != "en-US-Chirp3-HD-Leda" {
		t.Fatalf("%d istek, ses %v", e.fake.requests.Load(), e.fake.last.Load())
	}
	s.Speak(ctx, e.user, "Süt almayı listene ekledim.")
	if e.fake.last.Load() != "tr-TR-Chirp3-HD-Leda" {
		t.Fatalf("Türkçe cümle %v ile okundu", e.fake.last.Load())
	}
	s.Speak(ctx, store.User{ID: 2, Name: "Cem"}, "Merhaba Cem!")
	if e.fake.last.Load() != "tr-TR-Chirp3-HD-Enceladus" {
		t.Fatalf("Cem'in sesi %v", e.fake.last.Load())
	}
	if _, err := s.Speak(ctx, store.User{ID: 3, Name: "Feride"}, "Merhaba"); !errors.Is(err, ErrSilent) {
		t.Fatalf("sesi seçilmemiş kişi: %v", err)
	}
}

func TestLanguage(t *testing.T) {
	for _, c := range []struct{ text, def, want string }{
		{`Done! I added "süt al" to your list.`, English, English},
		{"Is it IN the list? I think it is.", Turkish, English},
		{"Listende üç görev var.", English, Turkish},
		{"Tamam, silmedim.", English, Turkish},
		{"İyi geceler Cem!", Turkish, Turkish},
		{"Paris", English, English},
		{"Paris", Turkish, Turkish},
	} {
		if got := language(c.text, c.def); got != c.want {
			t.Errorf("%q: %s", c.text, got)
		}
	}
}

func TestClean(t *testing.T) {
	for in, want := range map[string]string{
		"**Tamam!** 🎉\n- süt":            "Tamam! - süt",
		"bak https://a.b/c?d":            "bak",
		" ✨ ":                            "",
		"...":                            "",
		"Bir iki üç. Dört beş altı yedi": "Bir iki üç.",
		"bir iki üç dört beş altı":       "bir iki üç dört",
	} {
		if got := clean(in, 18); got != want {
			t.Errorf("%q → %q, beklenen %q", in, got, want)
		}
	}
	if countChars("a🎉ş") != 4 {
		t.Error("harf sayısı eksik")
	}
}

func TestParseVoices(t *testing.T) {
	v, err := ParseVoices("Efe=Leda:en:jarvis, Cem=Enceladus:tr")
	if err != nil || v["efe"] != (Voice{"Leda", English, true}) || v["cem"] != (Voice{"Enceladus", Turkish, false}) {
		t.Fatalf("%v %v", v, err)
	}
	for _, bad := range []string{"Efe", "Efe=Leda", "Efe=Leda:fr", "=Leda:tr", "Efe=Leda:tr:robot"} {
		if _, err := ParseVoices(bad); err == nil {
			t.Errorf("%q kabul edildi", bad)
		}
	}
}

func TestSampleEffect(t *testing.T) {
	b, _, err := Sample()
	if err != nil {
		t.Fatal(err)
	}
	in, _ := ParseWAV(sample)
	out, err := ParseWAV(b)
	if err != nil || math.Abs(out.Seconds()-in.Seconds()-voiceStart-tail) > 0.01 {
		t.Fatalf("%.2f sn → %.2f sn, %v", in.Seconds(), out.Seconds(), err)
	}
	peak := 0.0
	for _, v := range out.Samples {
		peak = math.Max(peak, math.Abs(v))
	}
	if peak < 0.2 || peak > 0.91 {
		t.Fatalf("tepe %.2f", peak)
	}
}

func TestParseWAVRejectsJunk(t *testing.T) {
	good := Sound{Rate: 24000, Samples: []float64{0, 0.5}}.WAV()
	for _, b := range [][]byte{nil, []byte("RIFF"), good[:30], append([]byte("RIFF0000WAVEdata"), 255, 255, 255, 255)} {
		if _, err := ParseWAV(b); err == nil {
			t.Errorf("%q kabul edildi", b)
		}
	}
}

func TestPruneDropsOldest(t *testing.T) {
	d := t.TempDir()
	for i, n := range []string{"a", "b", "c"} {
		p := filepath.Join(d, n+".wav")
		os.WriteFile(p, make([]byte, 100), 0o600)
		at := time.Now().Add(time.Duration(i-5) * time.Hour)
		os.Chtimes(p, at, at)
	}
	if err := prune(d, 250); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(d, "a.wav")); err == nil {
		t.Error("en eski kalmış")
	}
	if _, err := os.Stat(filepath.Join(d, "b.wav")); err != nil {
		t.Error("fazla silindi")
	}
}
