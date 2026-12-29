// Package araclar, Kiara'nın yapay zekasız araçlarıdır: saat, tarih, hesap
// makinesi, zamanlayıcı, hatırlatma, not, hava ve UV. Cümleyi kendi
// kalıplarıyla anlar; hiçbir şeyi Claude'a (Haiku) göndermez, cümleyi anlamak
// için bile. Anlamazsa geri sorar.
package araclar

import (
	"context"
	"fmt"
	"log"
	"math"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/store"
	"github.com/ecedeliormanli/kiara-desk-assistant/internal/takvim"
)

// Face, cevapları ve çalan hatırlatmaları kişinin yüz ekranında gösterir.
type Face interface {
	Show(userID int64, mode, title string, lines []string, secs int)
	Alarm(userID int64, title string, lines []string, secs int)
	Pomodoro(userID int64, d *PomodoroDurum) // yüzdeki sayaç; nil = bitti
	Brief(userID int64, title string, lines []string)
}

type bekleyen struct {
	tur  string // "zamanlayici", "ne_zaman", "ne", "ne_ve_ne_zaman", "not"
	text string
	due  time.Time
	son  time.Time
}

const (
	bekleSure  = 3 * time.Minute
	enUzun     = 24 * time.Hour // zamanlayıcı
	enUzak     = 366 * 24 * time.Hour
	kartSuresi = 20
	alarmKarti = 300 // saniye
)

type Tools struct {
	st     *store.Store
	face   Face
	hava   *Hava
	uvSaat int // her sabahki UV kartı, gün içindeki dakika; -1 kapalı
	mail   func(userID int64) (yeni int, cok, bagli bool)
	now    func() time.Time

	kartHaber func(userID int64, cal bool, soz string)
	kartAcik  map[int64]int64 // ekranda duran zamanlı kart (eksiyse bütün gün süren hatırlatma) → kişi (kart.go)

	mu      sync.Mutex
	bek     map[int64]bekleyen
	havaSon map[int64]time.Time // kime en son ne zaman hava söylendi ("peki yarın?" için)
}

func New(st *store.Store, face Face) *Tools {
	return &Tools{st: st, face: face, uvSaat: -1, now: time.Now, bek: map[int64]bekleyen{}, havaSon: map[int64]time.Time{}}
}

func (t *Tools) SetClock(f func() time.Time) { t.now = f }
func (t *Tools) SetHava(h *Hava)             { t.hava = h }

// Hava, bağlı hava kaynağıdır (yoksa nil).
func (t *Tools) Hava() *Hava { return t.hava }

// SetUVSaat, her gün herkesin yüzüne UV kartının çıkacağı saattir ("08:30"; boş = kapalı).
func (t *Tools) SetUVSaat(s string) error {
	if strings.TrimSpace(s) == "" {
		t.uvSaat = -1
		return nil
	}
	v, err := time.Parse("15:04", s)
	if err != nil {
		return fmt.Errorf("UV saati SS:DD olmalı: %w", err)
	}
	t.uvSaat = v.Hour()*60 + v.Minute()
	return nil
}

// dil, iki dildeki cevaptan kişininkini seçer.
func dil(en bool, tr, eng string) string {
	if en {
		return eng
	}
	return tr
}

