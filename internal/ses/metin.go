package ses

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf16"
)

const (
	Turkish = "tr-TR"
	English = "en-US"
)

// countChars, Google'ın sayacağından asla az çıkmayan harf sayısıdır
// (emoji gibi işaretler iki sayılır).
func countChars(s string) int64 { return int64(len(utf16.Encode([]rune(s)))) }

var (
	links  = regexp.MustCompile(`https?://\S+`)
	spaces = regexp.MustCompile(`\s+`)
)

// clean, metinden seslendirilmeyecek şeyleri (emoji, yıldız, bağlantı) atar ve
// max harfi geçmeyecek şekilde, mümkünse cümle sonundan keser.
func clean(s string, max int) string {
	s = links.ReplaceAllString(s, "")
	s = strings.Map(func(r rune) rune {
		switch {
		case strings.ContainsRune("*_`~|<>", r), r == 0x200d, r >= 0xfe00 && r <= 0xfe0f:
			return -1
		case unicode.Is(unicode.So, r), unicode.Is(unicode.Sk, r), unicode.IsControl(r) && !unicode.IsSpace(r):
			return ' '
		}
		return r
	}, s)
	s = strings.TrimSpace(spaces.ReplaceAllString(s, " "))
	if !strings.ContainsFunc(s, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) {
		return ""
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	cut := string(r[:max])
	if i := strings.LastIndexAny(cut, ".!?"); i > len(cut)/3 {
		return cut[:i+1]
	}
	if i := strings.LastIndexByte(cut, ' '); i > 0 {
		return cut[:i]
	}
	return cut
}

func wordSet(s string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(s) {
		m[w] = true
	}
	return m
}

var (
	trWords = wordSet(`ve bir bu da de ne var yok mi mu için ile ben sen tamam tamamdır evet
		ekledim sildim silmedim bitti merhaba listende listene saat kadar sonra daha çok hava yarın olarak`)
	enWords = wordSet(`the a an and you your i is are to of in it have has for on that this what done
		with be can not no yes okay sure hello hi my we was will at do more today`)
)

// language, metnin dilini bulur ("translate et" deyince İngilizce konuşan
// Kiara Türkçe cevap verir; o cümle Türkçe okunmalı). Emin değilse def.
func language(s, def string) string {
	tr, en := 0, 0
	for _, w := range strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && r != '\'' }) {
		w = strings.ToLowerSpecial(unicode.TurkishCase, w)
		switch {
		case enWords[w], w == "ı", w == "ıt", w == "ıs", w == "ın": // İngilizce büyük I
			en++
		case trWords[w], strings.ContainsAny(w, "ığşçöü"):
			tr++
		}
	}
	switch {
	case tr > en:
		return Turkish
	case en > tr:
		return English
	}
	return def
}
