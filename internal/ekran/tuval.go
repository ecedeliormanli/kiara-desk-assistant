// Package ekran, LG netbook'un kendi ekranındaki "havalı ekran"dır.
// Masaüstü ya da tarayıcı yoktur: 128x37 harflik bir tuval doğrudan ekran
// belleğine (/dev/fb0) çizilir ve sadece değişen kareler yazılır.
package ekran

import (
	_ "embed"
	"encoding/binary"
	"math"
)

const (
	W, H   = 128, 37 // harf olarak
	cellW  = 8
	cellH  = 16
	PixelW = W * cellW
	PixelH = H * cellH
)

// Renk tonları: 0 siyah, 1 en sönük .. 5 tam renk, 6 beyaza yakın, 7 açık mavi.
const colors = 8

// varsayilanRenk, sunucu ekranın sahibinin rengini yollayana kadar kullanılır.
const varsayilanRenk = 0xff70b5 // "Şeker"

//go:embed yazi.bin
var fontData []byte

const glyphSize = 4 + cellW*cellH

// glyphOf, unicode numarasından harf sırasına (1'den başlar, 0 = yok).
var glyphOf [0x2800]uint16

const (
	glyphBlock  = 0xFFF0 + iota // █
	glyphSquare                 // ■
	glyphH                      // ─
	glyphV                      // │
	glyphTL
	glyphTR
	glyphBL
	glyphBR
	glyphSpace
)

func init() {
	for i := 0; (i+1)*glyphSize <= len(fontData); i++ {
		glyphOf[binary.LittleEndian.Uint32(fontData[i*glyphSize:])] = uint16(i + 1)
	}
	for r, g := range map[rune]uint16{'█': glyphBlock, '■': glyphSquare, '─': glyphH, '│': glyphV,
		'┌': glyphTL, '┐': glyphTR, '└': glyphBL, '┘': glyphBR, ' ': glyphSpace} {
		glyphOf[r] = g
	}
}

func hsl(h, s, l float64) uint32 {
	s, l = s/100, l/100
	a := s * math.Min(l, 1-l)
	f := func(n float64) uint32 {
		k := math.Mod(n+h/30, 12)
		return uint32(math.Round(255 * (l - a*math.Max(-1, math.Min(math.Min(k-3, 9-k), 1)))))
	}
	return f(0)<<16 | f(8)<<8 | f(4)
}

