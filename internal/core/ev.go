package core

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/store"
)

// Ev düzeni: aile mesajları, alışkanlıklar, ev işi sırası ve yemek menüsü.
// Hiçbiri yapay zekaya gitmez.

var (
	ErrBadPerson = errors.New("böyle biri yok")
	ErrNoPeople  = errors.New("sıraya en az bir kişi seç")
	ErrOldDay    = errors.New("sadece son 7 gün işaretlenebilir")
	ErrTooMany   = errors.New("daha fazlası sığmıyor, önce birini sil")
)

const (
	maxMessage     = 200
	maxHouseName   = 40
	maxMealName    = 80
	maxIngredients = 20
	maxHabits      = 12
	maxChores      = 12
	habitWindow    = 7 // ekranda görünen ve düzeltilebilen gün sayısı
)

func kirp(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) > max {
		s = strings.TrimSpace(string([]rune(s)[:max]))
	}
	return s
}

// kucuk, Türkçe harflere uyarak küçültür: "SÜT" ile "süt", "Irmık" ile "ırmık" aynı.
func kucuk(s string) string { return strings.ToLowerSpecial(unicode.TurkishCase, s) }

// ---- Aile mesajları ----

// MessageView, ekranda görünen mesajdır.
type MessageView struct {
	ID       int64  `json:"id"`
	FromID   int64  `json:"kimden"`
	FromName string `json:"kimden_ad"`
	ToID     int64  `json:"kime"`
	ToName   string `json:"kime_ad"`
	Text     string `json:"yazi"`
	At       string `json:"zaman"` // bugünse "18:05", değilse "24.12 18:05"
	Read     bool   `json:"goruldu"`
}

func (s *Service) names(ctx context.Context) (map[int64]string, error) {
	us, err := s.st.Users(ctx)
	out := map[int64]string{}
	for _, u := range us {
		out[u.ID] = u.Name
	}
	return out, err
}

func (s *Service) messageViews(ctx context.Context, ms []store.FamilyMessage) ([]MessageView, error) {
	names, err := s.names(ctx)
	if err != nil {
		return nil, err
	}
	out := []MessageView{}
	for _, m := range ms {
		t := time.Unix(m.CreatedAt, 0).In(s.now().Location())
		at := t.Format("15:04")
		if t.Before(s.bugun()) {
			at = t.Format("02.01 15:04")
		}
		out = append(out, MessageView{ID: m.ID, FromID: m.FromID, FromName: names[m.FromID], ToID: m.ToID, ToName: names[m.ToID],
			Text: m.Text, At: at, Read: m.ReadAt != 0})
	}
	return out, nil
}

// SendMessage, bir kişiye ya da (to=0) kendisi dışında herkese mesaj yollar ve alıcıları döner.
// Günlüğe mesajın kendisi yazılmaz: LG ekranını herkes okur.
func (s *Service) SendMessage(ctx context.Context, from store.User, to int64, text, source string) ([]store.User, error) {
	if text = kirp(text, maxMessage); text == "" {
		return nil, ErrEmptyText
	}
	us, err := s.st.Users(ctx)
	if err != nil {
		return nil, err
	}
	var kime []store.User
	for _, u := range us {
		if u.ID != from.ID && (to == 0 || u.ID == to) {
			kime = append(kime, u)
		}
	}
	if len(kime) == 0 {
		return nil, ErrBadPerson
	}
	for _, u := range kime {
		if _, err := s.st.AddFamilyMessage(ctx, store.FamilyMessage{FromID: from.ID, ToID: u.ID, Text: text, CreatedAt: s.now().Unix()}); err != nil {
			return nil, err
		}
	}
	s.Log(ctx, from, EventMessageSent, from.Name+" aileye mesaj yolladı", source)
	return kime, nil
}

// Messages, kişinin son mesajlaşmalarıdır.
func (s *Service) Messages(ctx context.Context, u store.User) ([]MessageView, error) {
	ms, err := s.st.FamilyMessages(ctx, u.ID, 30)
	if err != nil {
		return nil, err
	}
	return s.messageViews(ctx, ms)
}

