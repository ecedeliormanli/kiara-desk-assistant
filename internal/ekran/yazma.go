package ekran

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	yaziMax   = 300              // bir mesajda en fazla harf
	cevapSure = 70 * time.Second // sunucu 60 saniyede pes eder
)

const hataUlasamadi = "beynime ulaşamadım, birazdan tekrar dene"

// Istek, LG'nin klavyesinden Kiara'ya giden şeydir: bir mesaj ya da
// "silinsin mi?" sorusunun cevabı.
type Istek struct {
	Mesaj string
	Onay  bool // true: bu bir onay cevabı
	ID    int64
	Evet  bool
}

// Cevap, Kiara'nın cevabıdır.
type Cevap struct {
	Metin string `json:"cevap"`
	Onay  *struct {
		ID     int64  `json:"id"`
		Baslik string `json:"baslik"`
	} `json:"onay"`
	Hata string `json:"error"`
}

// Sor, isteği sunucuya yollar. adres, ekran akışının adresidir (/api/ekran).
func Sor(ctx context.Context, adres string, i Istek) Cevap {
	c, err := sor(ctx, adres, i)
	if err != nil {
		return Cevap{Hata: hataUlasamadi}
	}
	return c
}

func sor(ctx context.Context, adres string, i Istek) (c Cevap, err error) {
	ctx, cancel := context.WithTimeout(ctx, cevapSure)
	defer cancel()
	yol, veri := "/yaz", any(map[string]string{"mesaj": i.Mesaj})
	if i.Onay {
		yol, veri = "/onay", map[string]any{"id": i.ID, "evet": i.Evet}
	}
	b, _ := json.Marshal(veri)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, adres+yol, bytes.NewReader(b))
	if err != nil {
		return c, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return c, err
	}
	defer resp.Body.Close()
	if err := json.NewDecoder(resp.Body).Decode(&c); err != nil {
		return c, err
	}
	if resp.StatusCode != http.StatusOK && c.Hata == "" {
		return c, errors.New(resp.Status)
	}
	return c, nil
}

// yazma, klavyeden yazılan satırın halidir.
type yazma struct {
	metin   []rune
	yarim   []byte // tamamlanmamış UTF-8 harf (ş, ğ iki bayttır)
	esc     int    // 0 yok, 1 ESC geldi, 2 ok/F tuşu dizisinin içinde
	bekle   bool   // cevap bekleniyor
	soruID  int64  // 0 değilse "silinsin mi?" soruluyor
	soru    string
	kart    []string // cevap beklerken akıştan gelen kart
	sonMet  string   // son cevap (aynı kart ikinci kez yazılmasın)
	sonSaat float64
	Yolla   func(Istek)
}

// Tuslar, bir karede basılan bütün tuşları işler.
func (s *Sahne) Tuslar(b []byte) {
	if len(b) == 0 {
		return
	}
	s.Uyan()
	for _, k := range b {
		s.tus(k)
	}
	if s.y.esc == 1 { // arkasından bir şey gelmedi: gerçekten Esc
		s.y.esc = 0
		if s.y.soruID != 0 {
			s.onayla(false)
		} else {
			s.y.metin = s.y.metin[:0]
		}
	}
}

func (s *Sahne) tus(k byte) {
	y := &s.y
	switch {
	case y.esc == 1 && (k == '[' || k == 'O'):
		y.esc = 2
		return
	case y.esc == 2:
		if k >= 0x40 && k <= 0x7e && k != '[' {
			y.esc = 0
		}
		return
	case k == 0x1b:
		y.esc = 1
		return
	}
	y.esc = 0
	if y.soruID != 0 {
		switch k {
		case 'e', 'E', 'y', 'Y':
			s.onayla(true)
		case 'h', 'H', 'n', 'N':
			s.onayla(false)
		}
		return
	}
	switch {
	case k == '\r' || k == '\n':
		s.gonder()
	case k == 0x7f || k == 0x08:
		if n := len(y.metin); n > 0 {
			y.metin = y.metin[:n-1]
		}
	case k == 0x15: // Ctrl+U
		y.metin = y.metin[:0]
	case k < 0x20:
	default:
		y.yarim = append(y.yarim, k)
		if !utf8.FullRune(y.yarim) {
			return
		}
		r, _ := utf8.DecodeRune(y.yarim)
		y.yarim = y.yarim[:0]
		if r != utf8.RuneError && len(y.metin) < yaziMax {
			y.metin = append(y.metin, r)
		}
	}
}

