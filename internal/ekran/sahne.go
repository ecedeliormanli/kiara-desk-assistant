package ekran

import (
	"fmt"
	"math"
	"math/rand"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/ekran/veri"
	"github.com/ecedeliormanli/kiara-desk-assistant/internal/takvim"
)

// Ekranın sahneleri.
const (
	sahneAcilis = iota
	sahneBos
	sahneKonus
	sahneOlay
	sahneGece
)

const (
	adimSn     = .05 // yazı ve ışıklar saniyede 20 adım ilerler
	olcumSn    = .25 // sistem ölçümü aralığı
	olaySn     = 5   // kutlama süresi
	acilisSn   = 5
	dusunmeMax = 70 // cevap hiç gelmezse bu kadar sonra boşa dön
	logRows    = 10
	logWidth   = 65
)

// Ayar, sahnenin davranışıdır.
type Ayar struct {
	GeceBas, GeceBit int           // saat; eşitse gece modu yok
	GeceSessiz       time.Duration // gece modu için bu kadar olaysız geçmeli
	Baslik           string        // sağ üstteki "ANA SİSTEM" yerine
}

type satir struct {
	saat   string
	metin  []rune
	n      int // yazılmış harf
	renk   uint8
	yazili string
}

// Sahne, ekrandaki her şeyi zamana göre çizer.
type Sahne struct {
	c    *Canvas
	ayar Ayar
	kure *kure

	now     time.Time
	t       float64 // sahnenin saati, saniye
	t0      float64 // bu sahne ne zaman başladı
	mode    int
	energy  float64
	spin    float64
	adimlar float64

	// konuşma: Kiara'nın o anki hali
	hal     string // dinliyor, dusunuyor, mutlu
	halT    float64
	halBit  float64 // bu saatte boşa döner
	olay    string  // kutlama metni
	flash   float64
	hareket time.Time // son olay

	d     *Durum
	en    bool // yazılar İngilizce (ekranın sahibinin dil ayarı)
	bagli bool

	sis           Sistem
	olc           func(time.Time) Sistem
	sonOlc        float64
	cpu, ram, net [64]float64

	log    []satir
	sira   []satir
	sonraL float64
	bilgi  int

	y yazma
}

// Klavye, yazılan mesajların nereye gideceğini söyler.
func (s *Sahne) Klavye(yolla func(Istek)) { s.y.Yolla = yolla }

func NewSahne(c *Canvas, ayar Ayar, olc func(time.Time) Sistem, now time.Time) *Sahne {
	return &Sahne{c: c, ayar: ayar, kure: newKure(), now: now, hareket: now, olc: olc, energy: .25, sonOlc: -1}
}

// l, yazının ekranın dilindeki halidir.
func (s *Sahne) l(tr, en string) string {
	if s.en {
		return en
	}
	return tr
}

func (s *Sahne) yuzde(v float64) string {
	return fmt.Sprintf(s.l("%%%d", "%d%%"), int(v*100+.5))
}

func (s *Sahne) git(mode int) { s.mode, s.t0 = mode, s.t }

// temiz, çizemediğimiz işaretleri (emoji gibi) ve fazla boşlukları atar.
func temiz(t string) string {
	t = strings.Map(func(r rune) rune {
		if r < ' ' {
			return ' '
		}
		if int(r) >= len(glyphOf) || r > ' ' && glyphOf[r] == 0 {
			return -1
		}
		return r
	}, t)
	return strings.Join(strings.Fields(t), " ")
}

// bol, uzun cümleyi akışa sığacak satırlara böler.
func bol(t string, n int) []string {
	var out []string
	cur := ""
	for _, w := range strings.Fields(temiz(t)) {
		if cur != "" && utf8.RuneCountInString(cur)+1+utf8.RuneCountInString(w) > n {
			out = append(out, cur)
			cur = ""
		}
		if cur != "" {
			cur += " "
		}
		cur += w
	}
	if cur != "" {
		out = append(out, cur)
	}
	return out
}

func (s *Sahne) soyle(metin string, renk uint8) {
	r := []rune(temiz(metin))
	if len(r) == 0 {
		return
	}
	if len(r) > logWidth {
		r = append(r[:logWidth-1:logWidth-1], '…')
	}
	if len(s.sira) < 40 {
		s.sira = append(s.sira, satir{metin: r, renk: renk})
	}
}

