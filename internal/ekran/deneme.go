package ekran

import (
	"time"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/ekran/veri"
)

// DenemeSuresi, denemenin bütün sahneleri gösterdiği süredir.
const DenemeSuresi = 45 * time.Second

func ornekDurum(now time.Time) *Durum {
	return &Durum{
		Gorevler: []Gorev{{Baslik: "süt al", Bitti: true}, {Baslik: "Kiara ekranını seç", Bitti: false}, {Baslik: "kitabı geri ver", Bitti: false}, {Baslik: "bütün harfler: ĞÜŞİÖÇ ğüşıöç", Bitti: false}},
		Harcama:  .04, Butce: 3, Beyin: true, GitHub: true, Bakis: now.Unix(), Etab: true, Ipad: true,
		Isler: []Is{{Ad: "kiara #9", Durum: "onay bekliyor", Canli: false, Onem: true}, {Ad: "ders-notlari", Durum: "sakin", Canli: false, Onem: false}, {Ad: "kiara testleri", Durum: "çalışıyor", Canli: true, Onem: false}},
		Hava:  &Hava{Derece: 14, Metin: "güneşli", UV: 4},
	}
}

// Deneme, örnek verilerle sahneleri sırayla oynatır. Her karede çağrılır.
func Deneme(s *Sahne, basla time.Time) func() {
	adimlar := []struct {
		sn float64
		is func()
	}{
		{0, func() { s.Bagli(true); s.Al(Mesaj{Tur: veri.TurDurum, Durum: ornekDurum(basla)}) }},
		{14, func() { s.Al(Mesaj{Tur: veri.TurYuz, Mod: "dinliyor"}); s.soyle(`Efe: "süt almayı ekle"`, 6) }},
		{18, func() { s.Al(Mesaj{Tur: veri.TurYuz, Mod: "dusunuyor"}) }},
		{22, func() {
			s.Al(Mesaj{Tur: veri.TurYuz, Mod: "gosteriyor", Satirlar: []string{"süt listeye eklendi ✓"}, Sure: 5})
		}},
		{28, func() { s.Al(Mesaj{Tur: veri.TurBirlesti, Metin: "kiara #9"}) }},
		{40, func() { s.git(sahneGece) }},
	}
	return func() {
		for len(adimlar) > 0 && time.Since(basla).Seconds() >= adimlar[0].sn {
			adimlar[0].is()
			adimlar = adimlar[1:]
		}
	}
}