var (
	iptalRe     = regexp.MustCompile(`\b(iptal\w*|vazgec\w*|bosver|bos ver|cancel\w*|never ?mind|sil\w*|kaldir\w*|delete|remove|stop|durdur\w*|kapat\w*)\b`)
	sadeceIptal = regexp.MustCompile(`^\s*(iptal\w*|vazgec\w*|bosver|bos ver|cancel|never ?mind|hayir|no|bir sey yok)\s*[.!]*\s*$`)
	hepsiRe     = regexp.MustCompile(`\b(hepsi\w*|tum\w*|butun\w*|all)\b`)
	listeRe     = regexp.MustCompile(`\b(listele\w*|goster\w*|neler|ne var|var mi|hangi\w*|list|show|what)\b`)
	kalanRe     = regexp.MustCompile(`\b(kalan|kaldi|ne kadar|left|remaining)\b`)
	numaraRe    = regexp.MustCompile(`\b(\d{1,3})\b`)
	timerRe     = regexp.MustCompile(`\b(zamanlayici\w*|sayac\w*|timer\w*|kronometre\w*|geri say\w*|countdown)\b`)
	pomodoro    = regexp.MustCompile(`\bpomodoro`)
	alarmRe     = regexp.MustCompile(`\b(alarm\w*)\b`)
	kurRe       = regexp.MustCompile(`\b(kur\w*|ayarla\w*|set|start|baslat\w*)\b`)
	remRe       = regexp.MustCompile(`\b(hatirlat\w*|remind\w*|reminder\w*)\b`)
	remListRe   = regexp.MustCompile(`\b(hatirlatmalar\w*|reminders)\b`)
	notEkleRe   = regexp.MustCompile(`\b(notu?\s+(?:al|et|ekle|yaz|tut)\w*|not\s*:|take\s+a\s+note(?:\s+that)?|note\s+down|note\s+that|note\s*:|make\s+a\s+note(?:\s+that)?|add\s+(?:a\s+)?note)`)
	notListRe   = regexp.MustCompile(`\b(notlar\w*|my notes|notes)\b`)
	notSilRe    = regexp.MustCompile(`\b(not\w*|note\w*)\b`)
	saatRe      = regexp.MustCompile(`\bsaat\s+(kac|ne)\b|\bwhat\s+time\b|\bwhat'?s\s+the\s+time\b|\bcurrent\s+time\b`)
	tarihRe     = regexp.MustCompile(`\b(gunlerden\s+ne\w*|bugun\s+(?:ne|hangi)\s+gun\w*|bugunun\s+tarihi|tarih\w*|ayin\s+kac\w*|hangi\s+gundeyiz|what\s+day|what'?s\s+the\s+date|what\s+is\s+the\s+date|today'?s\s+date)\b`)
	havaRe      = regexp.MustCompile(`\b(hava\w*|yagmur\w*|yagis\w*|kar\s+yag\w*|sicaklik\w*|kac\s+derece|derece|semsiye\w*|uv|ultraviyole|gunes\s+krem\w*|weather|rain\w*|temperature|umbrella|sunscreen|forecast|snow\w*)\b`)
	uvRe        = regexp.MustCompile(`\b(uv|ultraviyole|gunes\s+krem\w*|sunscreen)\b`)
	// yüz menüsündeki ve listedeki hazır düğmeler: sorduğumuz sorunun cevabı sanılmaz
	hazirRe = regexp.MustCompile(`^(saat kac|hava nasil|notlarim|hatirlatmalarim|hatirlat|gunun ozeti|pomodoro|\d+ dakika kur|zamanlayici ne kadar kaldi|zamanlayiciyi durdur)$`)
	hesapRe = regexp.MustCompile(`\b(hesapla\w*|calculate)\b`)
)

// Handle, cümle araçlardan birine aitse cevabı döner (ok=true). ok=false ise
// cümle araçlarla ilgili değildir; isteyen Claude'a sorabilir.
func (t *Tools) Handle(ctx context.Context, u store.User, msg string) (string, bool, error) {
	m := yeniMetin(msg)
	if m.kat == "" {
		return "", false, nil
	}
	en := u.English()
	if ozetRe.MatchString(m.kat) { // kartı sözünden farklı: görev adları da yazar
		o, err := t.Ozet(ctx, u)
		if err == nil && t.face != nil {
			t.face.Brief(u.ID, o.Baslik, o.Satirlar)
		}
		return o.Soz, err == nil, err
	}
	cevap, ok, err := t.yonlendir(ctx, u, m, en)
	if err != nil || !ok {
		return cevap, ok, err
	}
	if t.face != nil {
		t.face.Show(u.ID, "gosteriyor", u.Assistant, satirlar(cevap), kartSuresi)
	}
	return cevap, true, nil
}

func satirlar(s string) []string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