// Uyan, gece modundan çıkarır (bir tuşa basıldı ya da bir şey oldu).
func (s *Sahne) Uyan() {
	s.hareket = s.now
	if s.mode == sahneGece {
		s.git(sahneBos)
	}
}

// Bagli, Kiara sunucusuyla bağlantının durumudur.
func (s *Sahne) Bagli(ok bool) {
	if ok != s.bagli {
		s.bagli = ok
		if ok {
			s.soyle(s.l("beyne bağlandım", "connected to my brain"), 4)
		} else {
			s.soyle(s.l("beyinle bağlantı koptu, yeniden deniyorum", "lost my brain, trying again"), 7)
		}
	}
}

// Haber, bağlantıdan geleni işler.
func (s *Sahne) Haber(h Haber) {
	s.Bagli(h.Bagli)
	if h.Mesaj != nil {
		s.Al(*h.Mesaj)
	}
}

// Al, sunucudan gelen bir mesajı işler.
func (s *Sahne) Al(m Mesaj) {
	switch m.Tur {
	case veri.TurDurum:
		if m.Durum != nil {
			s.d, s.en = m.Durum, m.Durum.Dil == veri.EN
			if n, err := strconv.ParseUint(strings.TrimPrefix(s.d.Renk, "#"), 16, 24); err == nil {
				s.c.SetRenk(uint32(n))
			}
			for i := range s.d.Gorevler {
				s.d.Gorevler[i].Baslik = temiz(s.d.Gorevler[i].Baslik)
			}
		}
	case veri.TurOlay:
		s.Uyan()
		s.soyle(m.Metin, 5)
	case veri.TurYuz:
		s.yuz(m)
	case veri.TurBirlesti:
		s.Uyan()
		s.olay = temiz(m.Metin)
		s.flash = 1
		s.soyle(m.Metin+s.l(" birleşti ✓", " merged ✓"), 7)
		s.soyle(s.l("kutlama modu", "party mode"), 5)
		s.git(sahneOlay)
	}
}

func (s *Sahne) yuz(m Mesaj) {
	if m.Mod == "bos" || m.Mod == "uyuyor" {
		if s.mode == sahneKonus {
			s.git(sahneBos)
		}
		return
	}
	s.Uyan()
	s.hal, s.halT = m.Mod, s.t
	switch m.Mod {
	case "dinliyor":
		s.halBit = s.t + 30
		s.soyle(s.l("dinliyorum...", "listening..."), 5)
	case "dusunuyor":
		s.halBit = s.t + dusunmeMax
		s.soyle(s.l("düşünüyorum...", "thinking..."), 5)
	default: // gosteriyor, mutlu
		s.hal = "mutlu"
		s.halBit = s.t + math.Max(3, math.Min(float64(m.Sure), 12))
		switch {
		case s.y.bekle:
			s.y.kart = m.Satirlar // klavyeden sorulanın cevabı gelince karar verilir
		case !s.ayniKart(m.Satirlar):
			s.kartYaz(m.Satirlar)
		}
	}
	if s.mode != sahneAcilis {
		s.git(sahneKonus)
	}
}

// Ciz, bir kareyi tuvale çizer. dt, önceki kareden beri geçen süredir.
func (s *Sahne) Ciz(now time.Time, dt time.Duration) {
	s.now = now
	d := math.Min(dt.Seconds(), .5)
	s.t += d
	if s.t-s.sonOlc >= olcumSn || s.sonOlc < 0 {
		s.sonOlc = s.t
		s.sis = s.olc(now)
		push := func(a *[64]float64, v float64) {
			copy(a[:], a[1:])
			a[len(a)-1] = math.Max(.04, math.Min(.98, v))
		}
		push(&s.cpu, s.sis.CPU)
		push(&s.ram, float64(s.sis.RAMUsed)/math.Max(1, float64(s.sis.RAMTotal)))
		push(&s.net, math.Log10(1+s.sis.Net/100)/4.5) // 100 B/s .. 3 MB/s, logaritmik
	}
	hedef := .2 + .35*s.sis.CPU
	switch {
	case s.mode == sahneOlay:
		hedef = .9
	case s.mode == sahneKonus && s.hal == "dusunuyor":
		hedef = 1
	case s.mode == sahneKonus:
		hedef = .75
	}
	s.spin += d * (.3 + .5*s.energy)
	for s.adimlar += d; s.adimlar >= adimSn; s.adimlar -= adimSn {
		s.energy += (hedef - s.energy) * .08
		s.kure.adim(s.energy)
		s.yaziAdim()
		s.flash = math.Max(0, s.flash-.07)
	}
	s.c.SetFlash(s.flash)
	s.c.Clear()
	switch s.mode {
	case sahneAcilis:
		s.acilis()
	case sahneGece:
		s.gece()
	default:
		s.ana()
	}
}

