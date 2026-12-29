package core

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/store"
)

type rec struct{ events []store.Event }

func (r *rec) Publish(e store.Event) { r.events = append(r.events, e) }

func setup(t *testing.T) (*Service, *rec, store.User, store.User, *time.Time) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "k.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	ctx := context.Background()
	efe, _ := st.AddUser(ctx, "Efe", "#e91e63", "x")
	deniz, _ := st.AddUser(ctx, "Deniz", "#3f51b5", "x")
	r := &rec{}
	s := New(st, r)
	loc := time.FixedZone("TR", 3*3600)
	now := time.Date(2026, 12, 20, 21, 0, 0, 0, loc)
	s.SetClock(func() time.Time { return now })
	return s, r, efe, deniz, &now
}

func TestCarriedAndDoneToday(t *testing.T) {
	s, _, efe, _, now := setup(t)
	ctx := context.Background()
	old, _ := s.AddTask(ctx, efe, store.ListPersonal, "dünkü iş", SourceScreen)
	finished, _ := s.AddTask(ctx, efe, store.ListPersonal, "dün biten", SourceScreen)
	if err := s.SetDone(ctx, efe, finished.ID, true, SourceScreen); err != nil {
		t.Fatal(err)
	}
	*now = now.Add(5 * time.Hour) // ertesi gün 02:00
	fresh, _ := s.AddTask(ctx, efe, store.ListPersonal, "bugünkü iş", SourceScreen)

	b, err := s.Board(ctx, efe)
	if err != nil {
		t.Fatal(err)
	}
	got := map[int64]BoardTask{}
	for _, bt := range b.Personal {
		got[bt.ID] = bt
	}
	if _, ok := got[finished.ID]; ok {
		t.Error("dün biten görev bugün görünmemeli")
	}
	if !got[old.ID].Carried {
		t.Error("dünkü bitmemiş iş 'dünden kalan' olmalı")
	}
	if got[fresh.ID].Carried {
		t.Error("bugünkü iş 'dünden kalan' olmamalı")
	}
}

func TestNewForOthersAndSeen(t *testing.T) {
	s, _, efe, deniz, now := setup(t)
	ctx := context.Background()
	if _, err := s.AddTask(ctx, efe, store.ListFamily, "süt al", SourceScreen); err != nil {
		t.Fatal(err)
	}
	b, _ := s.Board(ctx, deniz)
	if b.NewCount != 1 || !b.Family[0].New {
		t.Fatalf("Deniz için 1 yeni görev bekleniyordu: %+v", b)
	}
	if b2, _ := s.Board(ctx, efe); b2.NewCount != 0 {
		t.Error("kendi eklediğin görev 'yeni' sayılmamalı")
	}
	*now = now.Add(time.Minute)
	if err := s.MarkSeen(ctx, deniz); err != nil {
		t.Fatal(err)
	}
	if b, _ := s.Board(ctx, deniz); b.NewCount != 0 {
		t.Error("gördüm dedikten sonra yeni kalmamalı")
	}
}

func TestPermissions(t *testing.T) {
	s, r, efe, deniz, _ := setup(t)
	ctx := context.Background()
	mine, _ := s.AddTask(ctx, efe, store.ListPersonal, "gizli iş", SourceScreen)
	if err := s.SetDone(ctx, deniz, mine.ID, true, SourceScreen); err != ErrForbidden {
		t.Errorf("Deniz Efe'nin kişisel görevini tikleyememeli, hata: %v", err)
	}
	if b, _ := s.Board(ctx, deniz); len(b.Personal) != 0 {
		t.Error("Deniz Efe'nin kişisel görevini görmemeli")
	}
	fam, _ := s.AddTask(ctx, efe, store.ListFamily, "çöpü at", SourceScreen)
	if err := s.SetDone(ctx, deniz, fam.ID, true, SourceScreen); err != nil {
		t.Errorf("aile görevini herkes tikleyebilmeli: %v", err)
	}
	if err := s.DeleteTask(ctx, deniz, fam.ID, SourceScreen); err != nil {
		t.Fatal(err)
	}
	if len(r.events) != 4 {
		t.Errorf("4 olay bekleniyordu, %d geldi", len(r.events))
	}
	if _, err := s.AddTask(ctx, efe, "baska", "x", SourceScreen); err != ErrBadList {
		t.Error("bilinmeyen liste reddedilmeli")
	}
	if _, err := s.AddTask(ctx, efe, store.ListPersonal, "   ", SourceScreen); err != ErrEmptyTitle {
		t.Error("boş görev reddedilmeli")
	}
}

func TestAssistantName(t *testing.T) {
	s, _, efe, deniz, _ := setup(t)
	ctx := context.Background()
	if efe.Assistant != store.DefaultAssistant {
		t.Fatalf("varsayılan isim Kiara olmalı, %q geldi", efe.Assistant)
	}
	if _, err := s.SetAssistantName(ctx, deniz, "  Pırıl   Robot "); err != nil {
		t.Fatal(err)
	}
	u, _ := s.Store().User(ctx, deniz.ID)
	if u.Assistant != "Pırıl Robot" {
		t.Errorf("isim kaydedilmedi/temizlenmedi: %q", u.Assistant)
	}
	if e, _ := s.Store().User(ctx, efe.ID); e.Assistant != "Kiara" {
		t.Error("Deniz'in değişikliği Efe'yi etkilememeli")
	}
	if _, err := s.SetAssistantName(ctx, deniz, "   "); err != ErrBadName {
		t.Error("boş isim reddedilmeli")
	}
	if _, err := s.SetAssistantName(ctx, deniz, "çokçokçokçokçokuzunbirisim"); err != ErrBadName {
		t.Error("çok uzun isim reddedilmeli")
	}
}