func (t *Tools) yonlendir(ctx context.Context, u store.User, m *metin, en bool) (string, bool, error) {
	now := t.now()
	if c, ok, err := t.bekleyeniCoz(ctx, u, m, en, now); ok || err != nil {
		return c, ok, err
	}
	if ifade, ok := hesapMi(m.kat); ok {
		return t.hesap(ifade, en), true, nil
	}
	if remRe.MatchString(m.kat) {
		return t.hatirlatma(ctx, u, m, en, now)
	}
	if pomodoro.MatchString(m.kat) {
		return t.pomodoroCumle(ctx, u, m, en)
	}
	alarm := alarmRe.MatchString(m.kat)
	if timerRe.MatchString(m.kat) || alarm || kurRe.MatchString(m.kat) && sureRe.MatchString(m.kat) {
		if alarm && !timerRe.MatchString(m.kat) && !sureRe.MatchString(m.kat) && !iptalRe.MatchString(m.kat) && !kalanRe.MatchString(m.kat) {
			// "sabah 7'ye alarm kur": saatli alarm aslında bir hatırlatmadır
			return t.hatirlatma(ctx, u, m, en, now)
		}
		return t.zamanlayici(ctx, u, m, en, now)
	}
	if notEkleRe.MatchString(m.kat) || notListRe.MatchString(m.kat) || iptalRe.MatchString(m.kat) && notSilRe.MatchString(m.kat) && numaraRe.MatchString(m.kat) {
		return t.notlar(ctx, u, m, en, now)
	}
	if saatRe.MatchString(m.kat) {
		return dil(en, "Saat "+now.Format("15:04")+".", "It's "+now.Format("15:04")+"."), true, nil
	}
	if tarihRe.MatchString(m.kat) {
		return tarihYaz(now, en), true, nil
	}
	if havaRe.MatchString(m.kat) || havaDevamRe.MatchString(m.kat) && t.havaKonusuluyor(u, now) {
		t.mu.Lock()
		t.havaSon[u.ID] = now
		t.mu.Unlock()
		return t.havaCevap(ctx, m, en)
	}
	if hesapRe.MatchString(m.kat) {
		return dil(en, "Hesabı anlayamadım. Şöyle yazabilirsin: 12*3+4 ya da 100 bölü 8.",
			"I couldn't read that sum. Try: 12*3+4 or 100 divided by 8."), true, nil
	}
	return "", false, nil
}

// ---- Geri sorduğumuz sorunun cevabı ----

func (t *Tools) bekle(u store.User, b bekleyen) {
	t.mu.Lock()
	defer t.mu.Unlock()
	b.son = t.now().Add(bekleSure)
	t.bek[u.ID] = b
}

func (t *Tools) al(u store.User, now time.Time) (bekleyen, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	b, ok := t.bek[u.ID]
	delete(t.bek, u.ID)
	return b, ok && now.Before(b.son)
}

func (t *Tools) bekleyeniCoz(ctx context.Context, u store.User, m *metin, en bool, now time.Time) (string, bool, error) {
	b, ok := t.al(u, now)
	if !ok || hazirRe.MatchString(strings.TrimSpace(m.kat)) {
		return "", false, nil
	}
	if sadeceIptal.MatchString(m.kat) {
		return dil(en, "Tamam, vazgeçtim.", "Okay, never mind."), true, nil
	}
	switch b.tur {
	case "zamanlayici":
		d := m.sure()
		if d == 0 {
			if n, err := strconv.Atoi(strings.TrimSpace(m.kat)); err == nil && n > 0 {
				d = time.Duration(n) * time.Minute
			}
		}
		if d > 0 {
			return t.zamanlayiciKur(ctx, u, d, en, now)
		}
	case "ne_zaman":
		if d := m.sure(); d > 0 {
			return t.hatirlatmaKur(ctx, u, b.text, now.Add(d), en, now)
		}
		if due, ok := m.vakit(now); ok {
			return t.hatirlatmaKur(ctx, u, b.text, due, en, now)
		}
	case "ne":
		if s := m.kalan(); s != "" {
			return t.hatirlatmaKur(ctx, u, s, b.due, en, now)
		}
	case "ne_ve_ne_zaman": // "20 dakika sonra çayı"
		if !notEkleRe.MatchString(m.kat) && !timerRe.MatchString(m.kat) {
			return t.hatirlatma(ctx, u, m, en, now)
		}
	case "not":
		if s := m.kalan(); s != "" {
			return t.notEkle(ctx, u, s, en, now)
		}
	}
	return "", false, nil // anlaşılmadı: cümleyi baştan yorumla
}

// ---- Hesap ----

func (t *Tools) hesap(ifade string, en bool) string {
	v, err := hesapla(ifade)
	switch {
	case err == errSifir:
		return dil(en, "Sıfıra bölemem 🙂", "I can't divide by zero 🙂")
	case err != nil:
		return dil(en, "Hesabı anlayamadım. Şöyle yazabilirsin: 12*3+4", "I couldn't read that sum. Try: 12*3+4")
	}
	return strings.ReplaceAll(ifade, "*", "×") + " = " + sayiYaz(v, en)
}