func saatSn(t time.Time) string { return t.Format("15:04:05") }

func (s *Sahne) yaziAdim() {
	if n := len(s.log); n > 0 {
		if l := &s.log[n-1]; l.n < len(l.metin) {
			l.n = min(l.n+2, len(l.metin))
			l.yazili = string(l.metin[:l.n])
			return
		}
	}
	if s.mode == sahneAcilis || s.mode == sahneGece {
		return
	}
	switch {
	case len(s.sira) > 0:
		l := s.sira[0]
		s.sira = s.sira[1:]
		s.yeniSatir(l)
		s.sonraL = s.t + 1.3
	case s.t > s.sonraL:
		s.yeniSatir(satir{metin: []rune(s.siradakiBilgi()), renk: 3})
		s.sonraL = s.t + .9 + rand.Float64()*1.6
	}
}

func (s *Sahne) yeniSatir(l satir) {
	l.saat = saatSn(s.now)
	if len(s.log) == logRows {
		copy(s.log, s.log[1:])
		s.log = s.log[:logRows-1]
	}
	s.log = append(s.log, l)
}

// siradakiBilgi, boşken akan satırdır. Hepsi gerçek ölçüm; bilinmeyen atlanır.
func (s *Sahne) siradakiBilgi() string {
	y, d := s.sis, s.d
	for range 20 {
		s.bilgi++
		switch s.bilgi % 16 {
		case 0:
			return fmt.Sprintf(s.l("bellek: %d / %d MB kullanımda", "memory: %d / %d MB in use"), y.RAMUsed, y.RAMTotal)
		case 1:
			if d != nil && d.GitHub && d.Bakis > 0 {
				return fmt.Sprintf(s.l("github: %d iş listede, son bakış %s", "github: %d jobs listed, last look %s"), len(d.Isler), time.Unix(d.Bakis, 0).Format("15:04"))
			}
		case 2:
			return fmt.Sprintf(s.l("işlemci: %s, yük %.2f", "cpu: %s, load %.2f"), s.yuzde(y.CPU), y.Load)
		case 3:
			if d != nil && d.Etab {
				return s.l("e-tab bağlı, yüzüm orada", "e-tab connected, my face is there")
			} else if d != nil {
				return s.l("e-tab bağlı değil", "e-tab not connected")
			}
		case 4:
			if y.Signal != 0 {
				return fmt.Sprintf(s.l("wi-fi sinyali: %d dBm", "wi-fi signal: %d dBm"), y.Signal)
			}
		case 5:
			if d != nil {
				_, acik := d.Say()
				return fmt.Sprintf(s.l("liste: %d açık görev", "list: %d open tasks"), acik)
			}
		case 6:
			return fmt.Sprintf("disk: %.1f / %.0f GB", y.DiskUsed, y.DiskAll)
		case 7:
			if y.Temp > 0 {
				return fmt.Sprintf(s.l("sıcaklık: %d°", "temperature: %d°"), y.Temp)
			}
		case 8:
			if d != nil {
				return s.l("harcama: bu ay ", "spent this month: ") + para(d)
			}
		case 9:
			return fmt.Sprintf(s.l("ağ trafiği: %s", "network traffic: %s"), hiz(y.Net))
		case 10:
			return s.l("uyanık kaldığım süre: ", "awake for: ") + sureYaz(y.Uptime, s.en)
		case 11:
			if d != nil && d.Ipad {
				return s.l("iPad bağlı", "iPad connected")
			}
		case 12:
			return fmt.Sprintf(s.l("çalışan iş parçası: %d", "running threads: %d"), y.Procs)
		case 13:
			return fmt.Sprintf(s.l("nöron ağı: %d düğüm, %d ışık yolda", "neural net: %d nodes, %d sparks in flight"), nodes, len(s.kure.pulses))
		case 14:
			return s.l("gece yedeği: 03:30", "nightly backup: 03:30")
		case 15:
			if d != nil && d.Hava != nil {
				return fmt.Sprintf(s.l("dışarısı: %d° %s", "outside: %d° %s"), d.Hava.Derece, d.Hava.Metin)
			}
		}
	}
	return s.l("bekliyorum", "waiting")
}

