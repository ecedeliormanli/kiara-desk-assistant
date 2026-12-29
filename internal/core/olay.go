package core

import (
	"context"
	"fmt"
	"strings"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/store"
)

// Olay türleri.
const (
	EventTaskAdded    = "gorev_eklendi"
	EventTaskDone     = "gorev_bitti"
	EventTaskReopened = "gorev_geri_acildi"
	EventTaskDeleted  = "gorev_silindi"
	EventLogin        = "giris"
	EventLogout       = "cikis"
	EventRenamed      = "isim_degisti"
	EventKiaraTalked  = "kiara_konustu"
	EventLangChanged  = "dil_degisti"
	EventLookChanged  = "yuz_degisti"
	EventMessageSent  = "mesaj_yollandi" // mesajın kendisi yazılmaz
)

// Log, görevle ilgisi olmayan bir olayı günlüğe yazar ve ekranlara duyurur.
func (s *Service) Log(ctx context.Context, actor store.User, kind, detail, source string) {
	s.log(ctx, actor, store.Event{Kind: kind, Detail: detail, Source: source}, "")
}

// logTask, görev olayını yazar. Kişisel görevin başlığı başkasının ekranına gitmez.
func (s *Service) logTask(ctx context.Context, actor store.User, kind string, t store.Task, detail, source string) {
	e := store.Event{Kind: kind, TaskID: t.ID, Detail: detail, Source: source}
	if !Shared(t.List) {
		e.OnlyFor = t.OwnerID
	}
	s.log(ctx, actor, e, t.List)
}

func (s *Service) log(ctx context.Context, actor store.User, e store.Event, list string) {
	e.TS, e.UserID = s.now().Unix(), actor.ID
	e.DetailEN = EventEnglish(e, actor, list)
	e, err := s.st.AddEvent(ctx, e)
	if err != nil {
		return // günlük yazılamazsa asıl iş bozulmasın
	}
	s.notify.Publish(e)
}

// EventEnglish, Türkçe tutulan olay günlüğü satırının İngilizcesidir. list,
// görevin listesidir; görev olayı değilse ya da görev artık yoksa boştur.
func EventEnglish(e store.Event, actor store.User, list string) string {
	quoted := ""
	if i, j := strings.Index(e.Detail, `"`), strings.LastIndex(e.Detail, `"`); i >= 0 && j > i {
		quoted = e.Detail[i : j+1]
	}
	name := actor.Name
	switch e.Kind {
	case EventTaskAdded:
		whose := "their"
		switch list {
		case store.ListFamily:
			whose = "the family"
		case store.ListShopping:
			whose = "the shopping"
		}
		return fmt.Sprintf("%s added %s to %s list", name, quoted, whose)
	case EventTaskDone:
		if list == store.ListShopping {
			return name + " got " + quoted
		}
		return name + " finished " + quoted
	case EventTaskReopened:
		return name + " reopened " + quoted
	case EventTaskDeleted:
		return name + " deleted " + quoted
	case EventLogin:
		return name + " signed in"
	case EventLogout:
		return name + " signed out"
	case EventRenamed:
		return name + " named their robot " + quoted
	case EventKiaraTalked:
		return name + " talked with " + actor.Assistant
	case EventLangChanged:
		return name + " changed their language"
	case EventMessageSent:
		return name + " sent a family message"
	case EventLookChanged:
		return name + " gave their robot a new look"
	}
	return e.Detail
}