// ---- Zamanlayıcı ----

func (t *Tools) zamanlayici(ctx context.Context, u store.User, m *metin, en bool, now time.Time) (string, bool, error) {
	if iptalRe.MatchString(m.kat) {
		rs, err := t.st.Reminders(ctx, u.ID, store.KindTimer)
		if err != nil {
			return "", false, err
		}
		pomodoro, err := t.pomodoroDurdur(ctx, u.ID)
		if err != nil {
			return "", false, err
		}
		if len(rs) == 0 && !pomodoro {
			return dil(en, "Kurulu zamanlayıcı yok.", "There's no timer running."), true, nil
		}
		for _, r := range rs {
			t.st.CancelReminder(ctx, u.ID, r.ID, now.Unix())
		}
		return dil(en, "Zamanlayıcıyı durdurdum.", "Timer stopped."), true, nil
	}
	d := m.sure()
	if d == 0 {
		rs, err := t.st.Reminders(ctx, u.ID, store.KindTimer)
		if err != nil {
			return "", false, err
		}
		if kalanRe.MatchString(m.kat) || listeRe.MatchString(m.kat) || len(rs) > 0 && !kurRe.MatchString(m.kat) {
			p, err := t.Pomodoro(ctx, u.ID)
			if err != nil {
				return "", false, err
			}
			if len(rs) == 0 && p == nil {
				return dil(en, "Kurulu zamanlayıcı yok.", "There's no timer running."), true, nil
			}
			var ls []string
			if p != nil {
				ls = append(ls, "Pomodoro: "+pomodoroKalan(p, en))
			}
			for _, r := range rs {
				k := time.Unix(r.DueAt, 0).Sub(now).Round(time.Second)
				ls = append(ls, dil(en, fmt.Sprintf("⏲ %s zamanlayıcıda %s kaldı.", r.Text, kalanYaz(k)),
					fmt.Sprintf("⏲ %s left on the %s timer.", kalanYaz(k), r.Text)))
			}
			return strings.Join(ls, "\n"), true, nil
		}
		t.bekle(u, bekleyen{tur: "zamanlayici"})
		return dil(en, "Kaç dakika kurayım?", "For how many minutes?"), true, nil
	}
	return t.zamanlayiciKur(ctx, u, d, en, now)
}

func (t *Tools) zamanlayiciKur(ctx context.Context, u store.User, d time.Duration, en bool, now time.Time) (string, bool, error) {
	if d < time.Second {
		return dil(en, "Kaç dakika kurayım?", "For how many minutes?"), true, nil
	}
	if d > enUzun {
		return dil(en, "Zamanlayıcıyı en fazla 24 saatlik kurabilirim. Daha uzunu için hatırlatma kur.",
			"I can set timers up to 24 hours. Use a reminder for longer."), true, nil
	}
	due := now.Add(d)
	ad := sureYaz(d, en)
	if _, err := t.st.AddReminder(ctx, store.Reminder{UserID: u.ID, Kind: store.KindTimer, Text: ad, DueAt: due.Unix(), CreatedAt: now.Unix()}); err != nil {
		return "", false, err
	}
	return dil(en, fmt.Sprintf("⏲ %s kurdum, saat %s olunca çalacak.", ad, due.Format("15:04")),
		fmt.Sprintf("⏲ %s timer set, it'll ring at %s.", ad, due.Format("15:04"))), true, nil
}

func sureYaz(d time.Duration, en bool) string {
	d = d.Round(time.Second)
	h, m, s := int(d.Hours()), int(d.Minutes())%60, int(d.Seconds())%60
	var p []string
	if h > 0 {
		p = append(p, fmt.Sprintf("%d %s", h, dil(en, "saat", cogul(h, "hour"))))
	}
	if m > 0 {
		p = append(p, fmt.Sprintf("%d %s", m, dil(en, "dakika", cogul(m, "minute"))))
	}
	if s > 0 {
		p = append(p, fmt.Sprintf("%d %s", s, dil(en, "saniye", cogul(s, "second"))))
	}
	return strings.Join(p, " ")
}

func cogul(n int, s string) string {
	if n == 1 {
		return s
	}
	return s + "s"
}

func kalanYaz(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	h, m, s := int(d.Hours()), int(d.Minutes())%60, int(d.Seconds())%60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%d:%02d", m, s)
}

