package araclar

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"strings"
	"time"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/store"
)

// Zamanlı kartlar: kişi günleri, saat aralığını ve içinde ne olacağını seçer
// (günün özeti, hava, UV, kendi yazısı); kart o aralıkta gözlerin altında durur.
// Yapay zeka kullanmaz.

// ErrKart, kaydedilmek istenen kartta bir şey eksik ya da yanlış.
var ErrKart = errors.New("kart kaydedilemedi")

const enCokKart = 30

var (
	errKartBos   = fmt.Errorf("%w: ne göstereceğimi seç ya da bir yazı yaz", ErrKart)
	errKartSaat  = fmt.Errorf("%w: bitiş saati başlangıçtan sonra olmalı", ErrKart)
	errKartGun   = fmt.Errorf("%w: en az bir gün seç", ErrKart)
	errKartGecti = fmt.Errorf("%w: o gün ve saat geçti bile", ErrKart)
	errKartCok   = fmt.Errorf("%w: en fazla %d kart olabilir", ErrKart, enCokKart)
)

// KartKaydet, kartı denetleyip ekler (ID 0) ya da değiştirir.
func (t *Tools) KartKaydet(ctx context.Context, c store.Card) (store.Card, error) {
	c.Title, c.Text = kirp(c.Title, 40), kirp(c.Text, 200)
	switch {
	case !c.Brief && !c.Weather && !c.UV && c.Text == "":
		return c, errKartBos
	case c.Start < 0 || c.End > 24*60 || c.End <= c.Start:
		return c, errKartSaat
	case c.Days < 0 || c.Days > 127:
		return c, errKartGun
	}
	if c.Days > 0 {
		c.Date = ""
	} else {
		if _, err := time.Parse(time.DateOnly, c.Date); err != nil {
			return c, errKartGun
		}
		if c.Enabled && kartGecti(c, t.now()) {
			return c, errKartGecti
		}
	}
	if c.ID == 0 {
		cs, err := t.st.Cards(ctx, c.UserID)
		if err != nil {
			return c, err
		}
		if len(cs) >= enCokKart {
			return c, errKartCok
		}
	}
	return t.st.SaveCard(ctx, c)
}

func kirp(s string, n int) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > n {
		s = strings.TrimSpace(string(r[:n]))
	}
	return s
}

func dakika(now time.Time) int { return now.Hour()*60 + now.Minute() }

// kartGecti: bir kerelik kartın vakti geçti mi.
func kartGecti(c store.Card, now time.Time) bool {
	bugun := now.Format(time.DateOnly)
	return c.Days == 0 && (c.Date < bugun || c.Date == bugun && c.End <= dakika(now))
}

// KartGecti: bir kerelik kartın vakti geçti mi (listede soluk görünür).
func (t *Tools) KartGecti(c store.Card) bool { return kartGecti(c, t.now()) }

// kartVakti: kart şu an ekranda durmalı mı.
func kartVakti(c store.Card, now time.Time) bool {
	gunu := c.Days&(1<<now.Weekday()) != 0
	if c.Days == 0 {
		gunu = c.Date == now.Format(time.DateOnly)
	}
	dk := dakika(now)
	return c.Enabled && gunu && dk >= c.Start && dk < c.End
}

// KartYuzu, kartın ekranda görünen halidir.
type KartYuzu struct {
	Anahtar  string   `json:"anahtar"` // bugünkü bu kart; kapatılınca o gün bir daha çıkmasın diye
	ID       int64    `json:"id"`
	Baslik   string   `json:"baslik"`
	Satirlar []string `json:"satirlar"`
	Kalan    int      `json:"kalan"` // kaç saniye daha duracak
	Alarm    bool     `json:"alarm,omitempty"`
	Donsun   bool     `json:"donsun,omitempty"` // kapatılsa da bir saat sonra geri gelsin
}

// Bütün gün süren hatırlatmaların kartı bu saatte çıkar, gece yarısına kadar durur.
const butunGunBasla = 7