var buyuk = map[rune]string{
	'K': "10001100101010011000101001001010001", 'I': "11111001000010000100001000010011111",
	'A': "01110100011000111111100011000110001", 'R': "11110100011000111110101001001010001",
	'0': "01110100011001110101110011000101110", '1': "00100011000010000100001000010001110",
	'2': "01110100010000100010001000100011111", '3': "11110000010000101110000010000111110",
	'4': "00010001100101010010111110001000010", '5': "11111100001111000001000011000101110",
	'6': "01110100001000011110100011000101110", '7': "11111000010001000100010000100001000",
	'8': "01110100011000101110100011000101110", '9': "01110100011000101111000010000101110",
	':': "00000001000010000000001000010000000",
}

func (s *Sahne) buyukYaz(t string, x, y int, col uint8, upto float64) {
	for n, k := range []rune(t) {
		for i, b := range buyuk[k] {
			if b == '1' && float64(i%5+n*6)/float64(len(t)*6) <= upto {
				s.c.set(x+n*12+i%5*2, y+i/5, glyphBlock, col)
				s.c.set(x+n*12+i%5*2+1, y+i/5, glyphBlock, col)
			}
		}
	}
}

func (s *Sahne) gozler(cx, cy float64, hal string, k float64) {
	t := s.t
	blink := math.Mod(t, 4.3) < .14
	look := math.Sin(t*.6) * 2
	if hal == "dusunuyor" {
		look = math.Sin(t*2) * 5
	}
	w, h := 8*k, 11*k
	if hal == "dinliyor" {
		h = 13 * k
	}
	h = math.Round(h)
	for _, d := range []float64{-1, 1} {
		X := math.Round(cx + d*13*k + look)
		for y := -h; y <= h; y++ {
			for x := -math.Floor(w); x <= w; x++ {
				on := false
				switch {
				case hal == "mutlu":
					r := math.Hypot(x/w, (y-3*k)/(h*.9))
					on = r < 1 && r > .55 && y < 2*k
				case hal == "uyuyor" || blink:
					r := math.Hypot(x/w, (y+1)/(h*.45))
					on = r < 1 && r > .5 && y > -1
				default:
					a, b := x*x/(w*w), y*y/(h*h)
					on = a*a+b*b < 1 && !(hal == "dusunuyor" && y < -h*.25)
				}
				if on {
					s.c.Dot(X+x, cy+y, 5)
				}
			}
		}
	}
}

func (s *Sahne) grafik(x, y, w, h int, a *[64]float64) {
	for i := 0; i < w*2; i++ {
		v := a[len(a)-w*2+i]
		alt := (y+h)*4 - 1
		top := float64(alt) - v*float64(h)*4
		for j := alt; float64(j) >= top; j-- {
			col := uint8(2)
			if float64(j)-top < 2 {
				col = 5
			}
			s.c.Dot(float64(x*2+i), float64(j), col)
		}
	}
}

