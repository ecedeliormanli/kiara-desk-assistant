package ekran

import (
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/ekran/veri"
)

type sayac struct{ n int }

func (s *sayac) Cell(int, int, *[cellW * cellH]uint32) { s.n++ }

func yeni(ayar Ayar) (*Sahne, time.Time) {
	now := time.Date(2026, 12, 25, 21, 30, 0, 0, time.UTC)
	olc := func(time.Time) Sistem {
		return Sistem{CPU: .2, RAMUsed: 311, RAMTotal: 992, Net: 12e3, Signal: -61, DiskUsed: 9.1, DiskAll: 149}
	}
	return NewSahne(NewCanvas(), ayar, olc, now), now
}

// oyna, sahneyi sn saniye ilerletir.
func oyna(s *Sahne, now *time.Time, sn float64) {
	for i := 0; i < int(sn*20); i++ {
		*now = now.Add(50 * time.Millisecond)
		s.Ciz(*now, 50*time.Millisecond)
	}
}

// resim, Surface'in resim halidir: kareleri PNG olarak görmek için.
type resim struct{ *image.RGBA }

func (p resim) Cell(col, row int, px *[cellW * cellH]uint32) {
	for i, v := range px {
		p.SetRGBA(col*cellW+i%cellW, row*cellH+i/cellW, color.RGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 255})
	}
}

