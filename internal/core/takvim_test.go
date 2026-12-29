package core

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/store"
)

func TestTakvim(t *testing.T) {
	st, err := store.Open(t.TempDir() + "/k.db")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := t.Context()
	efe, _ := st.AddUser(ctx, "Efe", "#ff70b5", "x")
	cem, _ := st.AddUser(ctx, "Cem", "#00c234", "x")
	s := New(st, nil)
	now := time.Date(2027, 3, 8, 12, 0, 0, 0, time.FixedZone("TRT", 3*3600))
	s.SetClock(func() time.Time { return now })
	aile, _ := st.AddPhoto(ctx, store.Photo{OwnerID: efe.ID, Shared: true})
	gizli, _ := st.AddPhoto(ctx, store.Photo{OwnerID: efe.ID})

	for _, c := range []struct {
		in  CalAdd
		err error
	}{
		{CalAdd{Kind: CalReminder, Day: "2027-03-09", Hour: "09:30", Text: " kurabiye "}, nil},
		{CalAdd{Kind: CalNote, Day: "2027-03-10", Text: "şeker al"}, nil},
		{CalAdd{Kind: CalNote, Text: "günsüz"}, nil},
		{CalAdd{Kind: CalBirthday, Day: "2028-02-29", Text: "cem", Year: 2012, PhotoID: aile.ID}, nil},
		{CalAdd{Kind: CalBirthday, Day: "2027-03-09", Text: "Dede"}, nil},
		{CalAdd{Kind: CalReminder, Day: "2027-03-08", Hour: "11:59", Text: "x"}, ErrPast},
		{CalAdd{Kind: CalReminder, Day: "2028-06-01", Hour: "11:59", Text: "x"}, ErrTooFar},
		{CalAdd{Kind: CalReminder, Day: "2027-03-09", Hour: "", Text: "x"}, ErrBadHour},
		{CalAdd{Kind: CalReminder, Day: "2027-03-07", AllDay: true, Text: "x"}, ErrPastDay},
		{CalAdd{Kind: CalNote, Day: "9 Mart", Text: "x"}, ErrBadDay},
		{CalAdd{Kind: CalNote, Day: "2027-03-09", Text: "  "}, ErrEmptyText},
		{CalAdd{Kind: CalHoliday, Day: "2027-03-09", Text: "x"}, ErrBadKind},
		{CalAdd{Kind: CalBirthday, Day: "2027-03-09", Text: "x", Year: 2030}, ErrBadYear},
		{CalAdd{Kind: CalBirthday, Day: "2027-03-09", Text: "x", PhotoID: gizli.ID}, ErrBadPicture},
	} {
		if err := s.AddToCalendar(ctx, efe, c.in); !errors.Is(err, c.err) {
			t.Errorf("%+v: %v, beklenen %v", c.in, err, c.err)
		}
	}

	yazilar := func(u store.User) (out []string) {
		c, err := s.Calendar(ctx, u, "2027-02-28", "2027-03-10")
		if err != nil || c.Today != "2027-03-08" {
			t.Fatalf("%+v %v", c, err)
		}
		for _, i := range append(c.Items, c.Notes...) {
			out = append(out, i.Day+" "+i.Hour+" "+i.Text)
		}
		return out
	}
	want := []string{"2027-02-28  cem", "2027-03-05  Kadir Gecesi", "2027-03-08  Ramazan Bayramı arifesi (yarım gün)",
		"2027-03-09  Ramazan Bayramı 1. gün", "2027-03-09  Dede", "2027-03-09 09:30 kurabiye",
		"2027-03-10  Ramazan Bayramı 2. gün", "2027-03-10  şeker al", "  günsüz"}
	got := yazilar(efe)
	if len(got) != len(want) {
		t.Fatalf("%q", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%d: %q, beklenen %q", i, got[i], want[i])
		}
	}
	// Efe'nin hatırlatması ve notları Cem'de görünmez, Cem silemez.
	if n := yazilar(cem); len(n) != 6 {
		t.Fatalf("Cem: %q", n)
	}
	if err := s.RemoveFromCalendar(ctx, cem, CalReminder, 1); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}

	// Kutlama: 29 Şubat, artık olmayan yılda 28'inde, kişiye yılda bir kez, fotoğrafıyla.
	now = time.Date(2027, 2, 28, 8, 0, 0, 0, now.Location())
	g, err := s.Greetings(ctx, cem)
	if err != nil || len(g) != 1 || g[0].Title != "🎂 İyi ki doğdun cem!" || g[0].PhotoID != aile.ID || g[0].Lines[1] != "Bugün 15 yaşında." {
		t.Fatalf("%+v %v", g, err)
	}
	if g, _ := s.Greetings(ctx, cem); len(g) != 0 {
		t.Fatalf("ikinci kez: %+v", g)
	}
	// Fotoğraf aileye kapatılırsa kartta da görünmez.
	st.SharePhoto(ctx, efe.ID, aile.ID, false)
	if g, _ := s.Greetings(ctx, efe); len(g) != 1 || g[0].Title != "🎂 cem" || g[0].PhotoID != 0 {
		t.Fatalf("%+v", g)
	}
	now = now.AddDate(0, 0, 1)
	if g, _ := s.Greetings(ctx, efe); len(g) != 0 {
		t.Fatalf("ertesi gün: %+v", g)
	}
}