// ---- Hatırlatma ----

func (t *Tools) hatirlatma(ctx context.Context, u store.User, m *metin, en bool, now time.Time) (string, bool, error) {
	rs, err := t.st.Reminders(ctx, u.ID, store.KindReminder)
	if err != nil {
		return "", false, err
	}
	if iptalRe.MatchString(m.kat) && !alarmRe.MatchString(m.kat) || iptalRe.MatchString(m.kat) && len(rs) > 0 && !sureRe.MatchString(m.kat) {
		return t.hatirlatmaIptal(ctx, u, m, rs, en, now)
	}
	d := m.sure()
	due, ok := time.Time{}, false
	if d > 0 {
		due, ok = now.Add(d), true
	} else {
		due, ok = m.vakit(now)
	}
	if !ok && (remListRe.MatchString(m.kat) || listeRe.MatchString(m.kat)) {
		return t.hatirlatmaListe(rs, en, now), true, nil
	}
	m.silHepsi(remRe)
	m.silHepsi(alarmRe)
	m.silHepsi(kurRe)
	text := m.kalan()
	if text == "" && alarmRe.MatchString(m.kat) {
		text = "Alarm"
	}
	switch {
	case !ok && text == "":
		t.bekle(u, bekleyen{tur: "ne_ve_ne_zaman"})
		return dil(en, "Neyi, ne zaman hatırlatayım? Örnek: \"yarın 9'da annemi aramayı hatırlat\" ya da \"20 dakika sonra çayı hatırlat\".",
			"What should I remind you of, and when? E.g. \"remind me tomorrow at 9 to call mom\" or \"remind me in 20 minutes to check the tea\"."), true, nil
	case !ok:
		t.bekle(u, bekleyen{tur: "ne_zaman", text: text})
		return dil(en, "Ne zaman hatırlatayım? (ör. 20 dakika sonra, yarın 9'da, akşam 8'de)",
			"When should I remind you? (e.g. in 20 minutes, tomorrow at 9, at 8 pm)"), true, nil
	case text == "":
		t.bekle(u, bekleyen{tur: "ne", due: due})
		return dil(en, "Neyi hatırlatayım?", "What should I remind you of?"), true, nil
	}
	return t.hatirlatmaKur(ctx, u, text, due, en, now)
}

func (t *Tools) hatirlatmaKur(ctx context.Context, u store.User, text string, due time.Time, en bool, now time.Time) (string, bool, error) {
	if !due.After(now) {
		return dil(en, "O saat geçti bile 🙂 Başka bir saat söyler misin?", "That time has already passed 🙂 Can you give me another?"), true, nil
	}
	if due.Sub(now) > enUzak {
		return dil(en, "En fazla bir yıl sonrası için hatırlatabilirim.", "I can only remind you up to a year ahead."), true, nil
	}
	if r := []rune(text); len(r) > 200 {
		text = string(r[:200])
	}
	if _, err := t.st.AddReminder(ctx, store.Reminder{UserID: u.ID, Kind: store.KindReminder, Text: text, DueAt: due.Unix(), CreatedAt: now.Unix()}); err != nil {
		return "", false, err
	}
	return dil(en, fmt.Sprintf("⏰ Tamam, %s olunca hatırlatırım: %s", zamanYaz(due, now, false), text),
		fmt.Sprintf("⏰ Okay, I'll remind you %s: %s", zamanYaz(due, now, true), text)), true, nil
}

func (t *Tools) hatirlatmaListe(rs []store.Reminder, en bool, now time.Time) string {
	if len(rs) == 0 {
		return dil(en, "Bekleyen hatırlatman yok.", "You have no reminders.")
	}
	ls := []string{dil(en, "Hatırlatmaların:", "Your reminders:")}
	for i, r := range rs {
		ls = append(ls, fmt.Sprintf("%d) %s: %s", i+1, hatirlatmaZamani(r, now, en), r.Text))
	}
	return strings.Join(ls, "\n")
}