// kaydet, KIARA_EKRAN_PNG klasörü verilmişse kareyi resim olarak yazar.
func kaydet(t *testing.T, s *Sahne, ad string) {
	dir := os.Getenv("KIARA_EKRAN_PNG")
	if dir == "" {
		return
	}
	p := resim{image.NewRGBA(image.Rect(0, 0, PixelW, PixelH))}
	s.c.Redraw()
	s.c.Flush(p)
	f, err := os.Create(filepath.Join(dir, ad+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	png.Encode(f, p)
}

func TestSahneler(t *testing.T) {
	s, now := yeni(Ayar{})
	s.Bagli(true)
	s.Al(Mesaj{Tur: veri.TurDurum, Durum: ornekDurum(now)})
	oyna(s, &now, 4)
	if s.mode != sahneAcilis {
		t.Fatal("açılış erken bitti")
	}
	kaydet(t, s, "acilis")
	oyna(s, &now, 20)
	if s.mode != sahneBos {
		t.Fatal("açılıştan sonra boşta olmalı")
	}
	kaydet(t, s, "bos")
	s.Al(Mesaj{Tur: veri.TurYuz, Mod: "dusunuyor"})
	oyna(s, &now, 3)
	kaydet(t, s, "dusunuyor")
	if s.mode != sahneKonus || s.hal != "dusunuyor" {
		t.Fatal("düşünme sahnesi açılmadı")
	}
	s.Al(Mesaj{Tur: veri.TurYuz, Mod: "gosteriyor", Satirlar: []string{"süt eklendi ✓"}, Sure: 20})
	oyna(s, &now, 3)
	kaydet(t, s, "cevap")
	oyna(s, &now, 12)
	if s.mode != sahneBos {
		t.Fatal("cevaptan sonra boşa dönmeli")
	}
	s.Al(Mesaj{Tur: veri.TurBirlesti, Metin: "kiara #9"})
	oyna(s, &now, 2)
	kaydet(t, s, "olay")
	if s.mode != sahneOlay {
		t.Fatal("kutlama açılmadı")
	}
	oyna(s, &now, 5)
	if s.mode != sahneBos {
		t.Fatal("kutlamadan sonra boşa dönmeli")
	}
}

func TestDusunurkenTakilmaz(t *testing.T) {
	s, now := yeni(Ayar{})
	oyna(s, &now, 6)
	s.Al(Mesaj{Tur: veri.TurYuz, Mod: "dusunuyor"})
	oyna(s, &now, dusunmeMax+1)
	if s.mode != sahneBos {
		t.Fatal("cevap gelmeyince boşa dönmeli")
	}
}

func TestGece(t *testing.T) {
	s, now := yeni(Ayar{GeceBas: 21, GeceBit: 8, GeceSessiz: 10 * time.Second})
	oyna(s, &now, 9)
	if s.mode != sahneBos {
		t.Fatal("sessizlik dolmadan uyumamalı")
	}
	oyna(s, &now, 3)
	if s.mode != sahneGece {
		t.Fatal("gece uyumalı")
	}
	kaydet(t, s, "gece")
	s.Al(Mesaj{Tur: veri.TurOlay, Metin: "Cem, aile listesine ekledi"})
	if s.mode != sahneBos {
		t.Fatal("olay olunca uyanmalı")
	}
}

func TestSadeceDegisenlerYazilir(t *testing.T) {
	c := NewCanvas()
	var n sayac
	c.Put(3, 3, "merhaba", 5)
	c.Flush(&n)
	if n.n != W*H {
		t.Fatalf("ilk çizim her şeyi yazmalı: %d", n.n)
	}
	n.n = 0
	c.Clear()
	c.Put(3, 3, "merhabA", 5)
	c.Flush(&n)
	if n.n != 1 {
		t.Fatalf("sadece değişen harf yazılmalı: %d", n.n)
	}
}

func TestTasanVeriCokmez(t *testing.T) {
	s, now := yeni(Ayar{})
	uzun := "çok çok uzun bir görev başlığı 🎉 ki kutuya sığmasın diye yazıldı, bir satır daha uzun olsun"
	d := ornekDurum(now)
	for range 12 {
		d.Gorevler = append(d.Gorevler, Gorev{Baslik: uzun})
		d.Isler = append(d.Isler, Is{Ad: uzun, Durum: uzun, Canli: true})
	}
	d.Isler = d.Isler[3:]
	d.Harcama, d.Butce, d.Hava.UV = 9, 0, 14
	s.Al(Mesaj{Tur: veri.TurDurum, Durum: d})
	for range 60 {
		s.Al(Mesaj{Tur: veri.TurOlay, Metin: uzun})
	}
	oyna(s, &now, 15)
	kaydet(t, s, "tasan")
	s.Al(Mesaj{Tur: veri.TurBirlesti, Metin: uzun})
	oyna(s, &now, 2)
	s2, now2 := yeni(Ayar{}) // sunucu hiç bağlanmadan
	oyna(s2, &now2, 12)
	kaydet(t, s2, "baglantisiz")
}

func BenchmarkKare(b *testing.B) {
	s, now := yeni(Ayar{})
	s.Al(Mesaj{Tur: veri.TurDurum, Durum: ornekDurum(now)})
	oyna(s, &now, 8)
	p := &sayac{}
	b.ReportAllocs()
	for b.Loop() {
		now = now.Add(50 * time.Millisecond)
		s.Ciz(now, 50*time.Millisecond)
		s.c.Flush(p)
	}
	b.ReportMetric(float64(p.n)/float64(b.N), "kare-hucre/op")
}

func logda(s *Sahne, metin string) int {
	n := 0
	for _, l := range append(append([]satir{}, s.log...), s.sira...) {
		if strings.Contains(string(l.metin), metin) {
			n++
		}
	}
	return n
}

func TestKlavye(t *testing.T) {
	s, now := yeni(Ayar{})
	var giden []Istek
	s.Klavye(func(i Istek) { giden = append(giden, i) })
	oyna(s, &now, 6)
	s.Tuslar([]byte("sütü ekleX"))
	s.Tuslar([]byte{0x7f})      // son harfi sil
	s.Tuslar([]byte("\x1b[A"))  // yukarı ok: yok say
	s.Tuslar([]byte("\x1b[[A")) // F1: yok say
	s.Tuslar([]byte(" ş")[:2])  // iki baytlık harf iki karede gelsin
	s.Tuslar([]byte("ş")[1:])
	oyna(s, &now, .4)
	kaydet(t, s, "yaziyor")
	if got := string(s.y.metin); got != "sütü ekle ş" {
		t.Fatalf("yazı yanlış: %q", got)
	}
	s.Tuslar([]byte("\n"))
	if len(giden) != 1 || giden[0].Mesaj != "sütü ekle ş" || len(s.y.metin) != 0 {
		t.Fatalf("gitmedi: %+v", giden)
	}
	// Cevap beklerken Enter yeni istek yollamaz, yazı da kaybolmaz.
	s.Tuslar([]byte("iki\n"))
	if len(giden) != 1 || string(s.y.metin) != "iki" {
		t.Fatal("cevap beklerken gönderilmemeli")
	}
	s.Tuslar([]byte{0x1b})
	if len(s.y.metin) != 0 {
		t.Fatal("Esc silmeli")
	}
	// Aynı cevap hem yüz kartı hem yanıt olarak gelir: bir kez yazılmalı.
	s.Al(Mesaj{Tur: veri.TurYuz, Mod: "gosteriyor", Satirlar: []string{"Eklendi, afiyet olsun"}, Sure: 20})
	c := Cevap{Metin: "Eklendi, afiyet olsun"}
	s.Cevapla(c)
	if n := logda(s, "afiyet"); n != 1 {
		t.Fatalf("cevap 1 kez yazılmalı: %d", n)
	}
	s.Al(Mesaj{Tur: veri.TurYuz, Mod: "gosteriyor", Satirlar: []string{"Eklendi, afiyet olsun"}, Sure: 20})
	if n := logda(s, "afiyet"); n != 1 {
		t.Fatalf("geç gelen kart da ikinci kez yazılmamalı: %d", n)
	}
}

func TestKlavyeSilmeOnayi(t *testing.T) {
	s, now := yeni(Ayar{})
	var giden []Istek
	s.Klavye(func(i Istek) { giden = append(giden, i) })
	oyna(s, &now, 6)
	var c Cevap
	if err := json.Unmarshal([]byte(`{"cevap":"Silmemi onaylar mısın?","onay":{"id":7,"baslik":"süt al"}}`), &c); err != nil {
		t.Fatal(err)
	}
	s.Cevapla(c)
	oyna(s, &now, 2)
	kaydet(t, s, "onay")
	s.Tuslar([]byte("x\n")) // başka tuş onay sayılmaz
	if len(giden) != 0 {
		t.Fatal("sadece E ya da H cevap olmalı")
	}
	s.Tuslar([]byte("e"))
	if len(giden) != 1 || !giden[0].Onay || !giden[0].Evet || giden[0].ID != 7 {
		t.Fatalf("%+v", giden)
	}
	s.Cevapla(c)
	s.Tuslar([]byte{0x1b})
	if len(giden) != 2 || giden[1].Evet {
		t.Fatal("Esc hayır demek olmalı")
	}
}

func TestIngilizce(t *testing.T) {
	s, now := yeni(Ayar{})
	s.Klavye(func(Istek) {})
	d := ornekDurum(now)
	d.Dil = veri.EN
	d.Isler = d.Isler[:0]
	d.Gorevler = d.Gorevler[:0]
	d.Hava.Metin = "partly cloudy"
	s.Haber(Haber{Bagli: true, Mesaj: &Mesaj{Tur: veri.TurDurum, Durum: d}})
	oyna(s, &now, 4)
	kaydet(t, s, "acilis-en")
	oyna(s, &now, 40)
	s.Tuslar([]byte("hi"))
	oyna(s, &now, .2)
	kaydet(t, s, "bos-en")
	// Görünen hiçbir yazıda Türkçe harf kalmamalı.
	for _, l := range s.log[1:] {
		if strings.ContainsAny(string(l.metin), "ğüşıöçĞÜŞİÖÇ") {
			t.Errorf("Türkçe kalmış: %q", string(l.metin))
		}
	}
	for i, k := range s.c.cur {
		for _, r := range "ğüşıöçĞÜŞİÖÇ" {
			if k.glyph == glyphOf[r] {
				t.Fatalf("Türkçe harf %c kalmış: satır %d, sütun %d", r, i/W, i%W)
			}
		}
	}
}

// Ekran, sahibinin seçtiği renge geçer; varsayılan "Şeker" pembesidir.
func TestSahibininRengi(t *testing.T) {
	s, now := yeni(Ayar{})
	if s.c.palette[5] != 0xff70b5 {
		t.Fatalf("varsayılan %06x", s.c.palette[5])
	}
	d := ornekDurum(now)
	d.Renk = "#35c8ff"
	s.Al(Mesaj{Tur: veri.TurDurum, Durum: d})
	if s.c.palette[5] != 0x35c8ff || s.c.lut[5][15] != 0x35c8ff || s.c.palette[7] == 0x8fe8ff {
		t.Fatalf("mavi olmalı: %06x", s.c.palette)
	}
	d.Renk = "" // eski sunucu ya da bozuk renk: olduğu gibi kalır
	s.Al(Mesaj{Tur: veri.TurDurum, Durum: d})
	if s.c.palette[5] != 0x35c8ff {
		t.Fatal("renk kaybolmamalı")
	}
}