func TestSetLook(t *testing.T) {
	s, r, efe, _, _ := setup(t)
	ctx := context.Background()
	got, err := s.SetLook(ctx, efe, Look{
		EyeColor: "#ff69b4", EyeShape: "badem", Lashes: true,
		Accessories: []Accessory{{Kind: "toka-fiyonk", Color: "#e91e63"}, {Kind: "papyon", Color: "#ff2d78"}, {Kind: "toka-kalp"}, {Kind: "gozluk-yuvarlak"}},
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Accessories) != 3 || got.Accessories[1].Kind != "papyon" || got.Accessories[2].Kind != "gozluk-yuvarlak" {
		t.Fatalf("aynı yuvaya iki toka takılmamalı: %+v", got.Accessories)
	}
	u, _ := s.Store().User(ctx, efe.ID)
	b, _ := json.Marshal(u)
	if !strings.Contains(string(b), `"gorunum":{"goz_rengi":"#ff69b4"`) {
		t.Fatalf("kayıt: %s", b)
	}
	if r.events[len(r.events)-1].Kind != EventLookChanged {
		t.Fatal("olay yazılmadı")
	}
	for _, bad := range []Look{{EyeColor: "red"}, {EyeShape: "üçgen"}, {Accessories: []Accessory{{Kind: "füze"}}}} {
		if _, err := s.SetLook(ctx, efe, bad, ""); !errors.Is(err, ErrBadLook) {
			t.Fatalf("%+v kabul edilmemeli", bad)
		}
	}
	// yeni kullanıcı: boş görünüm
	nb, _ := json.Marshal(store.User{})
	if !strings.Contains(string(nb), `"gorunum":{}`) {
		t.Fatalf("boş görünüm: %s", nb)
	}
}

func TestLang(t *testing.T) {
	s, _, efe, deniz, _ := setup(t)
	ctx := context.Background()
	st := s.Store()
	st.SetDefaultEnglish("Efe")
	if u, _ := st.User(ctx, efe.ID); u.Lang != store.LangEN {
		t.Fatalf("Efe İngilizce başlamalı: %q", u.Lang)
	}
	if u, _ := st.User(ctx, deniz.ID); u.Lang != store.LangTR {
		t.Fatalf("Deniz Türkçe başlamalı: %q", u.Lang)
	}
	if _, err := s.SetLang(ctx, efe, "tr"); err != nil {
		t.Fatal(err)
	}
	if u, _ := st.User(ctx, efe.ID); u.Lang != store.LangTR {
		t.Fatal("Efe'nin seçimi varsayılanı geçmeli")
	}
	if _, err := s.SetLang(ctx, efe, "de"); err != ErrBadLang {
		t.Fatal("bilinmeyen dil reddedilmeli")
	}
	us, _ := st.Users(ctx)
	if us[0].Lang != store.LangTR || us[1].Lang != store.LangTR {
		t.Fatalf("Users dilleri: %+v", us)
	}
}

// Alışveriş listesi ortaktır ama günün görevlerine ve "yeni" sayacına karışmaz.
func TestAlisveris(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()
	efe, _ := st.AddUser(ctx, "Efe", "#ff70b5", "x")
	deniz, _ := st.AddUser(ctx, "Deniz", "#35c8ff", "x")
	s := New(st, nil)
	sut, err := s.AddTask(ctx, efe, store.ListShopping, "Süt", SourceScreen)
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.Board(ctx, deniz)
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Shopping) != 1 || len(b.Family)+len(b.Personal) != 0 || b.NewCount != 0 {
		t.Fatalf("%+v", b)
	}
	if err := s.SetDone(ctx, deniz, sut.ID, true, SourceScreen); err != nil {
		t.Fatal(err)
	}
	es, _ := st.RecentEvents(ctx, 1)
	if es[0].Detail != `Deniz alışverişten "Süt" aldı` {
		t.Fatal(es[0].Detail)
	}
}

// Kişisel görevin olayı sadece sahibine, ortak listelerinki herkese gider.
func TestOlayKime(t *testing.T) {
	s, r, efe, deniz, _ := setup(t)
	ctx := context.Background()
	gizli, _ := s.AddTask(ctx, deniz, store.ListPersonal, "sürpriz", SourceScreen)
	s.DeleteTask(ctx, deniz, gizli.ID, SourceScreen)
	s.AddTask(ctx, efe, store.ListFamily, "ekmek", SourceScreen)
	s.AddTask(ctx, efe, store.ListShopping, "süt", SourceScreen)
	for i, want := range []struct {
		kime int64
		en   string
	}{
		{deniz.ID, `Deniz added "sürpriz" to their list`},
		{deniz.ID, `Deniz deleted "sürpriz"`},
		{0, `Efe added "ekmek" to the family list`},
		{0, `Efe added "süt" to the shopping list`},
	} {
		if e := r.events[i]; e.OnlyFor != want.kime || e.DetailEN != want.en {
			t.Errorf("%d: %+v", i, e)
		}
	}
}