// Unread, kişinin yüzünde daha gösterilip kapatılmamış mesajlardır.
func (s *Service) Unread(ctx context.Context, u store.User) ([]MessageView, error) {
	ms, err := s.st.UnreadMessages(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	return s.messageViews(ctx, ms)
}

func (s *Service) ReadMessage(ctx context.Context, u store.User, id int64) error {
	return s.st.MarkMessageRead(ctx, u.ID, id, s.now().Unix())
}

// SpokenMessage, mesajın robotun söyleyeceği halidir. Her mesaj bir kez
// söylenir; ikinci sorulduğunda boş döner.
func (s *Service) SpokenMessage(ctx context.Context, u store.User, id int64) (string, error) {
	m, err := s.st.SpeakMessageOnce(ctx, u.ID, id, s.now().Unix())
	if errors.Is(err, store.ErrNotFound) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	from, err := s.st.User(ctx, m.FromID)
	if err != nil {
		return "", err
	}
	if u.English() {
		return from.Name + " says: " + m.Text, nil
	}
	return from.Name + " diyor ki: " + m.Text, nil
}

var (
	mesajTR = regexp.MustCompile(`(?i)^(\S+)\s+(?:mesaj\s*(?:at|yolla|gönder|yaz)?\s*:\s*(.+)|(.+?)\s+(?:de|söyle|diye\s+(?:yaz|söyle|mesaj\s+at|mesaj\s+yolla|haber\s+ver)))[.!]?$`)
	mesajEN = regexp.MustCompile(`(?i)^(?:tell|message)\s+(\p{L}+)(?:\s*[:,]\s*|\s+that\s+|\s+)(.+)$`)
)

// adresMi, sözcük bu adın yönelme hali mi: "Cem'e", "ceme", "Feride'ye".
func adresMi(sozcuk, ad string) bool {
	ek, ok := strings.CutPrefix(strings.NewReplacer("'", "", "’", "").Replace(kucuk(sozcuk)), kucuk(ad))
	return ok && (ek == "e" || ek == "a" || ek == "ye" || ek == "ya")
}

// ParseMessage, "Cem'e yemek hazır de" ya da "tell Cem dinner is ready" gibi
// cümleyi anlar. Ad evdeki birine ait değilse ok=false: cümle başka bir şeydir.
func (s *Service) ParseMessage(ctx context.Context, from store.User, cumle string) (to int64, text string, ok bool, err error) {
	cumle = strings.TrimSpace(cumle)
	uyar := func(ad string) bool { return false }
	if m := mesajEN.FindStringSubmatch(cumle); m != nil {
		text, uyar = m[2], func(ad string) bool { return kucuk(m[1]) == kucuk(ad) }
	} else if m := mesajTR.FindStringSubmatch(cumle); m != nil {
		text, uyar = m[2]+m[3], func(ad string) bool { return adresMi(m[1], ad) }
	} else {
		return 0, "", false, nil
	}
	us, err := s.st.Users(ctx)
	if err != nil {
		return 0, "", false, err
	}
	for _, u := range us {
		if u.ID != from.ID && uyar(u.Name) {
			return u.ID, text, true, nil
		}
	}
	return 0, text, uyar("herkes") || uyar("aile") || uyar("everyone"), nil
}

// ---- Alışkanlıklar ----

type HabitDay struct {
	Day  string `json:"gun"`
	Done bool   `json:"yapildi"`
}

type HabitView struct {
	ID     int64      `json:"id"`
	Name   string     `json:"ad"`
	Streak int        `json:"seri"` // üst üste kaç gün
	Days   []HabitDay `json:"gunler"`
}

// seri, üst üste yapılan gün sayısıdır. Bugün daha yapılmadıysa dünden sayar:
// gün bitmeden seri bozulmuş görünmesin.
func seri(gunler map[string]bool, bugun time.Time) int {
	g := bugun
	if !gunler[g.Format(gunBicimi)] {
		g = g.AddDate(0, 0, -1)
	}
	n := 0
	for gunler[g.Format(gunBicimi)] {
		n++
		g = g.AddDate(0, 0, -1)
	}
	return n
}

func (s *Service) Habits(ctx context.Context, u store.User) ([]HabitView, error) {
	hs, err := s.st.Habits(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	days, err := s.st.HabitDays(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	out := []HabitView{}
	for _, h := range hs {
		v := HabitView{ID: h.ID, Name: h.Name, Streak: seri(days[h.ID], s.bugun())}
		for i := habitWindow - 1; i >= 0; i-- {
			g := s.bugun().AddDate(0, 0, -i).Format(gunBicimi)
			v.Days = append(v.Days, HabitDay{Day: g, Done: days[h.ID][g]})
		}
		out = append(out, v)
	}
	return out, nil
}

func (s *Service) AddHabit(ctx context.Context, u store.User, name string) error {
	if name = kirp(name, maxHouseName); name == "" {
		return ErrEmptyText
	}
	hs, err := s.st.Habits(ctx, u.ID)
	if err != nil {
		return err
	}
	if len(hs) >= maxHabits {
		return ErrTooMany
	}
	for _, h := range hs {
		if kucuk(h.Name) == kucuk(name) {
			return nil // zaten var
		}
	}
	return s.st.AddHabit(ctx, store.Habit{UserID: u.ID, Name: name}, s.now().Unix())
}

func (s *Service) SetHabitDay(ctx context.Context, u store.User, id int64, day string, done bool) error {
	g, err := s.gun(day)
	if err != nil {
		return err
	}
	if g.After(s.bugun()) || g.Before(s.bugun().AddDate(0, 0, 1-habitWindow)) {
		return ErrOldDay
	}
	return s.st.SetHabitDay(ctx, u.ID, id, day, done)
}

func (s *Service) DeleteHabit(ctx context.Context, u store.User, id int64) error {
	return s.st.DeleteHabit(ctx, u.ID, id, s.now().Unix())
}

// ---- Ev işi sırası ----

type ChoreView struct {
	ID     int64    `json:"id"`
	Name   string   `json:"ad"`
	NowID  int64    `json:"kimde_id"`
	Now    string   `json:"kimde"`
	Next   string   `json:"sonraki"`
	People []string `json:"sira"`
}

// pazartesi, günün haftasının ilk günüdür.
func pazartesi(t time.Time) time.Time { return t.AddDate(0, 0, -((int(t.Weekday()) + 6) % 7)) }

// haftaFarki, iki pazartesi arasındaki hafta sayısıdır (yaz saati değişse de doğru).
func haftaFarki(a, b time.Time) int {
	gun := func(t time.Time) int64 {
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC).Unix() / 86400
	}
	return int((gun(b) - gun(a)) / 7)
}

func sirada(c store.Chore, hafta int) int64 {
	n := len(c.People)
	return c.People[((hafta%n)+n)%n]
}

func (s *Service) Chores(ctx context.Context) ([]ChoreView, error) {
	cs, err := s.st.Chores(ctx)
	if err != nil {
		return nil, err
	}
	names, err := s.names(ctx)
	if err != nil {
		return nil, err
	}
	out := []ChoreView{}
	for _, c := range cs {
		ilk, err := s.gun(c.Week)
		if err != nil {
			return nil, err
		}
		h := haftaFarki(ilk, pazartesi(s.bugun()))
		v := ChoreView{ID: c.ID, Name: c.Name, NowID: sirada(c, h), Next: names[sirada(c, h+1)], People: []string{}}
		v.Now = names[v.NowID]
		for _, p := range c.People {
			v.People = append(v.People, names[p])
		}
		out = append(out, v)
	}
	return out, nil
}

// AddChore, sırayı bu hafta ilk seçilen kişiden başlatır; her pazartesi sıradakine geçer.
func (s *Service) AddChore(ctx context.Context, u store.User, name string, people []int64) error {
	if name = kirp(name, maxHouseName); name == "" {
		return ErrEmptyText
	}
	names, err := s.names(ctx)
	if err != nil {
		return err
	}
	gordum := map[int64]bool{}
	for _, p := range people {
		if names[p] == "" || gordum[p] {
			return ErrBadPerson
		}
		gordum[p] = true
	}
	if len(people) == 0 {
		return ErrNoPeople
	}
	cs, err := s.st.Chores(ctx)
	if err != nil {
		return err
	}
	if len(cs) >= maxChores {
		return ErrTooMany
	}
	return s.st.AddChore(ctx, store.Chore{Name: name, Week: pazartesi(s.bugun()).Format(gunBicimi), People: people}, u.ID)
}

// PassChore, bu haftanın işini sıradakine geçirir; sonraki haftalar da oradan sürer.
func (s *Service) PassChore(ctx context.Context, id int64) error {
	cs, err := s.st.Chores(ctx)
	if err != nil {
		return err
	}
	for _, c := range cs {
		if c.ID == id {
			ilk, err := s.gun(c.Week)
			if err != nil {
				return err
			}
			return s.st.SetChoreWeek(ctx, id, ilk.AddDate(0, 0, -7).Format(gunBicimi))
		}
	}
	return ErrNotFound
}

func (s *Service) DeleteChore(ctx context.Context, id int64) error {
	return s.st.DeleteChore(ctx, id, s.now().Unix())
}

// ---- Yemek menüsü ----

type Ingredient struct {
	Name   string `json:"ad"`
	Listed bool   `json:"listede"` // alışveriş listesinde bekliyor
}

type MealView struct {
	Day         string       `json:"gun"`
	Name        string       `json:"ad"` // boş: yazılmamış
	Ingredients []Ingredient `json:"malzemeler"`
}

// MealIdea, daha önce yazılmış bir yemektir: yeniden seçince malzemeleri de gelir.
type MealIdea struct {
	Name        string   `json:"ad"`
	Ingredients []string `json:"malzemeler"`
}

type MealWeek struct {
	Today string     `json:"bugun"`
	Days  []MealView `json:"gunler"` // pazartesiden pazara
	Ideas []MealIdea `json:"eskiler"`
}

func malzemeler(satirlar string) []string {
	if satirlar == "" {
		return []string{}
	}
	return strings.Split(satirlar, "\n")
}

// alinacaklar, alışveriş listesinde bekleyen ürünlerdir (küçük harf).
func (s *Service) alinacaklar(ctx context.Context, u store.User) (map[string]bool, error) {
	b, err := s.Board(ctx, u)
	out := map[string]bool{}
	for _, t := range b.Shopping {
		if t.DoneAt == 0 {
			out[kucuk(t.Title)] = true
		}
	}
	return out, err
}

// MealWeek, verilen günün haftasının menüsüdür; gün boşsa bu hafta.
func (s *Service) MealWeek(ctx context.Context, u store.User, day string) (MealWeek, error) {
	w := MealWeek{Today: s.bugun().Format(gunBicimi), Days: []MealView{}, Ideas: []MealIdea{}}
	g := s.bugun()
	if day != "" {
		var err error
		if g, err = s.gun(day); err != nil {
			return w, err
		}
	}
	ilk := pazartesi(g)
	ms, err := s.st.Meals(ctx, ilk.Format(gunBicimi), ilk.AddDate(0, 0, 6).Format(gunBicimi))
	if err != nil {
		return w, err
	}
	listede, err := s.alinacaklar(ctx, u)
	if err != nil {
		return w, err
	}
	yemek := map[string]store.Meal{}
	for _, m := range ms {
		yemek[m.Day] = m
	}
	for i := 0; i < 7; i++ {
		d := ilk.AddDate(0, 0, i).Format(gunBicimi)
		v := MealView{Day: d, Name: yemek[d].Name, Ingredients: []Ingredient{}}
		for _, x := range malzemeler(yemek[d].Ingredients) {
			v.Ingredients = append(v.Ingredients, Ingredient{Name: x, Listed: listede[kucuk(x)]})
		}
		w.Days = append(w.Days, v)
	}
	eski, err := s.st.LatestMeals(ctx, 60)
	if err != nil {
		return w, err
	}
	gordum := map[string]bool{}
	for _, m := range eski {
		if k := kucuk(m.Name); !gordum[k] && len(w.Ideas) < 12 {
			gordum[k] = true
			w.Ideas = append(w.Ideas, MealIdea{Name: m.Name, Ingredients: malzemeler(m.Ingredients)})
		}
	}
	return w, nil
}

// SetMeal, günün yemeğini yazar; ad boşsa siler.
func (s *Service) SetMeal(ctx context.Context, u store.User, day, name string, ingredients []string) error {
	if _, err := s.gun(day); err != nil {
		return err
	}
	if name = kirp(name, maxMealName); name == "" {
		return s.st.DeleteMeal(ctx, day)
	}
	var ms []string
	gordum := map[string]bool{}
	for _, x := range ingredients {
		x = kirp(x, maxHouseName)
		if x == "" || gordum[kucuk(x)] || len(ms) == maxIngredients {
			continue
		}
		gordum[kucuk(x)] = true
		ms = append(ms, x)
	}
	return s.st.SetMeal(ctx, store.Meal{Day: day, Name: name, Ingredients: strings.Join(ms, "\n")}, u.ID)
}

// BuyMissing, eksik malzemeyi ortak alışveriş listesine ekler; listede bekliyorsa yeniden eklemez.
func (s *Service) BuyMissing(ctx context.Context, u store.User, name string) error {
	if name = kirp(name, maxHouseName); name == "" {
		return ErrEmptyText
	}
	listede, err := s.alinacaklar(ctx, u)
	if err != nil || listede[kucuk(name)] {
		return err
	}
	_, err = s.AddTask(ctx, u, store.ListShopping, name, SourceScreen)
	return err
}
