package core

import (
	"context"
	"errors"
	"testing"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/store"
)

func TestAileMesaji(t *testing.T) {
	s, r, efe, deniz, now := setup(t)
	ctx := context.Background()
	if kime, err := s.SendMessage(ctx, efe, 0, "  yemek   hazır ", SourceScreen); err != nil || len(kime) != 1 || kime[0].ID != deniz.ID {
		t.Fatalf("herkes = kendisi hariç: %v %v", kime, err)
	}
	for _, e := range r.events {
		if e.Kind == EventMessageSent && e.Detail != "Efe aileye mesaj yolladı" {
			t.Fatalf("mesaj günlüğe sızdı: %q", e.Detail)
		}
	}
	if _, err := s.SendMessage(ctx, efe, efe.ID, "x", SourceScreen); !errors.Is(err, ErrBadPerson) {
		t.Fatalf("kendine: %v", err)
	}
	ms, err := s.Unread(ctx, deniz)
	if err != nil || len(ms) != 1 || ms[0].Text != "yemek hazır" || ms[0].FromName != "Efe" || ms[0].At != "21:00" {
		t.Fatalf("%+v %v", ms, err)
	}
	id := ms[0].ID
	if soz, _ := s.SpokenMessage(ctx, efe, id); soz != "" {
		t.Fatal("başkasının mesajı okunmamalı")
	}
	if soz, _ := s.SpokenMessage(ctx, deniz, id); soz != "Efe diyor ki: yemek hazır" {
		t.Fatalf("%q", soz)
	}
	if soz, _ := s.SpokenMessage(ctx, deniz, id); soz != "" {
		t.Fatal("iki kez okunmamalı")
	}
	if err := s.ReadMessage(ctx, efe, id); !errors.Is(err, ErrNotFound) {
		t.Fatalf("başkası görüldü yapamaz: %v", err)
	}
	if err := s.ReadMessage(ctx, deniz, id); err != nil {
		t.Fatal(err)
	}
	*now = now.AddDate(0, 0, 1)
	if ms, _ = s.Unread(ctx, deniz); len(ms) != 0 {
		t.Fatal("görülen mesaj yeniden çıkmamalı")
	}
	if ms, _ = s.Messages(ctx, efe); len(ms) != 1 || !ms[0].Read || ms[0].At != "20.12 21:00" {
		t.Fatalf("%+v", ms)
	}
}

func TestMesajCumlesi(t *testing.T) {
	s, _, efe, deniz, _ := setup(t)
	ctx := context.Background()
	feride, _ := s.st.AddUser(ctx, "Feride", "#ffc93d", "x")
	for cumle, bekle := range map[string]struct {
		to   int64
		text string
		ok   bool
	}{
		"Deniz'e yemek hazır de":               {deniz.ID, "yemek hazır", true},
		"denize yemek hazır diye mesaj at":     {deniz.ID, "yemek hazır", true},
		"Feride’ye mesaj: geç kalacağım":       {feride.ID, "geç kalacağım", true},
		"herkese sofraya gelin söyle.":         {0, "sofraya gelin", true},
		"Tell Deniz dinner is ready":           {deniz.ID, "dinner is ready", true},
		"tell Deniz that I'm late":             {deniz.ID, "I'm late", true},
		"tell everyone: dinner":                {0, "dinner", true},
		"tell me a joke":                       {0, "", false},
		"aile listesine süt ekle":              {0, "", false},
		"eve ekmek al de":                      {0, "", false},
		"Deniz'e doğum gününde ne alsam acaba": {0, "", false},
		"yarın Deniz'e hediye almayı hatırlat": {0, "", false},
	} {
		to, text, ok, err := s.ParseMessage(ctx, efe, cumle)
		if err != nil || ok != bekle.ok || ok && (to != bekle.to || text != bekle.text) {
			t.Errorf("%q: %d %q %v %v", cumle, to, text, ok, err)
		}
	}
}

