package kulak

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/ses"
	"github.com/ecedeliormanli/kiara-desk-assistant/internal/store"
)

func tone(seconds, level float64) []byte {
	s := ses.Sound{Rate: 16000, Samples: make([]float64, int(seconds*16000))}
	for i := range s.Samples {
		s.Samples[i] = level * math.Sin(float64(i)/8)
	}
	return s.WAV()
}

type fakeGroq struct {
	replies []string
	status  int
	langs   []string
	bytes   int
}

func (f *fakeGroq) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Authorization") != "Bearer gizli" || r.FormValue("model") != GroqModel {
		w.WriteHeader(401)
		return
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		w.WriteHeader(400)
		return
	}
	b, _ := io.ReadAll(file)
	f.bytes = len(b)
	n := len(f.langs)
	f.langs = append(f.langs, r.FormValue("language"))
	if f.status != 0 {
		w.WriteHeader(f.status)
	}
	fmt.Fprint(w, f.replies[min(n, len(f.replies)-1)])
}

func setup(t *testing.T, limit int64, f *fakeGroq) (*Ear, *store.Store) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "k.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	e, err := New(st, NewGroq("gizli", srv.URL, GroqModel), limit)
	if err != nil {
		t.Fatal(err)
	}
	return e, st
}

const good = `{"text":" Hava nasıl? ","language":"turkish","segments":[{"no_speech_prob":0.01,"avg_logprob":-0.2}]}`

var (
	cem = store.User{ID: 2, Lang: "tr"}
	efe = store.User{ID: 1, Lang: "en"}
)

func TestListen(t *testing.T) {
	ctx := context.Background()
	f := &fakeGroq{replies: []string{good}}
	e, _ := setup(t, 100, f)
	wav := tone(1, 0.2)
	for _, u := range []store.User{cem, efe} {
		if got, err := e.Listen(ctx, u, wav); err != nil || got != "Hava nasıl?" {
			t.Fatalf("%q %v", got, err)
		}
	}
	if f.bytes != len(wav) || f.langs[0] != "tr" || f.langs[1] != "" {
		t.Fatalf("giden: %d bayt, diller %q", f.bytes, f.langs)
	}
}

// Efe'nin kısa Türkçe cümlesi başka dil sanılırsa bir kez Türkçe sorulur; o da sayılır.
func TestWrongLanguage(t *testing.T) {
	ctx := context.Background()
	f := &fakeGroq{replies: []string{`{"text":"Hava necədir","language":"azerbaijani"}`, good}}
	e, st := setup(t, 100, f)
	if got, err := e.Listen(ctx, efe, tone(1, 0.2)); err != nil || got != "Hava nasıl?" {
		t.Fatalf("%q %v", got, err)
	}
	us, _ := st.STTUsageFor(ctx, time.Now().Format("2006-01"))
	if len(f.langs) != 2 || f.langs[1] != "tr" || len(us) != 1 || us[0].Requests != 2 || us[0].Ms != 2000 {
		t.Fatalf("istekler %q, sayaç %+v", f.langs, us)
	}
}

// Boş, bozuk ve çok uzun kayıtlar servise gitmez.
func TestNothingToSend(t *testing.T) {
	ctx := context.Background()
	f := &fakeGroq{replies: []string{good}}
	e, _ := setup(t, 100, f)
	for _, b := range [][]byte{tone(1, 0.001), tone(0.1, 0.3)} {
		if got, err := e.Listen(ctx, efe, b); err != nil || got != "" {
			t.Fatalf("%q %v", got, err)
		}
	}
	for _, b := range [][]byte{nil, []byte("wav değil"), tone(26, 0.2)} {
		if _, err := e.Listen(ctx, efe, b); !errors.Is(err, ErrBadAudio) {
			t.Fatal(err)
		}
	}
	if len(f.langs) != 0 {
		t.Fatalf("%d istek gitti", len(f.langs))
	}
}

