package takvim

import (
	"sort"
	"time"
)

// OzelGun, takvimde kendiliğinden görünen bir gündür.
type OzelGun struct {
	Tarih string // "2027-03-09"
	TR    string
	EN    string
	Tatil bool // resmi tatil (arife ve 28 Ekim yarım gün)
}

// SonYil, dini günlerin bilindiği son yıldır (Diyanet'in listesi buraya kadar işlendi).
const SonYil = 2031

type sabit struct {
	ay, gun int
	tr, en  string
}

var resmi = []sabit{
	{1, 1, "Yılbaşı", "New Year's Day"},
	{4, 23, "Ulusal Egemenlik ve Çocuk Bayramı", "National Sovereignty and Children's Day"},
	{5, 1, "Emek ve Dayanışma Günü", "Labour Day"},
	{5, 19, "Atatürk'ü Anma, Gençlik ve Spor Bayramı", "Atatürk, Youth and Sports Day"},
	{7, 15, "Demokrasi ve Milli Birlik Günü", "Democracy and National Unity Day"},
	{8, 30, "Zafer Bayramı", "Victory Day"},
	{10, 28, "Cumhuriyet Bayramı (yarım gün)", "Republic Day (half day)"},
	{10, 29, "Cumhuriyet Bayramı", "Republic Day"},
}

// Bayramların ilk günleri. Kaynak: Diyanet'in dini günler listeleri
// (vakithesaplama.diyanet.gov.tr). Yeni yıl eklerken SonYil da büyür.
var (
	ramazanBayrami = []string{"2027-03-09", "2028-02-26", "2029-02-14", "2030-02-04", "2031-01-24"}
	kurbanBayrami  = []string{"2027-05-16", "2028-05-05", "2029-04-24", "2030-04-13", "2031-04-02"}
)

// Kandiller, geceye bağlanan günün tarihiyle yazılır.
var dini = []struct {
	tr, en   string
	tarihler []string
}{
	{"Ramazan başlangıcı", "Ramadan begins", []string{"2027-02-08", "2028-01-28", "2029-01-16", "2030-01-05", "2030-12-26", "2031-12-15"}},
	{"Kadir Gecesi", "Night of Power (Kadir)", []string{"2027-03-05", "2028-02-22", "2029-02-10", "2030-01-30", "2031-01-20"}},
	{"Mevlit Kandili", "Mevlit Kandili", []string{"2027-08-13", "2028-08-02", "2029-07-23", "2030-07-12", "2031-07-01"}},
	{"Regaip Kandili", "Regaip Kandili", []string{"2027-12-02", "2028-11-23", "2029-11-08", "2030-10-31", "2031-10-16"}},
	{"Miraç Kandili", "Miraç Kandili", []string{"2027-01-04", "2027-12-24", "2028-12-13", "2029-12-02", "2030-11-22", "2031-11-11"}},
	{"Berat Kandili", "Berat Kandili", []string{"2027-01-22", "2028-01-11", "2028-12-30", "2029-12-20", "2030-12-09", "2031-11-29"}},
}

const bicim = "2006-01-02"

var hepsi = func() []OzelGun {
	var out []OzelGun
	bayram := func(ilkler []string, gunSayisi int, tr, en string) {
		for _, s := range ilkler {
			ilk, err := time.Parse(bicim, s)
			if err != nil {
				panic(err)
			}
			out = append(out, OzelGun{ilk.AddDate(0, 0, -1).Format(bicim), tr + " arifesi (yarım gün)", en + " eve (half day)", true})
			for i := range gunSayisi {
				n := string(rune('1' + i))
				out = append(out, OzelGun{ilk.AddDate(0, 0, i).Format(bicim), tr + " " + n + ". gün", en + ", day " + n, true})
			}
		}
	}
	bayram(ramazanBayrami, 3, "Ramazan Bayramı", "Ramadan Feast")
	bayram(kurbanBayrami, 4, "Kurban Bayramı", "Sacrifice Feast")
	for _, d := range dini {
		for _, t := range d.tarihler {
			out = append(out, OzelGun{t, d.tr, d.en, false})
		}
	}
	return out
}()

// Arasi, ilk ile son (dahil) arasındaki özel günlerdir, tarih sırasıyla.
func Arasi(ilk, son time.Time) []OzelGun {
	a, b := ilk.Format(bicim), son.Format(bicim)
	var out []OzelGun
	ekle := func(g OzelGun) {
		if g.Tarih >= a && g.Tarih <= b {
			out = append(out, g)
		}
	}
	for y := ilk.Year(); y <= son.Year(); y++ {
		for _, r := range resmi {
			ekle(OzelGun{time.Date(y, time.Month(r.ay), r.gun, 0, 0, 0, 0, time.UTC).Format(bicim), r.tr, r.en, true})
		}
	}
	for _, g := range hepsi {
		ekle(g)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Tarih < out[j].Tarih })
	return out
}