func (s *Sahne) acilis() {
	c, p := s.c, s.t-s.t0
	s.buyukYaz("KIARA", 35, 8, 5, math.Min(1, p/1.3))
	if p > 1.4 {
		r := "O N L I N E"
		c.Put(56, 17, r[:min(len(r), int((p-1.4)*22))], 6)
	}
	d := s.d
	kontrol := []struct {
		ad, yoksa string
		ok        bool
	}{
		{s.l("bellek", "memory"), "", true},
		{s.l("ağ bağlantısı", "network"), s.l("BEKLİYOR", "WAITING"), s.sis.Signal != 0 || s.bagli},
		{s.l("veritabanı", "database"), s.l("BEKLİYOR", "WAITING"), s.bagli},
		{s.l("beyin", "brain"), s.l("KAPALI", "OFF"), d != nil && d.Beyin},
		{s.l("github takibi", "github"), s.l("KAPALI", "OFF"), d != nil && d.GitHub},
		{s.l("e-tab yüzü", "e-tab face"), s.l("BEKLİYOR", "WAITING"), d != nil && d.Etab},
		{s.l("iPad ekranı", "iPad screen"), s.l("BEKLİYOR", "WAITING"), d != nil && d.Ipad},
		{s.l("nöron ağı", "neural net"), "", true},
	}
	for i, k := range kontrol {
		q := p - 1.6 - float64(i)*.28
		if q <= 0 {
			continue
		}
		c.Put(42, 20+i, k.ad, 4)
		c.Put(58, 20+i, "····················"[:2*min(20, int(q*70))], 2)
		if q > .3 {
			if k.ok {
				c.Put(80, 20+i, s.l("HAZIR", "READY"), 5)
			} else {
				c.Put(80, 20+i, k.yoksa, 3)
			}
		}
	}
	c.Bar(34, 31, 60, math.Min(1, p/4.4))
	for i := 0.; i < W*2; i++ {
		h := math.Abs(math.Sin(i*.09+s.t*4)*math.Sin(i*.031-s.t*2)) * 12
		c.Dot(i, 143-h, 3)
		c.Dot(i, 4+h, 3)
	}
	if p > acilisSn {
		s.git(sahneBos)
		s.soyle(s.l("uyandım, buradayım", "awake and here"), 5)
	}
}

func (s *Sahne) gece() {
	s.buyukYaz(s.now.Format("15:04"), 36, 8, 2, 1)
	s.gozler(128, 92, "uyuyor", 1)
	for i := 0; i < int(s.t*1.2)%4; i++ {
		z := "z"
		if i > 1 {
			z = "Z"
		}
		s.c.Put(80+i*3, 21-i, z, 3)
	}
	s.c.Put(57, 30, s.l("Kiara uyuyor", "Kiara is asleep"), 2)
}

func (s *Sahne) geceMi() bool {
	a, h := s.ayar, s.now.Hour()
	in := h >= a.GeceBas && h < a.GeceBit
	if a.GeceBas > a.GeceBit {
		in = h >= a.GeceBas || h < a.GeceBit
	}
	return in && s.now.Sub(s.hareket) >= a.GeceSessiz
}

const hexd = "0123456789abcdef"

func kisalt(t string, n int) string {
	if utf8.RuneCountInString(t) <= n {
		return t
	}
	return string([]rune(t)[:n-1]) + "…"
}

func para(d *Durum) string {
	if d.Butce <= 0 { // bütçe sınırı kapalı
		return fmt.Sprintf("%.2f $", d.Harcama)
	}
	return fmt.Sprintf("%.2f / %.0f $", d.Harcama, d.Butce)
}

func (s *Sahne) sagaYaz(x, y int, t string, col uint8) {
	s.c.Put(x-utf8.RuneCountInString(t), y, t, col)
}

func (s *Sahne) tarih() string {
	if s.en {
		return s.now.Format("Monday 2 January")
	}
	return fmt.Sprintf("%d %s %s", s.now.Day(), takvim.Ay(s.now.Month()), takvim.Gun(s.now.Weekday()))
}

