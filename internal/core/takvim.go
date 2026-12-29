package core

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/store"
	"github.com/ecedeliormanli/kiara-desk-assistant/internal/takvim"
)

// Takvimdeki kayıt türleri.
const (
	CalHoliday  = "tatil"      // resmi tatil, bayram
	CalReligion = "dini"       // kandil, Ramazan başlangıcı
	CalBirthday = "dogum"      // herkes görür, her yıl tekrarlar
	CalReminder = "hatirlatma" // sadece sahibi görür
	CalNote     = "not"        // sadece sahibi görür
)

var (
	ErrBadDay     = errors.New("gün anlaşılamadı")
	ErrBadHour    = errors.New("saat anlaşılamadı")
	ErrBadKind    = errors.New("bu takvime eklenemez")
	ErrEmptyText  = errors.New("bir şey yazmadın")
	ErrPast       = errors.New("o saat geçti, başka bir saat seç")
	ErrPastDay    = errors.New("o gün geçti, başka bir gün seç")
	ErrTooFar     = errors.New("en fazla bir yıl sonrasını hatırlatabilirim")
	ErrBadYear    = errors.New("doğum yılı yanlış")
	ErrBadPicture = errors.New("doğum gününe sadece aile fotoğrafı seçilebilir")
)

const (
	gunBicimi   = "2006-01-02"
	saatBicimi  = "15:04"
	maxCalText  = 200
	maxCalNote  = 500
	maxCalName  = 40 // kutlama kartının başlığına sığsın
	enUzakAnim  = 366 * 24 * time.Hour
	ilkDogumYil = 1900
)

// CalItem, takvimin bir günündeki bir kayıttır.
type CalItem struct {
	Day     string `json:"gun,omitempty"` // günsüz notta boş
	Kind    string `json:"tur"`
	ID      int64  `json:"id,omitempty"` // 0: silinemez (tatil)
	Text    string `json:"yazi"`
	Hour    string `json:"saat,omitempty"`
	AllDay  bool   `json:"butun_gun,omitempty"`
	Age     int    `json:"yas,omitempty"`
	PhotoID int64  `json:"foto,omitempty"`
}

// Calendar, bir aralığın takvimidir.
type Calendar struct {
	Today string    `json:"bugun"` // tabletin saati yanlış olabilir
	Items []CalItem `json:"kayitlar"`
	Notes []CalItem `json:"notlar"` // günsüz notlar
	Known int       `json:"dini_son_yil"`
}

// bugun, sunucunun gününün başıdır.
func (s *Service) bugun() time.Time {
	n := s.now()
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, n.Location())
}

func (s *Service) gun(d string) (time.Time, error) {
	t, err := time.ParseInLocation(gunBicimi, d, s.now().Location())
	if err != nil {
		return t, ErrBadDay
	}
	return t, nil
}

// dogumGunu, doğum gününün o yılki tarihidir. 29 Şubat, artık olmayan yılda 28 Şubat'ta kutlanır.
func dogumGunu(b store.Birthday, yil int, loc *time.Location) time.Time {
	gun := b.Day
	if b.Month == 2 && gun == 29 && time.Date(yil, 2, 29, 0, 0, 0, 0, time.UTC).Month() != time.February {
		gun = 28
	}
	return time.Date(yil, time.Month(b.Month), gun, 0, 0, 0, 0, loc)
}

func yas(b store.Birthday, yil int) int {
	if b.Year == 0 || yil <= b.Year {
		return 0
	}
	return yil - b.Year
}

