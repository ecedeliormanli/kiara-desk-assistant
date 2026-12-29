package takvim

import (
	"testing"
	"time"
)

func TestArasi(t *testing.T) {
	gun := func(s string) time.Time {
		v, err := time.Parse(bicim, s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	var got []string
	for _, g := range Arasi(gun("2027-05-01"), gun("2027-05-31")) {
		got = append(got, g.Tarih+" "+g.TR)
	}
	want := []string{
		"2027-05-01 Emek ve Dayanışma Günü",
		"2027-05-15 Kurban Bayramı arifesi (yarım gün)",
		"2027-05-16 Kurban Bayramı 1. gün", "2027-05-17 Kurban Bayramı 2. gün",
		"2027-05-18 Kurban Bayramı 3. gün",
		"2027-05-19 Atatürk'ü Anma, Gençlik ve Spor Bayramı", "2027-05-19 Kurban Bayramı 4. gün",
	}
	if len(got) != len(want) {
		t.Fatalf("%q", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("%d: %q, beklenen %q", i, got[i], want[i])
		}
	}
	// Ay takvimi yıl sınırını aşabilir.
	if g := Arasi(gun("2027-12-27"), gun("2028-02-06")); g[0].TR != "Yılbaşı" || g[len(g)-1].TR != "Ramazan başlangıcı" {
		t.Fatalf("%+v", g)
	}
}

// Dini günler her yıl 10-12 gün geri gelir; yanlış yazılmış bir tarih burada yakalanır.
func TestDiniGunlerinAraligi(t *testing.T) {
	bak := func(ad string, ts []string) {
		for i := 1; i < len(ts); i++ {
			a, e1 := time.Parse(bicim, ts[i-1])
			b, e2 := time.Parse(bicim, ts[i])
			if g := b.Sub(a).Hours() / 24; e1 != nil || e2 != nil || g < 350 || g > 358 {
				t.Errorf("%s: %s ile %s arası %.0f gün", ad, ts[i-1], ts[i], g)
			}
		}
		if y := ts[len(ts)-1][:4]; y != "2031" {
			t.Errorf("%s: son yıl %s, SonYil %d", ad, y, SonYil)
		}
	}
	bak("Ramazan Bayramı", ramazanBayrami)
	bak("Kurban Bayramı", kurbanBayrami)
	for _, d := range dini {
		bak(d.tr, d.tarihler)
	}
}