func (s *Sahne) ana() {
	c, t, p := s.c, s.t, s.t-s.t0
	hal, ust, alt := "bos", s.l("BOŞTA", "IDLE"), s.l("boşta", "idle")
	switch s.mode {
	case sahneBos:
		if s.geceMi() {
			s.git(sahneGece)
		}
	case sahneKonus:
		hal = s.hal
		switch hal {
		case "dinliyor":
			ust, alt = s.l("DİNLİYOR", "LISTENING"), s.l("dinliyor", "listening")
		case "dusunuyor":
			ust, alt = s.l("DÜŞÜNÜYOR", "THINKING"), s.l("düşünüyor", "thinking")
		default:
			ust, alt = s.l("TAMAM", "DONE"), s.l("tamam", "done")
		}
		if t > s.halBit {
			s.git(sahneBos)
		}
	case sahneOlay:
		hal, ust, alt = "mutlu", s.l("İŞ BİTTİ", "JOB DONE"), s.l("iş bitti", "job done")
		if p > olaySn {
			s.git(sahneBos)
		}
	}

	baslik := s.ayar.Baslik
	if baslik == "" {
		baslik = s.l("ANA SİSTEM", "MAIN SYSTEM")
	}
	c.Put(1, 0, "KIARA", 6)
	c.Put(7, 0, "// "+baslik, 3)
	isik, ren := "○ ", uint8(7)
	if int(t*2)&1 == 1 {
		isik = "● "
	}
	if s.mode == sahneBos {
		ren = 4
	}
	c.Put(52, 0, isik+ust, ren)
	s.sagaYaz(W-11, 0, s.tarih(), 3)
	c.Put(W-9, 0, saatSn(s.now), 6)

	c.Box(0, 1, 34, 10, "KIARA")
	s.gozler(33, 24, hal, .95)
	c.Put(3, 9, alt, 3)
	if s.mode != sahneBos {
		c.Put(27, 9, "♥", 7)
	}

	c.Box(0, 11, 34, 14, s.l("SİSTEM", "SYSTEM"))
	for i, g := range []struct {
		ad, deger string
		h         *[64]float64
	}{
		{"CPU", s.yuzde(s.sis.CPU), &s.cpu},
		{"RAM", fmt.Sprintf("%d MB", s.sis.RAMUsed), &s.ram},
		{s.l("AĞ", "NET"), hiz(s.sis.Net), &s.net},
	} {
		y := 12 + i*4
		c.Put(2, y, g.ad, 4)
		c.Put(2, y+1, g.deger, 6)
		s.grafik(12, y, 20, 3, g.h)
	}

	s.kure.ciz(c, 128, 51, 37, t, s.spin, s.energy)
	c.Put(36, 2, s.l("NÖRON AĞI", "NEURAL NET"), 3)
	c.Put(36, 3, fmt.Sprintf(s.l("%d düğüm", "%d nodes"), nodes), 2)
	c.Put(36, 4, fmt.Sprintf(s.l("%d bağ", "%d links"), len(s.kure.edges)), 2)
	c.Put(80, 2, s.l("etkinlik ", "activity ")+s.yuzde(s.energy), 3)
	hx := func(i int) string {
		v := (uint32(i)*2654435761 + uint32(t*3)*40503) * 2246822519 >> 16
		return string([]byte{hexd[v>>4&15], hexd[v&15]})
	}
	for i := 0; i < 5; i++ {
		c.Put(36, 19+i, hx(i)+" "+hx(i+9), 1)
		c.Put(87, 19+i, hx(i+20)+" "+hx(i+31), 1)
	}

	s.isler()
	s.bugun()

	c.Box(0, 25, 80, 12, s.l("DÜŞÜNCE AKIŞI", "STREAM OF THOUGHT"))
	kayit := s.log
	if s.yaziAcik() && len(kayit) == logRows {
		kayit = kayit[1:] // alt satır yazıya kalsın
	}
	for i := range kayit {
		l := &kayit[i]
		son, col := i == len(kayit)-1, l.renk
		if len(kayit)-i > 7 {
			col = 2
		}
		c.Put(2, 26+i, l.saat, 2)
		c.Put(11, 26+i, "›", l.renk)
		c.Put(13, 26+i, l.yazili, col)
		if son && int(t*3)&1 == 1 {
			c.set(13+l.n, 26+i, glyphBlock, col)
		}
	}

	if s.y.Yolla != nil {
		s.yaziSatiri()
	}

	c.Box(80, 25, 48, 12, s.l("SES", "VOICE"))
	guc := 2.5
	if s.mode == sahneKonus {
		guc = 17
		if hal == "dusunuyor" {
			guc = 7
		}
	}
	for i := 0.; i < 90; i++ {
		e := math.Sin(i/89*math.Pi) * guc * (.6 + .4*math.Sin(t*5+i*.05))
		c.Dot(163+i, 124+math.Sin(i*.17+t*6)*e, 5)
		c.Dot(163+i, 124+math.Sin(i*.23+t*9)*e*.75, 3)
		c.Dot(163+i, 124+math.Sin(i*.29+t*12)*e*.5, 2)
	}

	if s.mode == sahneOlay && p < 3.6 && (p > 1 || int(p*8)&1 == 0) {
		for y := 10; y < 17; y++ {
			c.Put(43, y, strings.Repeat(" ", 42), 0)
		}
		c.Box(43, 10, 42, 7, "")
		c.Put(55, 12, s.l("★  PR BİRLEŞTİ  ★", "★   PR MERGED   ★"), 7)
		o := kisalt(s.olay, 38)
		c.Put(64-utf8.RuneCountInString(o)/2, 14, o, 6)
	}
}