// Calendar, from ile to (dahil) arasındaki her şeydir: herkesin gördüğü
// tatiller ve doğum günleri, kişinin kendi hatırlatmaları ve notları.
func (s *Service) Calendar(ctx context.Context, u store.User, from, to string) (Calendar, error) {
	c := Calendar{Today: s.bugun().Format(gunBicimi), Items: []CalItem{}, Notes: []CalItem{}, Known: takvim.SonYil}
	ilk, err := s.gun(from)
	if err != nil {
		return c, err
	}
	son, err := s.gun(to)
	if err != nil || son.Before(ilk) || son.Sub(ilk) > enUzakAnim {
		return c, ErrBadDay
	}
	for _, g := range takvim.Arasi(ilk, son) {
		it := CalItem{Day: g.Tarih, Kind: CalReligion, Text: g.TR}
		if g.Tatil {
			it.Kind = CalHoliday
		}
		if u.English() {
			it.Text = g.EN
		}
		c.Items = append(c.Items, it)
	}
	bs, err := s.st.Birthdays(ctx)
	if err != nil {
		return c, err
	}
	for _, b := range bs {
		for y := ilk.Year(); y <= son.Year(); y++ {
			if d := dogumGunu(b, y, ilk.Location()); !d.Before(ilk) && !d.After(son) && y >= b.Year {
				c.Items = append(c.Items, CalItem{Day: d.Format(gunBicimi), Kind: CalBirthday, ID: b.ID, Text: b.Name, Age: yas(b, y), PhotoID: b.PhotoID})
			}
		}
	}
	rs, err := s.st.RemindersBetween(ctx, u.ID, ilk.Unix(), son.AddDate(0, 0, 1).Unix())
	if err != nil {
		return c, err
	}
	for _, r := range rs {
		c.Items = append(c.Items, hatirlatmaKaydi(r, ilk.Location()))
	}
	ns, err := s.st.Notes(ctx, u.ID)
	if err != nil {
		return c, err
	}
	for _, n := range ns {
		it := CalItem{Day: n.Day, Kind: CalNote, ID: n.ID, Text: n.Text}
		switch {
		case n.Day == "":
			c.Notes = append(c.Notes, it)
		case n.Day >= from && n.Day <= to:
			c.Items = append(c.Items, it)
		}
	}
	sort.SliceStable(c.Items, func(i, j int) bool { return c.Items[i].Day < c.Items[j].Day })
	return c, nil
}

// Notebook, kişinin bütün notları ve bekleyen hatırlatmalarıdır.
type Notebook struct {
	Today     string    `json:"bugun"` // tabletin saati yanlış olabilir
	Tomorrow  string    `json:"yarin"`
	Hour      string    `json:"saat"`          // şu an; formdaki saat buna göre önerilir
	Reminders []CalItem `json:"hatirlatmalar"` // en yakını önce
	Notes     []CalItem `json:"notlar"`        // eskiden yeniye
}

func (s *Service) Notebook(ctx context.Context, u store.User) (Notebook, error) {
	bugun := s.bugun()
	nb := Notebook{Today: bugun.Format(gunBicimi), Tomorrow: bugun.AddDate(0, 0, 1).Format(gunBicimi), Hour: s.now().Format(saatBicimi),
		Reminders: []CalItem{}, Notes: []CalItem{}}
	rs, err := s.st.Reminders(ctx, u.ID, store.KindReminder)
	if err != nil {
		return nb, err
	}
	for _, r := range rs {
		nb.Reminders = append(nb.Reminders, hatirlatmaKaydi(r, bugun.Location()))
	}
	ns, err := s.st.Notes(ctx, u.ID)
	if err != nil {
		return nb, err
	}
	for _, n := range ns {
		nb.Notes = append(nb.Notes, CalItem{Day: n.Day, Kind: CalNote, ID: n.ID, Text: n.Text})
	}
	return nb, nil
}

func hatirlatmaKaydi(r store.Reminder, loc *time.Location) CalItem {
	t := time.Unix(r.DueAt, 0).In(loc)
	k := CalItem{Day: t.Format(gunBicimi), Kind: CalReminder, ID: r.ID, Text: r.Text, AllDay: r.AllDay}
	if !r.AllDay {
		k.Hour = t.Format(saatBicimi)
	}
	return k
}

// CalAdd, takvime eklenecek kayıttır.
type CalAdd struct {
	Kind    string `json:"tur"`
	Day     string `json:"gun"` // notta boşsa günsüz
	Hour    string `json:"saat"`
	AllDay  bool   `json:"butun_gun"` // hatırlatma: saati yok, o gün kart olarak durur
	Text    string `json:"yazi"`
	Year    int    `json:"yil"` // doğum yılı, bilinmiyorsa 0
	PhotoID int64  `json:"foto"`
}

