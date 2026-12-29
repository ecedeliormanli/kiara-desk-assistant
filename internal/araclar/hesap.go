package araclar

import (
	"errors"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// Hesap makinesi: "12*3+4", "2,5 çarpı 4", "100 bölü 8 kaç eder".

var errSifir = errors.New("sıfıra bölme")

var (
	hesapDolgu  = regexp.MustCompile(`\b(hesapla\w*|hesap|kac eder|kactir|kac|eder|sonuc\w*|nedir|ne eder|calculate|what is|what's|whats|equals|is)\b|[=?]`)
	hesapKelime = strings.NewReplacer(
		"arti", "+", "plus", "+", "eksi", "-", "minus", "-",
		"carpi", "*", "kere", "*", "times", "*", "×", "*", "x", "*",
		"bolu", "/", "divided by", "/", "÷", "/", "uzeri", "^", "mod", "%",
	)
	hesapHarf = regexp.MustCompile(`^[0-9.,+\-*/^%() ]+$`)
	islem     = regexp.MustCompile(`[0-9)]\s*[+\-*/^%]\s*[-(]*\s*[0-9(]`)
)

// hesapMi, cümle bir hesap ise ifadesini döner.
func hesapMi(kat string) (string, bool) {
	s := hesapDolgu.ReplaceAllString(kat, " ")
	s = hesapKelime.Replace(s)
	s = strings.TrimSpace(s)
	if s == "" || !hesapHarf.MatchString(s) || !islem.MatchString(s) {
		return "", false
	}
	return s, true
}

type hesapci struct {
	s   string
	i   int
	err error
}

// hesapla, + - * / % ^ ve parantezli ifadeyi hesaplar. Ondalık için virgül ya da nokta.
func hesapla(ifade string) (float64, error) {
	h := &hesapci{s: strings.ReplaceAll(ifade, " ", "")}
	v := h.toplam()
	if h.err == nil && h.i < len(h.s) {
		h.err = errors.New("anlaşılmadı")
	}
	if h.err == nil && (math.IsInf(v, 0) || math.IsNaN(v)) {
		h.err = errors.New("çok büyük")
	}
	return v, h.err
}

func (h *hesapci) bak() byte {
	if h.i < len(h.s) {
		return h.s[h.i]
	}
	return 0
}

func (h *hesapci) toplam() float64 {
	v := h.carpim()
	for h.err == nil {
		switch h.bak() {
		case '+':
			h.i++
			v += h.carpim()
		case '-':
			h.i++
			v -= h.carpim()
		default:
			return v
		}
	}
	return v
}

func (h *hesapci) carpim() float64 {
	v := h.us()
	for h.err == nil {
		switch c := h.bak(); c {
		case '*', '/', '%':
			h.i++
			r := h.us()
			if c != '*' && r == 0 {
				h.err = errSifir
				return 0
			}
			switch c {
			case '*':
				v *= r
			case '/':
				v /= r
			default:
				v = math.Mod(v, r)
			}
		default:
			return v
		}
	}
	return v
}

func (h *hesapci) us() float64 {
	v := h.tekli()
	if h.err == nil && h.bak() == '^' {
		h.i++
		v = math.Pow(v, h.us())
	}
	return v
}

func (h *hesapci) tekli() float64 {
	switch h.bak() {
	case '-':
		h.i++
		return -h.tekli()
	case '+':
		h.i++
		return h.tekli()
	case '(':
		h.i++
		v := h.toplam()
		if h.bak() != ')' {
			h.err = errors.New("parantez kapanmadı")
			return 0
		}
		h.i++
		return v
	}
	j := h.i
	for h.i < len(h.s) && (h.s[h.i] >= '0' && h.s[h.i] <= '9' || h.s[h.i] == '.' || h.s[h.i] == ',') {
		h.i++
	}
	v, err := strconv.ParseFloat(strings.Replace(h.s[j:h.i], ",", ".", 1), 64)
	if err != nil {
		h.err = errors.New("sayı anlaşılmadı")
	}
	return v
}

// sayiYaz, sonucu okunur yazar: Türkçede ondalık virgülle.
func sayiYaz(v float64, en bool) string {
	v = math.Round(v*1e9) / 1e9
	s := strconv.FormatFloat(v, 'f', -1, 64)
	if !en {
		s = strings.Replace(s, ".", ",", 1)
	}
	return s
}