func TestAliskanlik(t *testing.T) {
	s, _, efe, deniz, now := setup(t)
	ctx := context.Background()
	for i := 0; i < 2; i++ { // aynısı iki kez eklenmez
		if err := s.AddHabit(ctx, efe, "Su"); err != nil {
			t.Fatal(err)
		}
	}
	hs, _ := s.Habits(ctx, efe)
	if len(hs) != 1 || len(hs[0].Days) != 7 || hs[0].Days[6].Day != "2026-12-20" {
		t.Fatalf("%+v", hs)
	}
	id := hs[0].ID
	seri := func(bekle int) {
		t.Helper()
		if hs, _ := s.Habits(ctx, efe); hs[0].Streak != bekle {
			t.Fatalf("seri %d, beklenen %d", hs[0].Streak, bekle)
		}
	}
	for _, g := range []string{"2026-12-18", "2026-12-19", "2026-12-20"} {
		if err := s.SetHabitDay(ctx, efe, id, g, true); err != nil {
			t.Fatal(err)
		}
	}
	seri(3)
	*now = now.AddDate(0, 0, 1)
	seri(3) // bugün daha bitmedi
	*now = now.AddDate(0, 0, 1)
	seri(0) // bir gün atlandı
	if err := s.SetHabitDay(ctx, efe, id, "2026-12-21", true); err != nil {
		t.Fatal(err)
	}
	seri(4) // unutulan gün sonradan işaretlendi
	for _, g := range []string{"2026-12-23", "2026-12-15"} {
		if err := s.SetHabitDay(ctx, efe, id, g, true); !errors.Is(err, ErrOldDay) {
			t.Fatalf("%s: %v", g, err)
		}
	}
	if err := s.SetHabitDay(ctx, deniz, id, "2026-12-22", true); !errors.Is(err, ErrNotFound) {
		t.Fatalf("başkasınınki: %v", err)
	}
	if hs, _ := s.Habits(ctx, deniz); len(hs) != 0 {
		t.Fatal("alışkanlıklar kişiye özel")
	}
}

func TestEvIsiSirasi(t *testing.T) {
	s, _, efe, deniz, now := setup(t) // 20 Aralık 2026 pazar
	ctx := context.Background()
	if err := s.AddChore(ctx, efe, "Çöp", nil); !errors.Is(err, ErrNoPeople) {
		t.Fatal(err)
	}
	if err := s.AddChore(ctx, efe, "Çöp", []int64{deniz.ID, efe.ID}); err != nil {
		t.Fatal(err)
	}
	kimde := func(bekle, sonraki string) {
		t.Helper()
		cs, err := s.Chores(ctx)
		if err != nil || cs[0].Now != bekle || cs[0].Next != sonraki {
			t.Fatalf("%+v %v, beklenen %s", cs, err, bekle)
		}
	}
	kimde("Deniz", "Efe")
	*now = now.AddDate(0, 0, 1) // pazartesi
	kimde("Efe", "Deniz")
	*now = now.AddDate(0, 0, 6)
	kimde("Efe", "Deniz")
	*now = now.AddDate(0, 0, 1)
	kimde("Deniz", "Efe")
	cs, _ := s.Chores(ctx)
	if err := s.PassChore(ctx, cs[0].ID); err != nil {
		t.Fatal(err)
	}
	kimde("Efe", "Deniz")
	*now = now.AddDate(0, 0, 7)
	kimde("Deniz", "Efe")
}

func TestYemekMenusu(t *testing.T) {
	s, _, efe, deniz, _ := setup(t)
	ctx := context.Background()
	if err := s.SetMeal(ctx, efe, "2026-12-16", "Mercimek çorbası", []string{"Mercimek", " soğan ", "Soğan", ""}); err != nil {
		t.Fatal(err)
	}
	s.AddTask(ctx, deniz, store.ListShopping, "SOĞAN", SourceScreen)
	for i := 0; i < 2; i++ { // iki kez basılsa da bir kez eklenir
		if err := s.BuyMissing(ctx, efe, "Mercimek"); err != nil {
			t.Fatal(err)
		}
	}
	s.BuyMissing(ctx, efe, "soğan") // Deniz zaten yazmış
	if b, _ := s.Board(ctx, efe); len(b.Shopping) != 2 {
		t.Fatalf("%+v", b.Shopping)
	}
	w, err := s.MealWeek(ctx, deniz, "")
	if err != nil || len(w.Days) != 7 || w.Days[0].Day != "2026-12-14" {
		t.Fatalf("%+v %v", w, err)
	}
	if m := w.Days[2]; m.Name != "Mercimek çorbası" || len(m.Ingredients) != 2 || !m.Ingredients[0].Listed || !m.Ingredients[1].Listed {
		t.Fatalf("%+v", m)
	}
	if len(w.Ideas) != 1 || len(w.Ideas[0].Ingredients) != 2 {
		t.Fatalf("%+v", w.Ideas)
	}
	if err := s.SetMeal(ctx, efe, "2026-12-16", " ", nil); err != nil {
		t.Fatal(err)
	}
	if w, _ = s.MealWeek(ctx, efe, "2026-12-20"); w.Days[2].Name != "" {
		t.Fatal("silinmeliydi")
	}
}