func (t *Tools) hatirlatmaIptal(ctx context.Context, u store.User, m *metin, rs []store.Reminder, en bool, now time.Time) (string, bool, error) {
	if len(rs) == 0 {
		return dil(en, "Bekleyen hatırlatman yok.", "You have no reminders."), true, nil
	}
	var sec []store.Reminder
	switch loc := m.bul(numaraRe); {
	case hepsiRe.MatchString(m.kat):
		sec = rs
	case loc != nil:
		n, _ := strconv.Atoi(m.grup(loc, 1))
		if n < 1 || n > len(rs) {
			return dil(en, fmt.Sprintf("%d numaralı hatırlatma yok.\n", n), fmt.Sprintf("There's no reminder number %d.\n", n)) + t.hatirlatmaListe(rs, en, now), true, nil
		}
		sec = rs[n-1 : n]
	case len(rs) == 1:
		sec = rs
	default:
		return dil(en, "Hangisini iptal edeyim? Numarasını yaz (ör. \"2. hatırlatmayı iptal et\").\n",
			"Which one should I cancel? Tell me its number (e.g. \"cancel reminder 2\").\n") + t.hatirlatmaListe(rs, en, now), true, nil
	}
	for _, r := range sec {
		if err := t.st.CancelReminder(ctx, u.ID, r.ID, now.Unix()); err != nil {
			return "", false, err
		}
	}
	if len(sec) == 1 {
		return dil(en, "İptal ettim: "+sec[0].Text, "Cancelled: "+sec[0].Text), true, nil
	}
	return dil(en, fmt.Sprintf("%d hatırlatmayı iptal ettim.", len(sec)), fmt.Sprintf("Cancelled %d reminders.", len(sec))), true, nil
}

func hatirlatmaZamani(r store.Reminder, now time.Time, en bool) string {
	s := zamanYaz(time.Unix(r.DueAt, 0).In(now.Location()), now, en)
	if !r.AllDay {
		return s
	}
	return strings.TrimSuffix(strings.TrimSuffix(s, " 00:00"), " at") + dil(en, " bütün gün", ", all day")
}

// zamanYaz: "bugün 15:30", "yarın 09:00", "3 Ocak 09:00".
func zamanYaz(t, now time.Time, en bool) string {
	y1, m1, d1 := now.Date()
	bugun := time.Date(y1, m1, d1, 0, 0, 0, 0, now.Location())
	switch gun := int(t.Sub(bugun).Hours() / 24); {
	case gun == 0 && t.Sub(bugun) >= 0:
		return dil(en, "bugün ", "today at ") + t.Format("15:04")
	case gun == 1:
		return dil(en, "yarın ", "tomorrow at ") + t.Format("15:04")
	}
	if en {
		return t.Format("Jan 2 at 15:04")
	}
	return fmt.Sprintf("%d %s %s", t.Day(), takvim.Ay(t.Month()), t.Format("15:04"))
}

func tarihYaz(now time.Time, en bool) string {
	if en {
		return "Today is " + now.Format("Monday, January 2, 2006") + "."
	}
	return fmt.Sprintf("Bugün %d %s %d, %s.", now.Day(), takvim.Ay(now.Month()), now.Year(), takvim.Gun(now.Weekday()))
}

// ---- Notlar ----

func (t *Tools) notlar(ctx context.Context, u store.User, m *metin, en bool, now time.Time) (string, bool, error) {
	if loc := m.bul(notEkleRe); loc != nil {
		m.sil(loc[0], loc[1])
		text := m.kalan()
		if text == "" {
			t.bekle(u, bekleyen{tur: "not"})
			return dil(en, "Ne not alayım?", "What should I note down?"), true, nil
		}
		return t.notEkle(ctx, u, text, en, now)
	}
	ns, err := t.st.Notes(ctx, u.ID)
	if err != nil {
		return "", false, err
	}
	if iptalRe.MatchString(m.kat) {
		loc := m.bul(numaraRe)
		if loc == nil {
			return dil(en, "Hangi notu sileyim? Numarasını yaz (ör. \"2. notu sil\").", "Which note should I delete? Tell me its number (e.g. \"delete note 2\")."), true, nil
		}
		n, _ := strconv.Atoi(m.grup(loc, 1))
		if n < 1 || n > len(ns) {
			return dil(en, fmt.Sprintf("%d numaralı not yok.", n), fmt.Sprintf("There's no note number %d.", n)), true, nil
		}
		if err := t.st.DeleteNote(ctx, u.ID, ns[n-1].ID, now.Unix()); err != nil {
			return "", false, err
		}
		return dil(en, "Sildim: "+ns[n-1].Text, "Deleted: "+ns[n-1].Text), true, nil
	}
	if len(ns) == 0 {
		return dil(en, "Hiç notun yok. \"Not al: ...\" diye yazabilirsin.", "You have no notes. Say \"note: ...\" to add one."), true, nil
	}
	ls := []string{dil(en, "Notların:", "Your notes:")}
	for i, n := range ns {
		gun := ""
		if d, err := time.Parse("2006-01-02", n.Day); err == nil { // takvimden eklenen not
			gun = dil(en, fmt.Sprintf("%d %s: ", d.Day(), takvim.Ay(d.Month())), d.Format("Jan 2: "))
		}
		ls = append(ls, fmt.Sprintf("%d) %s%s", i+1, gun, n.Text))
	}
	return strings.Join(ls, "\n"), true, nil
}

