package araclar

import (
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// metin, kişinin yazdığı cümle ve onun "katlanmış" hâlidir: küçük harf,
// Türkçe harfler sade (ı→i, ş→s...). Her harf tek harfe katlandığı için
// katlanmış metinde bulunan bir parçanın aslı da aynı yerde durur.
type metin struct {
	asil  []rune
	kat   string
	silik []bool // araç kelimesi ya da zaman olduğu için cevaptan çıkarılacak harfler
}

func katla(r rune) rune {
	r = unicode.TurkishCase.ToLower(r)
	switch r {
	case 'ı':
		return 'i'
	case 'ş':
		return 's'
	case 'ğ':
		return 'g'
	case 'ü', 'û':
		return 'u'
	case 'ö':
		return 'o'
	case 'ç':
		return 'c'
	case 'â':
		return 'a'
	case 'î':
		return 'i'
	case '’', '‘', '`', '´':
		return '\''
	}
	return r
}

func yeniMetin(s string) *metin {
	s = strings.TrimSpace(s)
	m := &metin{asil: []rune(s)}
	k := make([]rune, len(m.asil))
	for i, r := range m.asil {
		k[i] = katla(r)
	}
	m.kat = string(k)
	m.silik = make([]bool, len(m.asil))
	return m
}

// harf, katlanmış metindeki bayt yerini harf sırasına çevirir.
func (m *metin) harf(b int) int { return utf8.RuneCountInString(m.kat[:b]) }

// bul, ifadenin ilk eşleşmesini döner (bayt yerleriyle, alt gruplar dâhil).
func (m *metin) bul(re *regexp.Regexp) []int { return re.FindStringSubmatchIndex(m.kat) }

// sil, katlanmış metnin [a,b) bayt aralığını cevaptan çıkarılacak diye işaretler.
func (m *metin) sil(a, b int) {
	for i := m.harf(a); i < m.harf(b); i++ {
		m.silik[i] = true
	}
}

// silHepsi, ifadenin bütün eşleşmelerini işaretler.
func (m *metin) silHepsi(re *regexp.Regexp) {
	for _, l := range re.FindAllStringIndex(m.kat, -1) {
		m.sil(l[0], l[1])
	}
}

// grup, eşleşmenin n. alt grubunun katlanmış yazısıdır.
func (m *metin) grup(loc []int, n int) string {
	if loc == nil || 2*n+1 >= len(loc) || loc[2*n] < 0 {
		return ""
	}
	return m.kat[loc[2*n]:loc[2*n+1]]
}

var dolgu = regexp.MustCompile(`^(?:(?:bana|beni|bunu|sunu|lutfen|please|me|to|that|about|for|diye|icin|ki|bir|a|an|the)\s+)+|(?:\s+(?:diye|icin|lutfen|please|bana|beni))+$`)

// kalan, işaretlenmemiş asıl yazıdır: hatırlatmanın ya da notun kendisi.
func (m *metin) kalan() string {
	var b strings.Builder
	for i, r := range m.asil {
		if m.silik[i] {
			b.WriteRune(' ')
		} else {
			b.WriteRune(r)
		}
	}
	s := strings.Join(strings.Fields(b.String()), " ")
	s = strings.Trim(s, " ,.:;-!?")
	// baştaki/sondaki dolgu kelimeleri (bana, diye, to...) at
	for {
		y := yeniMetin(s)
		loc := dolgu.FindStringIndex(y.kat)
		if loc == nil || loc[0] == loc[1] {
			break
		}
		y.sil(loc[0], loc[1])
		var b strings.Builder
		for i, r := range y.asil {
			if !y.silik[i] {
				b.WriteRune(r)
			}
		}
		s = strings.Trim(strings.TrimSpace(b.String()), " ,.:;-!?")
	}
	return s
}

// ---- Sayılar ----

var birler = map[string]float64{
	"bir": 1, "iki": 2, "uc": 3, "dort": 4, "bes": 5, "alti": 6, "yedi": 7, "sekiz": 8, "dokuz": 9,
	"one": 1, "two": 2, "three": 3, "four": 4, "five": 5, "six": 6, "seven": 7, "eight": 8, "nine": 9,
	"ten": 10, "eleven": 11, "twelve": 12, "fifteen": 15, "twenty": 20, "thirty": 30, "forty": 40,
	"fifty": 50, "sixty": 60, "an": 1, "a": 1, "yarim": 0.5, "half": 0.5,
}

var onlar = map[string]float64{"on": 10, "yirmi": 20, "otuz": 30, "kirk": 40, "elli": 50, "altmis": 60, "yetmis": 70, "seksen": 80, "doksan": 90}

const sayiDesen = `(\d+(?:[.,]\d+)?|(?:on|yirmi|otuz|kirk|elli|altmis|yetmis|seksen|doksan)(?:\s+(?:bir|iki|uc|dort|bes|alti|yedi|sekiz|dokuz))?|bir|iki|uc|dort|bes|alti|yedi|sekiz|dokuz|yarim|one|two|three|four|five|six|seven|eight|nine|ten|eleven|twelve|fifteen|twenty|thirty|forty|fifty|sixty|an|a|half)`

// sayi, "5", "2,5", "yirmi beş", "five" gibi yazıları sayıya çevirir.
func sayi(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	if f, err := strconv.ParseFloat(strings.Replace(s, ",", ".", 1), 64); err == nil {
		return f, true
	}
	p := strings.Fields(s)
	if len(p) == 0 {
		return 0, false
	}
	if t, ok := onlar[p[0]]; ok {
		if len(p) == 2 {
			return t + birler[p[1]], true
		}
		return t, true
	}
	f, ok := birler[p[0]]
	return f, ok
}

// ---- Süreler: "5 dakika", "1 saat 30 dk", "yarım saat", "ten minutes" ----

var sureRe = regexp.MustCompile(`(?:\bin\s+)?\b` + sayiDesen + `(\s+bucuk)?\s*(saniye|sn|dakikalik|dakika|dk|saatlik|saat|sa|seconds?|secs?|minutes?|mins?|hours?|hrs?)\b(?:\s+(?:sonra|later|icin|for))?`)

// sure, metindeki bütün süreleri toplar ve onları işaretler. Yoksa 0.
func (m *metin) sure() time.Duration {
	var top time.Duration
	for _, loc := range sureRe.FindAllStringSubmatchIndex(m.kat, -1) {
		n, ok := sayi(m.kat[loc[2]:loc[3]])
		if !ok {
			continue
		}
		if loc[4] >= 0 {
			n += 0.5
		}
		var birim time.Duration
		switch u := m.kat[loc[6]:loc[7]]; {
		case strings.HasPrefix(u, "s") && u != "saat" && u != "saatlik" && u != "sa":
			birim = time.Second
		case strings.HasPrefix(u, "d") || strings.HasPrefix(u, "m"):
			birim = time.Minute
		default:
			birim = time.Hour
		}
		top += time.Duration(n * float64(birim))
		m.sil(loc[0], loc[1])
	}
	return top
}

// ---- Saat: "15:30", "saat 9'da", "yarın sabah", "at 7 pm" ----

var (
	gunRe      = regexp.MustCompile(`\b(bugun|today|yarin\w*|tomorrow)\b`)
	vakitRe    = regexp.MustCompile(`\b(sabah\w*|morning|ogleden\s+(?:once|sonra)|ogle\w*|afternoon|aksam\w*|evening|tonight|gece\w*|night)\b`)
	saatRe1    = regexp.MustCompile(`\b(?:saat\s+|at\s+)?(\d{1,2})[:.](\d{2})(?:'?(?:de|da|te|ta|ye|ya|e|a))?\s*(am|pm)?\b`)
	saatRe2    = regexp.MustCompile(`\b(?:saat\s+)(\d{1,2})(?:'?(?:de|da|te|ta|ye|ya|e|a))?\b`)
	saatRe3    = regexp.MustCompile(`\b(\d{1,2})'?(?:de|da|te|ta|ye|ya)\b`)
	saatRe4    = regexp.MustCompile(`\b(?:at\s+)?(\d{1,2})\s*(am|pm)\b|\bat\s+(\d{1,2})\b`)
	varsayilan = map[string]int{"sabah": 9, "morning": 9, "ogle": 13, "afternoon": 15, "aksam": 19, "evening": 19, "tonight": 20, "gece": 22, "night": 22}
)

// vakit, metindeki saat ifadesini bulur ve işaretler. bulundu=false ise
// cümlede saat yok. Saat geçmişse ve gün söylenmediyse ertesi güne kayar.
func (m *metin) vakit(now time.Time) (t time.Time, bulundu bool) {
	gun := 0
	gunVar := false
	if loc := m.bul(gunRe); loc != nil {
		gunVar = true
		if g := m.grup(loc, 1); strings.HasPrefix(g, "yarin") || g == "tomorrow" {
			gun = 1
		}
		m.sil(loc[0], loc[1])
	}
	parca := ""
	if loc := m.bul(vakitRe); loc != nil {
		parca = m.grup(loc, 1)
		switch {
		case strings.HasSuffix(parca, "sonra"):
			parca = "afternoon"
		case strings.HasSuffix(parca, "once"):
			parca = "morning"
		}
		for k := range varsayilan { // "aksama", "sabahleyin"...
			if strings.HasPrefix(parca, k) {
				parca = k
			}
		}
		m.sil(loc[0], loc[1])
	}
	saat, dk := -1, 0
	ampm := ""
	if loc := m.bul(saatRe1); loc != nil {
		saat, _ = strconv.Atoi(m.grup(loc, 1))
		dk, _ = strconv.Atoi(m.grup(loc, 2))
		ampm = m.grup(loc, 3)
		m.sil(loc[0], loc[1])
	} else if loc := m.bul(saatRe2); loc != nil {
		saat, _ = strconv.Atoi(m.grup(loc, 1))
		m.sil(loc[0], loc[1])
	} else if loc := m.bul(saatRe4); loc != nil {
		if g := m.grup(loc, 1); g != "" {
			saat, _ = strconv.Atoi(g)
			ampm = m.grup(loc, 2)
		} else {
			saat, _ = strconv.Atoi(m.grup(loc, 3))
		}
		m.sil(loc[0], loc[1])
	} else if loc := m.bul(saatRe3); loc != nil {
		saat, _ = strconv.Atoi(m.grup(loc, 1))
		m.sil(loc[0], loc[1])
	}
	if saat < 0 {
		if parca == "" {
			return time.Time{}, false
		}
		saat = varsayilan[parca]
	} else {
		switch {
		case ampm == "pm" && saat < 12:
			saat += 12
		case ampm == "am" && saat == 12:
			saat = 0
		case ampm == "" && saat < 12 && (parca == "aksam" || parca == "evening" || parca == "tonight" || parca == "afternoon" ||
			(parca == "ogle" && saat < 7) || ((parca == "gece" || parca == "night") && saat >= 6)):
			saat += 12
		}
	}
	if saat > 23 || dk > 59 {
		return time.Time{}, false
	}
	t = time.Date(now.Year(), now.Month(), now.Day()+gun, saat, dk, 0, 0, now.Location())
	if !t.After(now) && !gunVar {
		// "8'de" dendi ve saat 8'i geçtiyse: akşam 8 mi, yarın 8 mi? Öğleden
		// önce söylenen küçük saatleri öğleden sonraya, diğerlerini yarına al.
		if ampm == "" && parca == "" && saat < 12 && now.Hour() < saat+12 {
			t = t.Add(12 * time.Hour)
		} else {
			t = t.AddDate(0, 0, 1)
		}
	}
	return t, true
}
