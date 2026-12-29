package araclar

import (
	"context"
	"fmt"
	"log"
	"math"
	"regexp"
	"strings"
	"time"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/store"
)

// Ozet, günün özetidir: selam, hava, açık görevler, yeni mail sayısı. Yapay
// zeka kullanmaz. Kartta görev adları da yazar; sesli hali sadece sayıları
// söyler (hem kısa kalsın hem odadaki herkes duymasın).
type Ozet struct {
	Baslik   string
	Satirlar []string
	Soz      string
}

// Sabah özeti, kişi o saatlerde ekrana ilk dokununca günde bir kez kendiliğinden çıkar.
const (
	sabahBasla = 5
	sabahBitir = 12
	havaBekle  = 8 * time.Second // hava gelmezse özet onsuz çıkar
)

// "mailimi özetle" gibi sözler buraya düşmesin: sadece günün özeti ve tek başına "günaydın".
var ozetRe = regexp.MustCompile(`\b(?:sabah|gun|gunun|gunluk|bugunun) ozet\w*|^ozet[ .!?]*$|\b(?:morning|daily|day'?s) (?:summary|brief\w*)\b|^(?:gunaydin|good morning)(?: [\p{L}]+)?[ .!]*$`)

// SetMail, kişinin son bir günde gelen okunmamış mail sayısını veren
// fonksiyonu bağlar. bagli=false: mail hesabı yok ya da bakılamadı.
func (t *Tools) SetMail(f func(userID int64) (yeni int, cok, bagli bool)) { t.mail = f }

func (t *Tools) Ozet(ctx context.Context, u store.User) (Ozet, error) {
	en, now := u.English(), t.now()
	selam := dil(en, "Günaydın", "Good morning")
	simge := "☀️ "
	switch h := now.Hour(); {
	case h >= 18 || h < sabahBasla:
		selam, simge = dil(en, "İyi akşamlar", "Good evening"), "🌙 "
	case h >= sabahBitir:
		selam = dil(en, "İyi günler", "Good afternoon")
	}
	o := Ozet{Baslik: simge + selam + " " + u.Name + "!"}
	soz := []string{selam + " " + u.Name + "."}

	if h := t.ozetHavasi(ctx); h != nil {
		durum := Durum(h.Kod, en)
		o.Satirlar = append(o.Satirlar, fmt.Sprintf(dil(en, "%s %s, %s, bugün %s/%s", "%s %s, %s, today %s/%s"),
			t.hava.Yer, derece(h.Sicaklik), durum, derece(h.Bugun.Az), derece(h.Bugun.En)))
		soz = append(soz, fmt.Sprintf(dil(en, "Hava %.0f derece, %s.", "It's %.0f degrees and %s."), math.Round(h.Sicaklik), durum))
		if h.Bugun.Yagmur >= 50 {
			tavsiye := dil(en, "Şemsiyeni al.", "Take an umbrella.")
			o.Satirlar = append(o.Satirlar, fmt.Sprintf(dil(en, "%s Yağmur ihtimali %%%d", "%s %d%% chance of rain"), tavsiye, h.Bugun.Yagmur))
			soz = append(soz, tavsiye)
		} else if h.Bugun.UV >= 2.5 {
			tavsiye := dil(en, "Güneş kremini unutma.", "Don't forget sunscreen.")
			o.Satirlar = append(o.Satirlar, fmt.Sprintf("%s UV %.0f", tavsiye, math.Round(h.Bugun.UV)))
			soz = append(soz, tavsiye)
		}
	}

	ts, err := t.st.VisibleTasks(ctx, u.ID, math.MaxInt64) // sadece bitmemişler
	if err != nil {
		return o, err
	}
	var benim, aile []string
	for _, g := range ts {
		switch g.List {
		case store.ListPersonal:
			benim = append(benim, g.Title)
		case store.ListFamily:
			aile = append(aile, g.Title)
		}
	}
	gorev := dil(en, "Bugün görevin yok", "You have no tasks today")
	if n := len(benim); n > 0 {
		gorev = fmt.Sprintf(dil(en, "Bugün %d görevin var", "You have %d %s today"), dilArg(en, n, "task")...)
	}
	o.Satirlar = append(o.Satirlar, adlariyla(gorev, benim))
	soz = append(soz, gorev+".")
	if n := len(aile); n > 0 {
		s := fmt.Sprintf(dil(en, "Aile listesinde %d görev var", "The family list has %d %s"), dilArg(en, n, "task")...)
		o.Satirlar = append(o.Satirlar, adlariyla(s, aile))
		soz = append(soz, s+".")
	}

	if t.mail != nil {
		if n, cok, bagli := t.mail(u.ID); bagli {
			s := dil(en, "Yeni mailin yok", "You have no new mail")
			switch {
			case cok:
				s = fmt.Sprintf(dil(en, "%d'den fazla yeni mailin var", "You have more than %d new emails"), n)
			case n > 0:
				s = fmt.Sprintf(dil(en, "%d yeni mailin var", "You have %d new %s"), dilArg(en, n, "email")...)
			}
			o.Satirlar = append(o.Satirlar, s)
			soz = append(soz, s+".")
		}
	}
	o.Soz = strings.Join(soz, " ")
	return o, nil
}

// dilArg: İngilizcede sayıdan sonra çoğul eki gerekir, Türkçede gerekmez.
func dilArg(en bool, n int, ad string) []any {
	if en {
		return []any{n, cogul(n, ad)}
	}
	return []any{n}
}

func adlariyla(s string, adlar []string) string {
	if len(adlar) == 0 {
		return s
	}
	return s + ": " + strings.Join(adlar, ", ")
}

// ozetHavasi, taze havayı bekler; gelmezse 3 saatten yeni olan son tahminle yetinir.
func (t *Tools) ozetHavasi(ctx context.Context) *Tahmin {
	if t.hava == nil {
		return nil
	}
	c, cancel := context.WithTimeout(ctx, havaBekle)
	defer cancel()
	h, err := t.hava.Getir(c)
	if err == nil {
		return h
	}
	log.Printf("özet için hava alınamadı: %v", err)
	if h, alindi, ok := t.hava.Son(); ok && t.now().Sub(alindi) < 3*time.Hour {
		return h
	}
	return nil
}

// SabahOzeti, kişiye bugün daha gösterilmediyse özeti döner ve gösterildi diye
// yazar. Sabah değilse ya da bugün gösterildiyse ok=false.
func (t *Tools) SabahOzeti(ctx context.Context, u store.User) (o Ozet, ok bool, err error) {
	now := t.now()
	if h := now.Hour(); h < sabahBasla || h >= sabahBitir {
		return o, false, nil
	}
	if ok, err = t.st.BriefOnce(ctx, u.ID, now.Format("2006-01-02")); !ok || err != nil {
		return o, false, err
	}
	o, err = t.Ozet(ctx, u)
	return o, err == nil, err
}