func TestInventedText(t *testing.T) {
	for _, r := range []string{
		`{"text":"Altyazı M.K.","language":"turkish"}`,
		`{"text":"İzlediğiniz için teşekkür ederim.","language":"turkish"}`,
		`{"text":" ... ","language":"turkish"}`,
		`{"text":"bir şeyler","language":"turkish","segments":[{"no_speech_prob":0.9,"avg_logprob":-1.4}]}`,
	} {
		e, _ := setup(t, 100, &fakeGroq{replies: []string{r}})
		if got, err := e.Listen(context.Background(), efe, tone(1, 0.2)); err != nil || got != "" {
			t.Fatalf("%s: %q %v", r, got, err)
		}
	}
}

// Fren: sınır herkes için ortaktır, başarısız istek de sayılır ve tekrarlanmaz.
func TestBrake(t *testing.T) {
	ctx := context.Background()
	f := &fakeGroq{replies: []string{`{"error":{"message":"bozuk"}}`}, status: 500}
	e, st := setup(t, 2, f)
	wav := tone(1, 0.2)
	if _, err := e.Listen(ctx, efe, wav); err == nil || errors.Is(err, ErrFull) || len(f.langs) != 1 {
		t.Fatalf("%v, %d istek", err, len(f.langs))
	}
	f.status = 429
	if _, err := e.Listen(ctx, cem, wav); !errors.Is(err, ErrFull) || len(f.langs) != 2 {
		t.Fatalf("%v, %d istek", err, len(f.langs))
	}
	f.status = 0
	for _, u := range []store.User{efe, cem} {
		if _, err := e.Listen(ctx, u, wav); !errors.Is(err, ErrFull) || !errors.Is(err, store.ErrSTTDay) {
			t.Fatal(err)
		}
	}
	real := time.Now()
	e.now = func() time.Time { return real.AddDate(0, 0, -1) }
	if _, err := e.Listen(ctx, efe, wav); !errors.Is(err, store.ErrSTTClock) {
		t.Fatal(err)
	}
	st.Close()
	if _, err := e.Listen(ctx, efe, wav); err == nil {
		t.Fatal("sayaç yazılamıyorsa istek gitmemeli")
	}
	if len(f.langs) != 2 {
		t.Fatalf("frene rağmen %d istek gitti", len(f.langs))
	}
	for _, n := range []int64{0, MaxDayRequests + 1} {
		if _, err := New(st, nil, n); err == nil {
			t.Fatalf("sınır %d kabul edilmemeli", n)
		}
	}
}

// Tabletin sıkıştırmasının (static/kulak.js) aynısı.
func pack(s ses.Sound) []byte {
	b := []byte{'K', 'A', byte(s.Rate), byte(s.Rate >> 8)}
	value, index := 0, 0
	for i, v := range s.Samples {
		step := imaStep[index]
		diff, code, d := int(v*32767)-value, 0, step>>3
		if diff < 0 {
			code, diff = 8, -diff
		}
		for bit, part := 4, step; bit > 0; bit, part = bit>>1, part>>1 {
			if diff >= part {
				code |= bit
				diff -= part
				d += part
			}
		}
		if code&8 != 0 {
			d = -d
		}
		value = max(-32768, min(32767, value+d))
		index = max(0, min(88, index+imaIndex[code&7]))
		if i%2 == 0 {
			b = append(b, byte(code))
		} else {
			b[len(b)-1] |= byte(code << 4)
		}
	}
	return b
}

func TestUnpack(t *testing.T) {
	in, err := ses.ParseWAV(tone(1, 0.4))
	if err != nil {
		t.Fatal(err)
	}
	b := pack(in)
	out, err := ses.ParseWAV(Unpack(b))
	if err != nil || out.Rate != 16000 || len(out.Samples) != len(in.Samples) || len(b) > 8100 {
		t.Fatalf("%v, hız %d, %d örnek, %d bayt", err, out.Rate, len(out.Samples), len(b))
	}
	var noise, power float64
	for i := range in.Samples {
		noise += math.Pow(in.Samples[i]-out.Samples[i], 2)
		power += in.Samples[i] * in.Samples[i]
	}
	if snr := 10 * math.Log10(power/noise); snr < 25 {
		t.Fatalf("ses bozuldu: %.0f dB", snr)
	}
	for _, b := range [][]byte{nil, []byte("KA"), []byte("KA\x00\x00\x01")} { // bozuk gövde çökertmesin
		if _, err := ses.ParseWAV(Unpack(b)); err == nil {
			t.Fatalf("%q kabul edilmemeli", b)
		}
	}
}