func TestNotebook(t *testing.T) {
	st, err := store.Open(t.TempDir() + "/k.db")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := t.Context()
	efe, _ := st.AddUser(ctx, "Efe", "#ff70b5", "x")
	cem, _ := st.AddUser(ctx, "Cem", "#00c234", "x")
	s := New(st, nil)
	now := time.Date(2027, 3, 31, 12, 0, 0, 0, time.FixedZone("TRT", 3*3600))
	s.SetClock(func() time.Time { return now })
	for _, in := range []CalAdd{
		{Kind: CalReminder, Day: "2027-04-01", Hour: "12:00", Text: "yarın"},
		{Kind: CalReminder, Day: "2027-03-31", Hour: "12:01", Text: "iki\nsatır"},
		{Kind: CalReminder, Day: "2027-03-31", AllDay: true, Text: "bütün gün"}, // gün başlamış olsa da olur
		{Kind: CalReminder, Day: "2027-04-05", Hour: "08:00", Text: "takvimden"},
		{Kind: CalNote, Text: "günsüz"},
		{Kind: CalNote, Day: "2027-01-02", Text: "eski günlü"},
	} {
		if err := s.AddToCalendar(ctx, efe, in); err != nil {
			t.Fatalf("%+v: %v", in, err)
		}
	}
	if err := s.AddToCalendar(ctx, efe, CalAdd{Kind: CalReminder, Day: "2027-04-01", Text: "x"}); !errors.Is(err, ErrBadHour) {
		t.Errorf("saatsiz hatırlatma: %v", err)
	}
	if err := s.AddToCalendar(ctx, efe, CalAdd{Kind: CalReminder, Hour: "13:00", Text: "x"}); !errors.Is(err, ErrBadDay) {
		t.Errorf("günsüz hatırlatma: %v", err)
	}
	if err := s.AddToCalendar(ctx, efe, CalAdd{Kind: CalBirthday, Text: "x"}); !errors.Is(err, ErrBadDay) {
		t.Errorf("günsüz doğum günü: %v", err)
	}
	nb, err := s.Notebook(ctx, efe)
	if err != nil || nb.Today != "2027-03-31" || nb.Tomorrow != "2027-04-01" || nb.Hour != "12:00" {
		t.Fatalf("%+v %v", nb, err)
	}
	var got []string
	for _, i := range append(nb.Reminders, nb.Notes...) {
		got = append(got, i.Day+" "+i.Hour+" "+i.Text)
	}
	want := []string{"2027-03-31  bütün gün", "2027-03-31 12:01 iki satır", "2027-04-01 12:00 yarın", "2027-04-05 08:00 takvimden", "  günsüz", "2027-01-02  eski günlü"}
	if !slices.Equal(got, want) {
		t.Errorf("%q, beklenen %q", got, want)
	}
	// Çalmış hatırlatma takvimde durur, oradan silinebilir; başkası silemez.
	calan := nb.Reminders[1].ID
	st.MarkFired(ctx, calan, now.Unix())
	if err := s.RemoveFromCalendar(ctx, cem, CalReminder, calan); !errors.Is(err, ErrNotFound) {
		t.Errorf("Cem sildi: %v", err)
	}
	if err := s.RemoveFromCalendar(ctx, efe, CalReminder, calan); err != nil {
		t.Errorf("çalmış hatırlatma silinemedi: %v", err)
	}
	c, err := s.Calendar(ctx, efe, "2027-03-31", "2027-03-31")
	if err != nil || len(c.Items) != 1 || !c.Items[0].AllDay || c.Items[0].Hour != "" {
		t.Errorf("silince: %+v %v", c.Items, err)
	}
	if n, err := s.Notebook(ctx, cem); err != nil || len(n.Reminders)+len(n.Notes) != 0 {
		t.Errorf("Cem: %+v %v", n, err)
	}
}
