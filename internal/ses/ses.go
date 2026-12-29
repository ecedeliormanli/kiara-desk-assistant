// Package ses, Kiara'nın sesidir: Google Chirp 3 HD + Jarvis efekti.
//
// ÜCRET FRENİ: Google ayda 1 milyon harfe kadar bedava, sonrası paralıdır.
// Kiara o sınıra hiç yaklaşmaz. Google'a giden tek yol Speaker.synth'tir ve
// istekten ÖNCE harfleri veritabanına yazar; ay ya da gün sınırı dolduysa
// istek hiç gitmez, Kiara sadece yazıyla cevap verir. Günlük tavan tek başına
// da bir ayı bedava sınırın altında tutar (31 x 30.000 = 930.000).
package ses

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/store"
)

// Sınırların üst sınırları: ayar yanlış yazılsa bile bunlar aşılamaz.
const (
	MaxMonthChars = 800_000
	MaxDayChars   = 30_000

	maxSpoken  = 500       // tek cevapta en fazla bu kadar harf okunur
	cacheBytes = 300 << 20 // saklanan seslerin toplam boyutu
	effectVer  = "1"       // efekt değişirse artır: eski kayıtlar kullanılmaz
)

// clockFloor'dan eski bir tarih, netbook'un saati bozuk demektir.
var clockFloor = time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)

// Voice, bir kişinin robotunun sesidir.
type Voice struct {
	Name   string // Google Chirp 3 HD ses adı: Leda, Enceladus...
	Lang   string // dil anlaşılamazsa kullanılacak dil
	Jarvis bool   // Jarvis efekti
}

// ParseVoices, "Efe=Leda:en:jarvis, Cem=Enceladus:tr" yazısını okur.
func ParseVoices(s string) (map[string]Voice, error) {
	out := map[string]Voice{}
	for _, part := range strings.Split(s, ",") {
		if part = strings.TrimSpace(part); part == "" {
			continue
		}
		name, spec, ok := strings.Cut(part, "=")
		f := strings.Split(spec, ":")
		if !ok || strings.TrimSpace(name) == "" || len(f) < 2 || len(f) > 3 || f[0] == "" {
			return nil, fmt.Errorf("ses ayarı anlaşılamadı: %q (örnek: Efe=Leda:en:jarvis)", part)
		}
		v := Voice{Name: f[0]}
		switch f[1] {
		case "tr":
			v.Lang = Turkish
		case "en":
			v.Lang = English
		default:
			return nil, fmt.Errorf("ses dili tr ya da en olmalı: %q", part)
		}
		if len(f) == 3 {
			if f[2] != "jarvis" {
				return nil, fmt.Errorf("bilinmeyen efekt: %q", part)
			}
			v.Jarvis = true
		}
		out[strings.ToLower(strings.TrimSpace(name))] = v
	}
	return out, nil
}

// Limits, harf sınırlarıdır.
type Limits struct{ Month, Day int64 }

// Check, sınırların güvenli aralıkta olduğunu denetler. 0 "sınırsız" DEĞİLDİR.
func (l Limits) Check() error {
	if l.Month <= 0 || l.Month > MaxMonthChars || l.Day <= 0 || l.Day > MaxDayChars {
		return fmt.Errorf("ses sınırları güvenli değil: ay 1-%d, gün 1-%d harf olmalı", MaxMonthChars, MaxDayChars)
	}
	return nil
}

// Speaker, metni sese çevirir, sayar ve saklar.
type Speaker struct {
	st     *store.Store
	google *Google
	voices map[string]Voice
	limits Limits
	dir    string
	now    func() time.Time

	mu sync.Mutex // aynı anda tek ses üretilir: aynı cümle iki kez ödenmesin
}

// New, sınırlar güvenli değilse Speaker vermez; yani frensiz ses açılamaz.
func New(st *store.Store, g *Google, voices map[string]Voice, l Limits, dir string) (*Speaker, error) {
	if err := l.Check(); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, err
	}
	return &Speaker{st: st, google: g, voices: voices, limits: l, dir: dir, now: time.Now}, nil
}