func (t *Tools) notEkle(ctx context.Context, u store.User, text string, en bool, now time.Time) (string, bool, error) {
	if r := []rune(text); len(r) > 500 {
		text = string(r[:500])
	}
	if _, err := t.st.AddNote(ctx, store.Note{UserID: u.ID, Text: text, CreatedAt: now.Unix()}); err != nil {
		return "", false, err
	}
	return dil(en, "📝 Not aldım: ", "📝 Noted: ") + text, true, nil
}

// ---- Hava ----

// havaDevamRe: hava sorulduktan hemen sonraki "peki yarın?".
var havaDevamRe = regexp.MustCompile(`^(?:peki |ya |peki ya |and |what about |how about |and what about )?(?:yarin|bugun|tomorrow|today)(?: nasil| nasil olacak)?[ ?.!]*$`)

func (t *Tools) havaKonusuluyor(u store.User, now time.Time) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	son, ok := t.havaSon[u.ID]
	return ok && now.Sub(son) < 2*time.Minute
}

func (t *Tools) havaCevap(ctx context.Context, m *metin, en bool) (string, bool, error) {
	if t.hava == nil {
		return dil(en, "Hava durumu için konum ayarlanmadı.", "No location is set for the weather."), true, nil
	}
	h, err := t.hava.Getir(ctx)
	if err != nil {
		log.Printf("hava alınamadı: %v", err)
		return dil(en, "Hava durumuna şu an ulaşamıyorum, birazdan tekrar dene.", "I can't reach the weather service right now, try again soon."), true, nil
	}
	yer := t.hava.Yer
	yarin := false
	if loc := m.bul(gunRe); loc != nil {
		g := m.grup(loc, 1)
		yarin = strings.HasPrefix(g, "yarin") || g == "tomorrow"
	}
	if uvRe.MatchString(m.kat) && !strings.Contains(m.kat, "hava") && !strings.Contains(m.kat, "weather") {
		g := h.Bugun
		if yarin {
			g = h.Yarin
		}
		gun := dil(en, "Bugün", "Today")
		if yarin {
			gun = dil(en, "Yarın", "Tomorrow")
		}
		return dil(en, fmt.Sprintf("%s UV en fazla %.0f (%s). %s", gun, math.Round(g.UV), uvSeviye(g.UV, false), uvOneri(g.UV, false)),
			fmt.Sprintf("%s the UV index peaks at %.0f (%s). %s", gun, math.Round(g.UV), uvSeviye(g.UV, true), uvOneri(g.UV, true))), true, nil
	}
	if yarin {
		return dil(en, "Yarın "+yer+": "+gunYaz(h.Yarin, false), "Tomorrow in "+yer+": "+gunYaz(h.Yarin, true)), true, nil
	}
	return dil(en,
		fmt.Sprintf("Şu an %s %s, %s (hissedilen %s).\nBugün %s", yer, derece(h.Sicaklik), Durum(h.Kod, false), derece(h.Hissedilen), gunYaz(h.Bugun, false)),
		fmt.Sprintf("It's %s and %s in %s (feels like %s).\nToday %s", derece(h.Sicaklik), Durum(h.Kod, true), yer, derece(h.Hissedilen), gunYaz(h.Bugun, true))), true, nil
}

// ---- Arka plan: çalan hatırlatmalar ve sabah UV kartı ----

