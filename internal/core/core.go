// Package core, Kiara'nın iş kurallarıdır. Ekran düğmeleri (web), Kiara'nın
// kendisi (akil) ve claude.ai (mcpsrv) aynı fonksiyonları çağırır.
package core

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/store"
)

// Görevin ya da olayın nereden geldiği.
const (
	SourceScreen = "ekran"
	SourceKiara  = "kiara"
	SourceClaude = "claude" // claude.ai bağlayıcısı (MCP)
)

const maxTitleLen = 200

var (
	ErrForbidden  = errors.New("bu görev senin değil")
	ErrEmptyTitle = errors.New("görev boş olamaz")
	ErrBadList    = errors.New("bilinmeyen liste")
	ErrBadName    = errors.New("isim 1 ile 20 harf arası olmalı")
	ErrBadLang    = errors.New("dil tr ya da en olmalı")
	ErrNotFound   = store.ErrNotFound
)

// Notifier, olay olunca açık ekranlara haber verir (web'de SSE).
type Notifier interface {
	Publish(e store.Event)
}

type nopNotifier struct{}

func (nopNotifier) Publish(store.Event) {}

type Service struct {
	st     *store.Store
	notify Notifier
	now    func() time.Time
}

func New(st *store.Store, n Notifier) *Service {
	if n == nil {
		n = nopNotifier{}
	}
	return &Service{st: st, notify: n, now: time.Now}
}

// SetClock testler için saati değiştirir.
func (s *Service) SetClock(f func() time.Time) { s.now = f }

func (s *Service) Store() *store.Store { return s.st }

// Shared, herkesin görüp değiştirdiği liste mi.
func Shared(list string) bool { return list == store.ListFamily || list == store.ListShopping }

func canTouch(actor store.User, t store.Task) bool {
	return Shared(t.List) || t.OwnerID == actor.ID
}

// AddTask, kişisel (kisisel), aile (aile) ya da alışveriş (alisveris) listesine ekler.
func (s *Service) AddTask(ctx context.Context, actor store.User, list, title, source string) (store.Task, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return store.Task{}, ErrEmptyTitle
	}
	if utf8.RuneCountInString(title) > maxTitleLen {
		r := []rune(title)
		title = string(r[:maxTitleLen])
	}
	t := store.Task{List: list, Title: title, CreatedBy: actor.ID, Source: source, CreatedAt: s.now().Unix()}
	switch list {
	case store.ListPersonal:
		t.OwnerID = actor.ID
	case store.ListFamily, store.ListShopping:
	default:
		return store.Task{}, ErrBadList
	}
	t, err := s.st.AddTask(ctx, t)
	if err != nil {
		return t, err
	}
	s.logTask(ctx, actor, EventTaskAdded, t, fmt.Sprintf("%s, %s listesine \"%s\" ekledi", actor.Name, listName(list), title), source)
	return t, nil
}

// SetDone görevi tikler ya da tiki kaldırır.
func (s *Service) SetDone(ctx context.Context, actor store.User, id int64, done bool, source string) error {
	t, err := s.TaskFor(ctx, actor, id)
	if err != nil {
		return err
	}
	if done == (t.DoneAt != 0) {
		return nil // zaten öyle
	}
	if done {
		if err := s.st.SetDone(ctx, id, s.now().Unix(), actor.ID); err != nil {
			return err
		}
		detail := fmt.Sprintf("%s \"%s\" görevini bitirdi", actor.Name, t.Title)
		if t.List == store.ListShopping {
			detail = fmt.Sprintf("%s alışverişten \"%s\" aldı", actor.Name, t.Title)
		}
		s.logTask(ctx, actor, EventTaskDone, t, detail, source)
		return nil
	}
	if err := s.st.SetDone(ctx, id, 0, 0); err != nil {
		return err
	}
	s.logTask(ctx, actor, EventTaskReopened, t, fmt.Sprintf("%s \"%s\" görevini geri açtı", actor.Name, t.Title), source)
	return nil
}

// TaskFor, kişinin dokunabileceği bir görevi getirir (kendi listesi ya da ortak listeler).
func (s *Service) TaskFor(ctx context.Context, actor store.User, id int64) (store.Task, error) {
	t, err := s.st.Task(ctx, id)
	if err != nil {
		return t, err
	}
	if !canTouch(actor, t) {
		return store.Task{}, ErrForbidden
	}
	return t, nil
}