func (s *Sahne) isler() {
	c := s.c
	c.Box(94, 1, 34, 10, s.l("AGENT İŞLERİ", "AGENT JOBS"))
	d := s.d
	switch {
	case d == nil:
		c.Put(96, 3, s.l("beyne bağlanıyorum...", "connecting to my brain..."), 3)
		return
	case !d.GitHub:
		c.Put(96, 3, s.l("GitHub takibi kapalı", "GitHub tracking is off"), 3)
		return
	case d.Bakis == 0:
		c.Put(96, 3, s.l("GitHub'a bakıyorum...", "checking GitHub..."), 3)
		return
	case len(d.Isler) == 0:
		c.Put(96, 3, s.l("açık iş yok, ortalık sakin", "no open jobs, all quiet"), 3)
	}
	for i, j := range d.Isler {
		if i == 3 {
			break
		}
		y, col, im := 3+i*2, uint8(3), "›"
		if j.Canli {
			col, im = 5, `|/-\`[int(s.t*8)%4:][:1]
		}
		if j.Onem {
			col = 7
		}
		dr := kisalt(j.Durum, 16)
		c.Put(96, y, im, col)
		c.Put(98, y, kisalt(j.Ad, 27-utf8.RuneCountInString(dr)), 4)
		s.sagaYaz(126, y, dr, col)
	}
	once := max(0, int(s.now.Unix()-d.Bakis))
	yazi := fmt.Sprintf(s.l("son kontrol %d sn önce", "checked %d s ago"), once)
	if once >= 60 {
		yazi = fmt.Sprintf(s.l("son kontrol %d dk önce", "checked %d min ago"), once/60)
	}
	c.Put(96, 9, yazi, 2)
}

func (s *Sahne) bugun() {
	c := s.c
	c.Box(94, 11, 34, 14, s.l("BUGÜN", "TODAY"))
	d := s.d
	if d == nil {
		c.Put(96, 13, s.l("beyne bağlanıyorum...", "connecting to my brain..."), 3)
		return
	}
	biten, _ := d.Say()
	if len(d.Gorevler) == 0 {
		c.Put(96, 13, s.l("liste boş, keyfine bak", "nothing to do, enjoy"), 3)
	}
	for i, g := range d.Gorevler {
		if i == 3 && len(d.Gorevler) > 4 {
			c.Put(98, 16, fmt.Sprintf(s.l("+%d görev daha", "+%d more tasks"), len(d.Gorevler)-3), 3)
			break
		}
		if i == 4 {
			break
		}
		im, col := "·", uint8(4)
		if g.Bitti {
			im, col = "✓", 2
		}
		c.Put(96, 13+i, im, 5)
		c.Put(98, 13+i, kisalt(g.Baslik, 28), col)
	}
	c.Put(96, 18, s.l("görevler", "tasks"), 3)
	c.Bar(107, 18, 18, float64(biten)/math.Max(1, float64(len(d.Gorevler))))
	c.Put(96, 20, s.l("bu ay", "month"), 3)
	if d.Butce > 0 {
		c.Bar(107, 20, 18, d.Harcama/d.Butce)
	} else {
		c.Bar(107, 20, 18, 0)
	}
	c.Put(107, 21, para(d), 3)
	c.Put(96, 22, s.l("dışarısı", "outside"), 3)
	c.Put(96, 23, "UV", 3)
	if d.Hava == nil {
		c.Put(107, 22, s.l("henüz bilmiyorum", "not yet known"), 2)
		c.Bar(107, 23, 11, 0)
		return
	}
	c.Put(107, 22, kisalt(fmt.Sprintf("%d° %s", d.Hava.Derece, d.Hava.Metin), 19), 4)
	uv := int(d.Hava.UV + .5)
	ad, col := s.l("çok!", "high!"), uint8(7)
	switch {
	case uv < 3:
		ad, col = s.l("düşük", "low"), 4
	case uv < 6:
		ad = s.l("orta", "mid")
	case uv < 8:
		ad = s.l("yüksek", "high")
	}
	for i := 0; i < 11; i++ {
		k := uint8(1)
		if i < uv {
			if k = 5; uv > 2 {
				k = 7
			}
		}
		c.set(107+i, 23, glyphSquare, k)
	}
	c.Put(119, 23, fmt.Sprintf("%d %s", uv, ad), col)
}