// butunGunler, herkesin şu an ekranda durması gereken bütün günlük hatırlatmalarıdır.
func (t *Tools) butunGunler(ctx context.Context, now time.Time) ([]store.Reminder, error) {
	if now.Hour() < butunGunBasla {
		return nil, nil
	}
	return t.st.AllDayReminders(ctx, time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).Unix())
}

// SimdikiKartlar, kişinin şu an ekranda durması gereken kartlarıdır.
func (t *Tools) SimdikiKartlar(ctx context.Context, u store.User) ([]KartYuzu, error) {
	cs, err := t.st.Cards(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	now := t.now()
	out := []KartYuzu{}
	for _, c := range cs {
		if kartVakti(c, now) {
			y := t.kartYuzu(ctx, u, c)
			y.Kalan = (c.End-dakika(now))*60 - now.Second()
			out = append(out, y)
		}
	}
	rs, err := t.butunGunler(ctx, now)
	if err != nil {
		return nil, err
	}
	b := KartYuzu{Anahtar: "gun " + now.Format(time.DateOnly), Baslik: dil(u.English(), "⏰ Bugün", "⏰ Today"),
		Kalan: (24*60-dakika(now))*60 - now.Second(), Donsun: true}
	for _, r := range rs {
		if r.UserID == u.ID {
			b.Anahtar += fmt.Sprintf(" %d", r.ID) // yenisi eklenince kapatılmış kart da geri gelsin
			b.Satirlar = append(b.Satirlar, r.Text)
		}
	}
	if len(b.Satirlar) > 0 {
		out = append(out, b)
	}
	return out, nil
}

// KartDene, kartı saatini beklemeden gösterir.
func (t *Tools) KartDene(ctx context.Context, u store.User, id int64) (KartYuzu, error) {
	cs, err := t.st.Cards(ctx, u.ID)
	if err != nil {
		return KartYuzu{}, err
	}
	for _, c := range cs {
		if c.ID == id {
			return t.kartYuzu(ctx, u, c), nil
		}
	}
	return KartYuzu{}, store.ErrNotFound
}

func (t *Tools) kartYuzu(ctx context.Context, u store.User, c store.Card) KartYuzu {
	en := u.English()
	y := KartYuzu{
		Anahtar: fmt.Sprintf("%d %s %d-%d", c.ID, t.now().Format(time.DateOnly), c.Start, c.End),
		ID:      c.ID, Baslik: KartAdi(c, en), Satirlar: []string{}, Alarm: c.Alarm,
	}
	if c.Brief {
		o, err := t.Ozet(ctx, u)
		if err != nil {
			log.Printf("karttaki özet: %v", err)
		}
		if c.Title == "" {
			y.Baslik = o.Baslik
		}
		y.Satirlar = append(y.Satirlar, o.Satirlar...)
	}
	if c.Weather || c.UV {
		y.Satirlar = append(y.Satirlar, t.kartHavasi(ctx, c, en)...)
	}
	for _, s := range satirlar(c.Text) {
		if s != y.Baslik { // başlıksız kartta yazı zaten başlıktadır
			y.Satirlar = append(y.Satirlar, s)
		}
	}
	return y
}

// KartAdi, kartın başlığıdır; kişi yazmadıysa içindekilerden çıkar.
func KartAdi(c store.Card, en bool) string {
	switch {
	case c.Title != "":
		return c.Title
	case c.Brief:
		return dil(en, "Günün özeti", "Today at a glance")
	case c.Weather && c.UV:
		return dil(en, "Hava ve UV", "Weather and UV")
	case c.Weather:
		return dil(en, "Hava", "Weather")
	case c.UV:
		return "UV"
	}
	return satirlar(c.Text)[0]
}

func (t *Tools) kartHavasi(ctx context.Context, c store.Card, en bool) []string {
	yok := []string{dil(en, "Hava durumuna şu an ulaşamıyorum.", "I can't reach the weather service right now.")}
	if t.hava == nil {
		return yok
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	h, err := t.hava.Getir(ctx)
	if err != nil { // internet yoksa bugün alınmış son tahmin de iş görür
		son, alindi, ok := t.hava.Son()
		if !ok || alindi.In(t.now().Location()).Format(time.DateOnly) != t.now().Format(time.DateOnly) {
			return yok
		}
		h = son
	}
	var ls []string
	g := h.Bugun
	if c.UV {
		ls = append(ls, fmt.Sprintf(dil(en, "Bugün UV en fazla %.0f (%s)", "UV today: up to %.0f (%s)"), math.Round(g.UV), uvSeviye(g.UV, en)), uvOneri(g.UV, en))
	}
	if c.Weather {
		ls = append(ls, fmt.Sprintf(dil(en, "%s şu an %s, %s (hissedilen %s)", "%s now %s, %s (feels like %s)"), t.hava.Yer, derece(h.Sicaklik), Durum(h.Kod, en), derece(h.Hissedilen)))
		s := fmt.Sprintf(dil(en, "Bugün en az %s, en çok %s", "Today between %s and %s"), derece(g.Az), derece(g.En))
		if g.Yagmur >= 20 {
			s += fmt.Sprintf(dil(en, ", yağmur ihtimali %%%d", ", %d%% chance of rain"), g.Yagmur)
		}
		if g.Yagmur >= 50 {
			s += dil(en, ". Şemsiye al ☔", ". Take an umbrella ☔")
		}
		ls = append(ls, s)
	}
	return ls
}

// SetKartHaber: bir kartın vakti gelince ya da bitince f çağrılır; cal, alarmı
// da çalsın, soz boş değilse o da okunsun demek.
func (t *Tools) SetKartHaber(f func(userID int64, cal bool, soz string)) { t.kartHaber = f }

// alarmPayi: netbook geç açıldıysa ya da kart saati geçtikten sonra eklendiyse
// alarm sonradan çalmasın.
const alarmPayi = 2 // dakika

// KartTick, vakti gelen ve biten kartları ekranlara haber verir.
func (t *Tools) KartTick(ctx context.Context) error {
	if t.kartHaber == nil {
		return nil
	}
	cs, err := t.st.EnabledCards(ctx)
	if err != nil {
		return err
	}
	now := t.now()
	acik := map[int64]int64{} // kart → kişi
	type duyuru struct {
		cal  bool
		ozet bool // özet de okunsun
	}
	haber := map[int64]duyuru{} // kişi → ne yapılsın
	for _, c := range cs {
		if !kartVakti(c, now) {
			continue
		}
		acik[c.ID] = c.UserID
		if _, vardi := t.kartAcik[c.ID]; !vardi {
			d, yeni := haber[c.UserID], dakika(now)-c.Start < alarmPayi
			d.cal = d.cal || c.Alarm && yeni
			d.ozet = d.ozet || c.Brief && yeni
			haber[c.UserID] = d
		}
	}
	rs, err := t.butunGunler(ctx, now)
	if err != nil {
		return err
	}
	for _, r := range rs {
		acik[-r.ID] = r.UserID
		if _, vardi := t.kartAcik[-r.ID]; !vardi {
			haber[r.UserID] = haber[r.UserID] // sessizce çıkar
		}
	}
	for id, kisi := range t.kartAcik {
		if _, duruyor := acik[id]; !duruyor {
			haber[kisi] = haber[kisi] // bitti: sadece tazelesin
		}
	}
	t.kartAcik = acik
	for kisi, d := range haber {
		soz := ""
		if d.ozet {
			soz = t.kartOzeti(ctx, kisi)
		}
		t.kartHaber(kisi, d.cal, soz)
	}
	return nil
}

// kartOzeti, özetli kart çıkarken okunacak sözdür. O gün sabah ilk dokunuşta
// özet bir daha kendiliğinden çıkmaz.
func (t *Tools) kartOzeti(ctx context.Context, userID int64) string {
	u, err := t.st.User(ctx, userID)
	if err == nil {
		_, err = t.st.BriefOnce(ctx, userID, t.now().Format(time.DateOnly))
	}
	var o Ozet
	if err == nil {
		o, err = t.Ozet(ctx, u)
	}
	if err != nil {
		log.Printf("karttaki özet okunamadı: %v", err)
	}
	return o.Soz
}