func toHSL(c uint32) (h, s, l float64) {
	r, g, b := float64(c>>16&255)/255, float64(c>>8&255)/255, float64(c&255)/255
	hi, lo := max(r, g, b), min(r, g, b)
	d := hi - lo
	l = (hi + lo) / 2
	if d == 0 {
		return 0, 0, l * 100
	}
	switch hi {
	case r:
		h = math.Mod((g-b)/d+6, 6)
	case g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	return h * 60, d / (1 - math.Abs(2*l-1)) * 100, l * 100
}

// tonlar, tek renkten bütün ekranın tonlarını üretir (tablette gosterge.js boya()).
func tonlar(c uint32) [colors]uint32 {
	h, s, l := toHSL(c)
	l = max(l, 45) // koyu renkte de yazılar okunsun
	vurgu := uint32(0x8fe8ff)
	if s > 20 && h > 165 && h < 225 {
		vurgu = 0xffd98f // mavi ekranda açık mavi seçilmez
	}
	return [colors]uint32{
		0,
		hsl(h, s*.6, l*.2),
		hsl(h, s*.62, l*.38),
		hsl(h, s*.65, l*.63),
		hsl(h, s*.8, l*.83),
		hsl(h, s, l),
		hsl(h, s, 97.5),
		vurgu,
	}
}

func mix(a, b uint32, t float64) uint32 {
	var out uint32
	for sh := 0; sh <= 16; sh += 8 {
		x, y := float64(a>>sh&255), float64(b>>sh&255)
		out |= uint32(x+(y-x)*t+.5) << sh
	}
	return out
}

// Surface, çizimin gittiği yerdir: gerçek ekran ya da (denemede) bir resim.
// px 8x16 noktadır, 0xRRGGBB.
type Surface interface {
	Cell(col, row int, px *[cellW * cellH]uint32)
}

type cell struct {
	glyph uint16
	color uint8
	dots  uint8
}

// Canvas, bir karelik harf ve nokta tuvalidir.
type Canvas struct {
	cur, shown [W * H]cell
	dirty      bool // bir sonraki çizimde her şeyi yeniden yaz
	renk       uint32
	palette    [colors]uint32
	lut        [colors][16]uint32
	flash      float64
	px         [cellW * cellH]uint32
}

func NewCanvas() *Canvas {
	c := &Canvas{dirty: true, flash: -1}
	c.SetRenk(varsayilanRenk)
	return c
}

// SetRenk, bütün ekranı verilen rengin (0xRRGGBB) tonlarına geçirir.
func (c *Canvas) SetRenk(renk uint32) {
	if renk == c.renk {
		return
	}
	f := max(c.flash, 0)
	c.renk, c.palette, c.flash = renk, tonlar(renk), -1
	c.SetFlash(f)
}

// SetFlash, tüm ekranı kendi rengine çalar (0 = kapalı, 1 = en parlak).
func (c *Canvas) SetFlash(f float64) {
	f = math.Max(0, math.Min(1, f))
	if f == c.flash {
		return
	}
	c.flash, c.dirty = f, true
	for i := range c.lut {
		for a := range c.lut[i] {
			c.lut[i][a] = mix(mix(0, c.palette[i], float64(a)/15), c.palette[5], f*.55)
		}
	}
}

// Redraw, bir sonraki Flush'ta bütün ekranı yeniden yazdırır.
func (c *Canvas) Redraw() { c.dirty = true }

func (c *Canvas) Clear() { c.cur = [W * H]cell{} }

// Put, x,y'den başlayarak yazı yazar.
func (c *Canvas) Put(x, y int, s string, col uint8) {
	if y < 0 || y >= H {
		return
	}
	for _, r := range s {
		if x >= 0 && x < W {
			g := uint16(0)
			if int(r) < len(glyphOf) {
				g = glyphOf[r]
			}
			if g == 0 {
				g = glyphSpace // çizemediğimiz işaret (emoji gibi)
			}
			c.cur[y*W+x] = cell{glyph: g, color: col}
		}
		x++
	}
}

var dotBit = [4][2]uint8{{1, 8}, {2, 16}, {4, 32}, {64, 128}}

// Dot, 256x148'lik nokta ızgarasında bir nokta yakar. Yazının üstüne çizmez.
func (c *Canvas) Dot(fx, fy float64, col uint8) {
	if fx < 0 || fy < 0 || fx >= W*2 || fy >= H*4 {
		return
	}
	x, y := int(fx), int(fy)
	k := &c.cur[(y>>2)*W+(x>>1)]
	if k.glyph != 0 {
		return
	}
	k.dots |= dotBit[y&3][x&1]
	if k.color < col {
		k.color = col
	}
}

func (c *Canvas) Line(x0, y0, x1, y1 float64, col uint8) {
	n := math.Max(math.Max(math.Abs(x1-x0), math.Abs(y1-y0)), 1)
	dx, dy := (x1-x0)/n, (y1-y0)/n
	for i := 0; i <= int(n); i++ {
		c.Dot(x0+dx*float64(i), y0+dy*float64(i), col)
	}
}

func (c *Canvas) set(x, y int, g uint16, col uint8) {
	if x >= 0 && x < W && y >= 0 && y < H {
		c.cur[y*W+x] = cell{glyph: g, color: col}
	}
}

func (c *Canvas) Box(x, y, w, h int, title string) {
	for i := 1; i < w-1; i++ {
		c.set(x+i, y, glyphH, 2)
		c.set(x+i, y+h-1, glyphH, 2)
	}
	for j := 1; j < h-1; j++ {
		c.set(x, y+j, glyphV, 2)
		c.set(x+w-1, y+j, glyphV, 2)
	}
	c.set(x, y, glyphTL, 2)
	c.set(x+w-1, y, glyphTR, 2)
	c.set(x, y+h-1, glyphBL, 2)
	c.set(x+w-1, y+h-1, glyphBR, 2)
	if title != "" {
		c.Put(x+2, y, " "+title+" ", 5)
	}
}

func (c *Canvas) Bar(x, y, w int, v float64) {
	for i := 0; i < w; i++ {
		col := uint8(1)
		if float64(i) < v*float64(w) {
			col = 5
		}
		c.set(x+i, y, glyphSquare, col)
	}
}

// Flush, son çizimden beri değişen kareleri ekrana yazar; kaç kare yazdığını döner.
func (c *Canvas) Flush(s Surface) int {
	n := 0
	for i := range c.cur {
		if !c.dirty && c.cur[i] == c.shown[i] {
			continue
		}
		c.paint(c.cur[i])
		s.Cell(i%W, i/W, &c.px)
		n++
	}
	c.shown, c.dirty = c.cur, false
	return n
}

func (c *Canvas) rect(x0, y0, w, h int, v uint32) {
	for y := y0; y < y0+h; y++ {
		for x := x0; x < x0+w; x++ {
			c.px[y*cellW+x] = v
		}
	}
}

func (c *Canvas) paint(k cell) {
	lut := &c.lut[k.color]
	bg, fg := lut[0], lut[15]
	for i := range c.px {
		c.px[i] = bg
	}
	switch k.glyph {
	case 0:
		for r := 0; r < 4; r++ {
			for q := 0; q < 2; q++ {
				if k.dots&dotBit[r][q] != 0 {
					c.rect(q*4, r*4, 3, 3, fg)
				}
			}
		}
	case glyphSpace:
	case glyphBlock:
		c.rect(0, 0, 8, 16, fg)
	case glyphSquare:
		c.rect(1, 4, 6, 8, fg)
	case glyphH:
		c.rect(0, 7, 8, 1, fg)
	case glyphV:
		c.rect(3, 0, 1, 16, fg)
	case glyphTL:
		c.rect(3, 7, 5, 1, fg)
		c.rect(3, 7, 1, 9, fg)
	case glyphTR:
		c.rect(0, 7, 4, 1, fg)
		c.rect(3, 7, 1, 9, fg)
	case glyphBL:
		c.rect(3, 7, 5, 1, fg)
		c.rect(3, 0, 1, 8, fg)
	case glyphBR:
		c.rect(0, 7, 4, 1, fg)
		c.rect(3, 0, 1, 8, fg)
	default:
		src := fontData[(int(k.glyph)-1)*glyphSize+4:][:cellW*cellH]
		for i, a := range src {
			c.px[i] = lut[a&15]
		}
	}
}