// HasVoice, bu kişinin robotuna ses seçilmiş mi?
func (s *Speaker) HasVoice(u store.User) bool {
	_, ok := s.voices[strings.ToLower(u.Name)]
	return ok
}

// ErrSilent: söylenecek bir şey ya da seçilmiş ses yok.
var ErrSilent = errors.New("seslendirilecek bir şey yok")

// Speak, metnin WAV halini verir. Daha önce söylenmiş bir cümle diskten gelir
// ve sayaca yazılmaz.
func (s *Speaker) Speak(ctx context.Context, u store.User, text string) ([]byte, error) {
	v, ok := s.voices[strings.ToLower(u.Name)]
	if text = clean(text, maxSpoken); !ok || text == "" {
		return nil, ErrSilent
	}
	fallback := v.Lang
	switch u.Lang { // kişinin seçtiği dil, sesin varsayılanından önce gelir
	case store.LangEN:
		fallback = English
	case store.LangTR:
		fallback = Turkish
	}
	lang := language(text, fallback)

	s.mu.Lock()
	defer s.mu.Unlock()
	path := filepath.Join(s.dir, cacheKey(v, lang, text)+".wav")
	if b, err := os.ReadFile(path); err == nil {
		now := time.Now()
		os.Chtimes(path, now, now) // sık söylenenler silinmesin
		return b, nil
	}
	snd, err := s.synth(ctx, u, text, lang, v.Name)
	if err != nil {
		return nil, err
	}
	if v.Jarvis {
		snd = Jarvis(snd)
	}
	b := snd.WAV()
	if err := s.save(path, b); err != nil {
		log.Printf("ses saklanamadı: %v", err)
	}
	return b, nil
}

// synth, Google'a giden TEK yoldur: önce sayaç, sonra istek.
func (s *Speaker) synth(ctx context.Context, u store.User, text, lang, voice string) (Sound, error) {
	now := s.now()
	if now.Before(clockFloor) {
		return Sound{}, store.ErrTTSClock
	}
	n := countChars(text)
	if err := s.st.ReserveTTS(ctx, now.Format("2006-01-02"), u.ID, n, s.limits.Month, s.limits.Day); err != nil {
		return Sound{}, fmt.Errorf("ses freni: %w", err)
	}
	return s.google.synthesize(ctx, text, lang, voice)
}

func cacheKey(v Voice, lang, text string) string {
	h := sha256.Sum256([]byte(fmt.Sprintf("%s|%s|%s|%t|%s", effectVer, v.Name, lang, v.Jarvis, text)))
	return hex.EncodeToString(h[:16])
}

func (s *Speaker) save(path string, b []byte) error {
	tmp := path + ".yarim"
	if err := os.WriteFile(tmp, b, 0o640); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	return prune(s.dir, cacheBytes)
}

// prune, klasör büyürse en uzun süredir kullanılmayan sesleri siler.
func prune(dir string, max int64) error {
	paths, err := filepath.Glob(filepath.Join(dir, "*.wav"))
	if err != nil {
		return err
	}
	type file struct {
		path string
		size int64
		at   time.Time
	}
	var files []file
	var total int64
	for _, p := range paths {
		if fi, err := os.Stat(p); err == nil {
			files = append(files, file{p, fi.Size(), fi.ModTime()})
			total += fi.Size()
		}
	}
	sort.Slice(files, func(i, j int) bool { return files[i].at.Before(files[j].at) })
	for _, f := range files {
		if total <= max {
			break
		}
		if err := os.Remove(f.path); err != nil {
			return err
		}
		total -= f.size
	}
	return nil
}

//go:embed deneme.wav
var sample []byte

// Sample, Google'a gitmeden ses denemesi yapar: gömülü bir Leda cümlesine
// Jarvis efekti uygular ve bunun ne kadar sürdüğünü söyler.
func Sample() ([]byte, time.Duration, error) {
	t := time.Now()
	in, err := ParseWAV(sample)
	if err != nil {
		return nil, 0, err
	}
	b := Jarvis(in).WAV()
	return b, time.Since(t), nil
}