// AddToCalendar, doğum günü, hatırlatma ya da not ekler.
func (s *Service) AddToCalendar(ctx context.Context, u store.User, in CalAdd) error {
	text := strings.Join(strings.Fields(in.Text), " ") // kartta ve listede tek parça dursun
	if text == "" {
		return ErrEmptyText
	}
	sinir := maxCalText
	switch in.Kind {
	case CalNote:
		sinir = maxCalNote
	case CalBirthday:
		sinir = maxCalName
	}
	if utf8.RuneCountInString(text) > sinir {
		text = string([]rune(text)[:sinir])
	}
	now := s.now()
	if in.Kind == CalNote && in.Day == "" {
		_, err := s.st.AddNote(ctx, store.Note{UserID: u.ID, Text: text, CreatedAt: now.Unix()})
		return err
	}
	gun, err := s.gun(in.Day)
	if err != nil {
		return err
	}
	switch in.Kind {
	case CalNote:
		_, err = s.st.AddNote(ctx, store.Note{UserID: u.ID, Text: text, Day: in.Day, CreatedAt: now.Unix()})
	case CalReminder:
		due := gun
		if in.AllDay {
			if gun.Before(s.bugun()) {
				return ErrPastDay
			}
		} else {
			saat, e := time.Parse(saatBicimi, in.Hour)
			if e != nil {
				return ErrBadHour
			}
			due = time.Date(gun.Year(), gun.Month(), gun.Day(), saat.Hour(), saat.Minute(), 0, 0, gun.Location())
			if !due.After(now) {
				return ErrPast
			}
		}
		if due.Sub(now) > enUzakAnim {
			return ErrTooFar
		}
		_, err = s.st.AddReminder(ctx, store.Reminder{UserID: u.ID, Kind: store.KindReminder, Text: text, DueAt: due.Unix(), AllDay: in.AllDay, CreatedAt: now.Unix()})
	case CalBirthday:
		if in.Year != 0 && (in.Year < ilkDogumYil || in.Year > now.Year()) {
			return ErrBadYear
		}
		if in.PhotoID != 0 {
			if p, e := s.st.Photo(ctx, in.PhotoID); e != nil || !p.Shared {
				return ErrBadPicture
			}
		}
		_, err = s.st.AddBirthday(ctx, store.Birthday{Name: text, Month: int(gun.Month()), Day: gun.Day(), Year: in.Year,
			PhotoID: in.PhotoID, CreatedBy: u.ID, CreatedAt: now.Unix()})
	default:
		return ErrBadKind
	}
	return err
}

// RemoveFromCalendar, kişinin kendi hatırlatmasını ya da notunu, ya da ortak bir doğum gününü siler.
func (s *Service) RemoveFromCalendar(ctx context.Context, u store.User, kind string, id int64) error {
	ts := s.now().Unix()
	switch kind {
	case CalNote:
		return s.st.DeleteNote(ctx, u.ID, id, ts)
	case CalReminder:
		return s.st.CancelReminder(ctx, u.ID, id, ts)
	case CalBirthday:
		return s.st.DeleteBirthday(ctx, id)
	}
	return ErrBadKind
}

// Greeting, bugünkü bir doğum gününün kişiye gösterilecek kutlamasıdır.
type Greeting struct {
	Title   string
	Lines   []string
	PhotoID int64
}

// Greetings, bugün bu kişiye daha gösterilmemiş kutlamalardır ve gösterildi
// diye işaretler. Aynı güne düşen doğum günleri ayrı ayrı döner.
func (s *Service) Greetings(ctx context.Context, u store.User) ([]Greeting, error) {
	bugun := s.bugun()
	bs, err := s.st.Birthdays(ctx)
	if err != nil {
		return nil, err
	}
	var out []Greeting
	for _, b := range bs {
		if !dogumGunu(b, bugun.Year(), bugun.Location()).Equal(bugun) {
			continue
		}
		ilk, err := s.st.GreetOnce(ctx, u.ID, b.ID, bugun.Year())
		if err != nil {
			return out, err
		}
		if ilk {
			out = append(out, kutlama(u, b, yas(b, bugun.Year())))
		}
	}
	return out, nil
}

func kutlama(u store.User, b store.Birthday, yas int) Greeting {
	g := Greeting{PhotoID: b.PhotoID}
	kendisi := strings.EqualFold(strings.TrimSpace(b.Name), u.Name)
	switch en := u.English(); {
	case kendisi && en:
		g.Title, g.Lines = "🎂 Happy birthday "+b.Name+"!", []string{"I'm so glad you were born."}
	case kendisi:
		g.Title, g.Lines = "🎂 İyi ki doğdun "+b.Name+"!", []string{"Mutlu yıllar, iyi ki varsın."}
	case en:
		g.Title, g.Lines = "🎂 "+b.Name, []string{"It's their birthday today. Don't forget to wish them well!"}
	default:
		g.Title, g.Lines = "🎂 "+b.Name, []string{"Bugün onun doğum günü, kutlamayı unutma!"}
	}
	if yas > 0 {
		if u.English() {
			g.Lines = append(g.Lines, fmt.Sprintf("Turning %d today.", yas))
		} else {
			g.Lines = append(g.Lines, fmt.Sprintf("Bugün %d yaşında.", yas))
		}
	}
	return g
}