func (s *Service) DeleteTask(ctx context.Context, actor store.User, id int64, source string) error {
	t, err := s.TaskFor(ctx, actor, id)
	if err != nil {
		return err
	}
	if err := s.st.DeleteTask(ctx, id, s.now().Unix()); err != nil {
		return err
	}
	s.logTask(ctx, actor, EventTaskDeleted, t, fmt.Sprintf("%s \"%s\" görevini sildi", actor.Name, t.Title), source)
	return nil
}

// SetAssistantName, kişinin robota verdiği ismi değiştirir (biri için "Kiara",
// öbürü için "Robin").
func (s *Service) SetAssistantName(ctx context.Context, actor store.User, name string) (string, error) {
	name = strings.Join(strings.Fields(name), " ")
	if n := utf8.RuneCountInString(name); n < 1 || n > 20 {
		return "", ErrBadName
	}
	if err := s.st.SetAssistant(ctx, actor.ID, name); err != nil {
		return "", err
	}
	s.Log(ctx, actor, EventRenamed, fmt.Sprintf("%s robotuna \"%s\" adını verdi", actor.Name, name), SourceScreen)
	return name, nil
}

// SetLang, kişinin dilini değiştirir: sayfalar, kartlar, araçlar ve Kiara'nın
// cevapları bu dilde olur.
func (s *Service) SetLang(ctx context.Context, actor store.User, lang string) (string, error) {
	if lang != store.LangTR && lang != store.LangEN {
		return "", ErrBadLang
	}
	if err := s.st.SetLang(ctx, actor.ID, lang); err != nil {
		return "", err
	}
	s.Log(ctx, actor, EventLangChanged, fmt.Sprintf("%s dilini %s yaptı", actor.Name, lang), SourceScreen)
	return lang, nil
}

// MarkSeen, "yeni eklenenler" sayacını sıfırlar.
func (s *Service) MarkSeen(ctx context.Context, actor store.User) error {
	return s.st.SetLastSeen(ctx, actor.ID, s.now().Unix())
}

// BoardTask, ekranda gösterilecek görevdir.
type BoardTask struct {
	store.Task
	CreatedByName string `json:"created_by_name"`
	Carried       bool   `json:"carried"` // dünden kalan
	New           bool   `json:"new"`     // son bakıştan beri başkası ekledi
}

type Board struct {
	Date     string      `json:"date"` // 2026-12-21
	Personal []BoardTask `json:"personal"`
	Family   []BoardTask `json:"family"`
	Shopping []BoardTask `json:"shopping"` // günün görevlerinden sayılmaz
	NewCount int         `json:"new_count"`
}

// StartOfDay, t'nin yerel saatle gece yarısıdır.
func StartOfDay(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

// Board, kullanıcının o anki panosudur: bitmemiş her şey + bugün bitenler.
func (s *Service) Board(ctx context.Context, actor store.User) (Board, error) {
	now := s.now()
	today := StartOfDay(now).Unix()
	users, err := s.st.Users(ctx)
	if err != nil {
		return Board{}, err
	}
	names := map[int64]string{}
	lastSeen := int64(0)
	for _, u := range users {
		names[u.ID] = u.Name
		if u.ID == actor.ID {
			lastSeen = u.LastSeen
		}
	}
	tasks, err := s.st.VisibleTasks(ctx, actor.ID, today)
	if err != nil {
		return Board{}, err
	}
	b := Board{Date: now.Format("2006-01-02"), Personal: []BoardTask{}, Family: []BoardTask{}, Shopping: []BoardTask{}}
	for _, t := range tasks {
		bt := BoardTask{
			Task:          t,
			CreatedByName: names[t.CreatedBy],
			Carried:       t.DoneAt == 0 && t.CreatedAt < today,
			New:           t.CreatedBy != actor.ID && t.CreatedAt > lastSeen,
		}
		if t.List == store.ListShopping {
			bt.Carried, bt.New = false, false
			b.Shopping = append(b.Shopping, bt)
			continue
		}
		if bt.New {
			b.NewCount++
		}
		if t.List == store.ListFamily {
			b.Family = append(b.Family, bt)
		} else {
			b.Personal = append(b.Personal, bt)
		}
	}
	return b, nil
}

func listName(l string) string {
	switch l {
	case store.ListFamily:
		return "aile"
	case store.ListShopping:
		return "alışveriş"
	}
	return "kendi"
}