func (s *Sahne) gonder() {
	y := &s.y
	m := strings.TrimSpace(string(y.metin))
	if m == "" || y.bekle || y.Yolla == nil {
		return // cevap beklerken yazılan satır kaybolmaz, Enter'ı bekler
	}
	y.metin, y.bekle, y.kart = y.metin[:0], true, nil
	for _, l := range bol(s.l("sen: ", "you: ")+m, logWidth) {
		s.soyle(l, 7)
	}
	y.Yolla(Istek{Mesaj: m})
}

func (s *Sahne) onayla(evet bool) {
	y := &s.y
	i := Istek{Onay: true, ID: y.soruID, Evet: evet}
	y.soruID, y.bekle, y.kart = 0, true, nil
	if evet {
		s.soyle(s.l("sen: evet", "you: yes"), 7)
	} else {
		s.soyle(s.l("sen: hayır", "you: no"), 7)
	}
	y.Yolla(i)
}

// Cevapla, sunucudan dönen cevabı gösterir.
func (s *Sahne) Cevapla(c Cevap) {
	y := &s.y
	y.bekle = false
	s.Uyan()
	if c.Hata != "" {
		s.kartYaz(y.kart)
		y.kart = nil
		if c.Hata == hataUlasamadi {
			c.Hata = s.l(hataUlasamadi, "can't reach my brain, try again in a bit")
		}
		s.soyle(c.Hata, 7)
		return
	}
	y.sonMet, y.sonSaat = temiz(c.Metin), s.t
	if !s.ayniKart(y.kart) {
		s.kartYaz(y.kart) // Kiara ayrıca bir şey gösterdi (ör. liste)
	}
	y.kart = nil
	s.kartYaz([]string{c.Metin})
	if s.mode != sahneAcilis {
		s.hal, s.halBit = "mutlu", s.t+6
		s.git(sahneKonus)
	}
	if c.Onay != nil {
		y.soruID, y.soru = c.Onay.ID, temiz(c.Onay.Baslik)
	}
}

// ayniKart: kart, az önceki cevabın yüzdeki kısa hali mi. (Kart satırları
// kısaltılmış olabilir, cevap tamdır.)
func (s *Sahne) ayniKart(satirlar []string) bool {
	if len(satirlar) == 0 || s.y.sonMet == "" || s.t-s.y.sonSaat > 5 {
		return false
	}
	return strings.Contains(s.y.sonMet, temiz(satirlar[len(satirlar)-1]))
}

func (s *Sahne) kartYaz(satirlar []string) {
	var hepsi []string
	for _, l := range satirlar {
		hepsi = append(hepsi, bol(l, logWidth)...)
	}
	for i, l := range hepsi {
		if i == 7 {
			s.soyle("…", 6)
			break
		}
		s.soyle(l, 6)
	}
}

// yaziAcik: akışın son satırı yazı satırına ayrılsın mı.
func (s *Sahne) yaziAcik() bool { return len(s.y.metin) > 0 || s.y.soruID != 0 }

// yaziSatiri, düşünce akışının altındaki yazı satırıdır.
func (s *Sahne) yaziSatiri() {
	c, y := s.c, &s.y
	const row = 35
	if !s.yaziAcik() {
		if y.bekle {
			c.Put(50, 36, s.l(" Kiara cevaplıyor... ", " Kiara is answering... "), 3)
		} else {
			c.Put(44, 36, s.l(" yaz, Enter ile Kiara'ya gitsin ", " type, Enter sends it to Kiara "), 3)
		}
		return
	}
	c.Put(1, row, strings.Repeat(" ", 78), 0)
	if y.soruID != 0 {
		c.Put(2, row, "?", 7)
		c.Put(4, row, kisalt(y.soru, 40)+s.l(" silinsin mi?  E = evet, H = hayır", ": delete?  Y = yes, N = no"), 7)
		return
	}
	son := y.metin
	if len(son) > 72 {
		son = son[len(son)-72:]
	}
	c.Put(2, row, ">", 7)
	c.Put(4, row, string(son), 6)
	if int(s.t*3)&1 == 1 {
		c.set(4+len(son), row, glyphBlock, 7)
	}
	if y.bekle {
		c.Put(46, 36, s.l(" önce cevap gelsin... ", " wait for the answer... "), 3)
	} else {
		c.Put(44, 36, s.l(" Enter: gönder   Esc: sil ", " Enter: send   Esc: clear "), 3)
	}
}
