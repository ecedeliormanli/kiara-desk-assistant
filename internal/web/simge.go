package web

import (
	"bytes"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"math"
	"net/http"
	"strconv"
	"sync"
	"unicode"
	"unicode/utf8"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/core"
	"github.com/ecedeliormanli/kiara-desk-assistant/internal/store"
)

// Ana ekrana eklenince görünen ad ve simge kişinin kendi robotununki olur:
// robotun gözleri (göz renginde) ve adının baş harfi (ekran renginde).
// Tarayıcılar bunları çerezsiz ister, o yüzden kişi adreste (?k=) gelir;
// verdikleri zaten giriş ekranında herkese görünen isim ve renktir.

var simgeFontu = sync.OnceValue(func() *opentype.Font {
	f, err := opentype.Parse(gobold.TTF)
	if err != nil {
		panic(err)
	}
	return f
})

var simgeBoylari = map[int]bool{180: true, 192: true, 512: true}

type simge struct {
	Ad, Harf   string
	Ekran, Goz string
}

func simgeBilgisi(u store.User) simge {
	s := simge{Ad: u.Assistant, Ekran: u.Color}
	if s.Ad == "" {
		s.Ad = store.DefaultAssistant
	}
	var l core.Look
	json.Unmarshal([]byte(u.Look), &l) // bozuksa gözler ekran renginde
	if s.Goz = l.EyeColor; s.Goz == "" {
		s.Goz = s.Ekran
	}
	r, _ := utf8.DecodeRuneInString(s.Ad)
	if u.English() {
		r = unicode.ToUpper(r)
	} else {
		r = unicode.TurkishCase.ToUpper(r)
	}
	s.Harf = string(r)
	return s
}

// surum, simge değişince değişir; tarayıcı eskisini kullanmasın diye adrese yazılır.
func (s simge) surum() string {
	return fmt.Sprintf("%08x", crc32.ChecksumIEEE([]byte(s.Harf+s.Ekran+s.Goz)))
}

// simgeKisisi, ?k= ile gelen kişiyi bulur.
func (s *Server) simgeKisisi(w http.ResponseWriter, r *http.Request) (store.User, bool) {
	id, _ := strconv.ParseInt(r.URL.Query().Get("k"), 10, 64)
	u, err := s.st.User(r.Context(), id)
	if err != nil {
		failErr(w, err)
	}
	return u, err == nil
}

func (s *Server) manifest(w http.ResponseWriter, r *http.Request) {
	u, ok := s.simgeKisisi(w, r)
	if !ok {
		return
	}
	b := simgeBilgisi(u)
	simgeler := []map[string]string{}
	for _, n := range []int{192, 512} {
		simgeler = append(simgeler, map[string]string{
			"src":   fmt.Sprintf("/simge.png?k=%d&b=%d&s=%s", u.ID, n, b.surum()),
			"sizes": fmt.Sprintf("%dx%d", n, n), "type": "image/png", "purpose": "any maskable",
		})
	}
	writeJSON(w, 200, map[string]any{
		"name": b.Ad, "short_name": b.Ad, "start_url": "/", "display": "fullscreen",
		"background_color": "#000000", "theme_color": "#000000", "icons": simgeler,
	})
}

func (s *Server) simgeResmi(w http.ResponseWriter, r *http.Request) {
	boy, _ := strconv.Atoi(r.URL.Query().Get("b"))
	if !simgeBoylari[boy] {
		fail(w, 400, "geçersiz istek")
		return
	}
	u, ok := s.simgeKisisi(w, r)
	if !ok {
		return
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, simgeBilgisi(u).ciz(boy)); err != nil {
		failErr(w, err)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-cache")
	w.Write(buf.Bytes())
}

func renkOku(hex string) color.RGBA {
	n, err := strconv.ParseUint(hex[min(1, len(hex)):], 16, 24)
	if err != nil {
		n = 0xff70b5
	}
	return color.RGBA{uint8(n >> 16), uint8(n >> 8), uint8(n), 255}
}

// ciz, boy x boy simgeyi çizer. Her şey ortadaki %80'lik dairede kalır:
// Android kenarları kendi biçimine göre kırpar.
func (s simge) ciz(boy int) image.Image {
	b := float64(boy)
	ekran, goz := renkOku(s.Ekran), renkOku(s.Goz)
	im := image.NewRGBA(image.Rect(0, 0, boy, boy))
	// zemin: ekran renginin çok koyusu
	koyu := func(c, z uint8) float64 { return float64(z) + (float64(c)-float64(z))*.14 }
	zemin := [3]float64{koyu(ekran.R, 5), koyu(ekran.G, 9), koyu(ekran.B, 14)}
	const gw, gh, gr = .075, .095, .045 // yarım genişlik, yarım yükseklik, köşe
	for y := range boy {
		for x := range boy {
			// göze uzaklık (iki göz simetrik)
			dx := math.Abs(math.Abs((float64(x)+.5)/b-.5)-.125) - (gw - gr)
			dy := math.Abs((float64(y)+.5)/b-.31) - (gh - gr)
			d := math.Hypot(max(dx, 0), max(dy, 0)) + min(max(dx, dy), 0) - gr
			a := max(0, min(1, .5-d*b))             // göz
			a = max(a, .35*max(0, 1-max(d, 0)/.05)) // ışıltı
			k := func(z float64, c uint8) uint8 { return uint8(z + (float64(c)-z)*a + .5) }
			im.SetRGBA(x, y, color.RGBA{k(zemin[0], goz.R), k(zemin[1], goz.G), k(zemin[2], goz.B), 255})
		}
	}
	yuz, err := opentype.NewFace(simgeFontu(), &opentype.FaceOptions{Size: b * .46, DPI: 72, Hinting: font.HintingNone})
	if err != nil {
		return im
	}
	defer yuz.Close()
	if r, _ := utf8.DecodeRuneInString(s.Harf); !harfVar(r) {
		return im // emoji gibi: sadece gözler
	}
	d := font.Drawer{Dst: im, Src: image.NewUniform(ekran), Face: yuz}
	d.Dot = fixed.Point26_6{X: (fixed.I(boy) - d.MeasureString(s.Harf)) / 2, Y: fixed.Int26_6(b * .815 * 64)}
	d.DrawString(s.Harf)
	return im
}

func harfVar(r rune) bool {
	i, err := simgeFontu().GlyphIndex(nil, r)
	return err == nil && i != 0
}