// Run, hatırlatma ve zamanlayıcıları çaldırır, her sabah UV kartını gösterir.
// ctx bitene kadar döner.
func (t *Tools) Run(ctx context.Context, logf func(string, ...any)) {
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	sonUV := ""
	var sonHava time.Time
	for {
		t.Tick(ctx, logf)
		if err := t.KartTick(ctx); err != nil {
			logf("kartlar okunamadı: %v", err)
		}
		// Havayı yarım saatte bir tazele: ekranlar (LG) ağa çıkmadan son veriyi okur.
		if t.hava != nil && t.now().Sub(sonHava) > 30*time.Minute {
			sonHava = t.now()
			go func() {
				c, cancel := context.WithTimeout(ctx, 20*time.Second)
				defer cancel()
				if _, err := t.hava.Getir(c); err != nil {
					logf("hava tazelenemedi: %v", err)
				}
			}()
		}
		if gun, ok := t.uvZamani(sonUV); ok {
			sonUV = gun
			t.SabahUV(ctx, logf)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// uvZamani, bugünün UV kartı saati geldiyse ve henüz gösterilmediyse true.
// Netbook o saatte kapalıysa sonradan göstermeyiz (1 saatten geç kaldıysak).
func (t *Tools) uvZamani(son string) (string, bool) {
	if t.uvSaat < 0 || t.hava == nil {
		return son, false
	}
	now := t.now()
	gun := now.Format("2006-01-02")
	dk := now.Hour()*60 + now.Minute()
	if gun == son || dk < t.uvSaat || dk > t.uvSaat+60 {
		return son, false
	}
	return gun, true
}

// Tick, zamanı gelen hatırlatmaları çaldırır.
func (t *Tools) Tick(ctx context.Context, logf func(string, ...any)) {
	now := t.now()
	rs, err := t.st.DueReminders(ctx, now.Unix())
	if err != nil {
		logf("hatırlatmalar okunamadı: %v", err)
		return
	}
	for _, r := range rs {
		if err := t.st.MarkFired(ctx, r.ID, now.Unix()); err != nil {
			logf("hatırlatma işaretlenemedi: %v", err)
			continue
		}
		if r.AllDay { // günü bitti; o gün kart olarak durdu (kart.go)
			continue
		}
		u, err := t.st.User(ctx, r.UserID)
		if err != nil {
			continue
		}
		if r.Kind == store.KindPomodoro {
			if err := t.pomodoroCaldi(ctx, u, r); err != nil {
				logf("pomodoro sürdürülemedi: %v", err)
			}
			continue
		}
		en := u.English()
		var title string
		lines := []string{r.Text}
		if r.Kind == store.KindTimer {
			title = dil(en, "⏲ Süre doldu!", "⏲ Time's up!")
			lines = []string{dil(en, r.Text+" bitti.", r.Text+" finished.")}
		} else {
			title = dil(en, "⏰ Hatırlatma", "⏰ Reminder")
		}
		if late := now.Sub(time.Unix(r.DueAt, 0)); late > 2*time.Minute {
			lines = append(lines, dil(en, fmt.Sprintf("(geç kaldım, vakti %s idi)", zamanYaz(time.Unix(r.DueAt, 0).In(now.Location()), now, false)),
				fmt.Sprintf("(late, it was due %s)", zamanYaz(time.Unix(r.DueAt, 0).In(now.Location()), now, true))))
		}
		if t.face != nil {
			t.face.Alarm(u.ID, title, lines, alarmKarti)
		}
		logf("%s için %s çaldı: %s", u.Name, r.Kind, r.Text)
	}
}

// SabahUV, herkesin yüzüne bugünün UV'sini ve kısa hava özetini gösterir.
func (t *Tools) SabahUV(ctx context.Context, logf func(string, ...any)) {
	if t.hava == nil || t.face == nil {
		return
	}
	h, err := t.hava.Getir(ctx)
	if err != nil {
		logf("sabah UV kartı: hava alınamadı: %v", err)
		return
	}
	us, err := t.st.Users(ctx)
	if err != nil {
		return
	}
	g := h.Bugun
	for _, u := range us {
		en := u.English()
		title := dil(en, fmt.Sprintf("☀️ Bugün UV %.0f (%s)", math.Round(g.UV), uvSeviye(g.UV, false)),
			fmt.Sprintf("☀️ UV today: %.0f (%s)", math.Round(g.UV), uvSeviye(g.UV, true)))
		lines := []string{uvOneri(g.UV, en), t.hava.Yer + ": " + gunYaz(g, en)}
		t.face.Show(u.ID, "gosteriyor", title, lines, 600)
	}
	logf("sabah UV kartı gösterildi: UV %.1f", g.UV)
}
