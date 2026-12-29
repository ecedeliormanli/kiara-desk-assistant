package akil

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/core"
	"github.com/ecedeliormanli/kiara-desk-assistant/internal/store"
)

// fakeLLM, sırayla önceden yazılmış cevapları verir. Gerçek API'ye hiç gitmez.
type fakeLLM struct {
	replies   []Reply
	calls     int
	tools     [][]string // her çağrıda modele tanıtılan araç adları
	systems   []string
	histories [][]Turn
	err       error
}

func (f *fakeLLM) Next(ctx context.Context, system string, tools []Tool, history []Turn) (Reply, error) {
	f.systems = append(f.systems, system)
	var names []string
	for _, t := range tools {
		names = append(names, t.Name)
	}
	f.tools = append(f.tools, names)
	f.histories = append(f.histories, append([]Turn(nil), history...))
	if f.err != nil {
		return Reply{}, f.err
	}
	if f.calls >= len(f.replies) {
		return Reply{Turn: Turn{Role: "assistant", Text: "bitti"}}, nil
	}
	r := f.replies[f.calls]
	f.calls++
	return r, nil
}

func text(s string) Reply {
	return Reply{Turn: Turn{Role: "assistant", Text: s}, InputTokens: 1000, OutputTokens: 100}
}

func call(name string, in any) Reply {
	b, _ := json.Marshal(in)
	return Reply{Turn: Turn{Role: "assistant", Calls: []ToolCall{{ID: "c1", Name: name, Input: b}}}, WantsTools: true,
		InputTokens: 1000, OutputTokens: 100}
}

type shown struct {
	user  int64
	mode  string
	title string
	lines []string
}

type fakeFace struct{ shows []shown }

func (f *fakeFace) Show(userID int64, mode, title string, lines []string, secs int) {
	f.shows = append(f.shows, shown{userID, mode, title, lines})
}

func (f *fakeFace) last() shown { return f.shows[len(f.shows)-1] }

type env struct {
	svc        *core.Service
	efe, deniz store.User
	face       *fakeFace
	now        *time.Time
}

func setup(t *testing.T, llm LLM) (*Brain, env) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "k.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	ctx := context.Background()
	e, _ := st.AddUser(ctx, "Efe", "#e91e63", "x")
	n, _ := st.AddUser(ctx, "Deniz", "#d98ba6", "x")
	st.SetAssistant(ctx, n.ID, "Boncuk")
	efe, _ := st.User(ctx, e.ID)
	deniz, _ := st.User(ctx, n.ID)
	svc := core.New(st, nil)
	loc := time.FixedZone("TR", 3*3600)
	now := time.Date(2026, 12, 24, 22, 0, 0, 0, loc)
	svc.SetClock(func() time.Time { return now })
	face := &fakeFace{}
	b := New(svc, llm, face)
	b.SetClock(func() time.Time { return now })
	return b, env{svc, efe, deniz, face, &now}
}

func TestAddTaskThroughTool(t *testing.T) {
	llm := &fakeLLM{replies: []Reply{
		call(ToolAdd, map[string]string{"liste": "aile", "baslik": "Süt al"}),
		text("Ekledim! Süt bitmesin 🥛"),
	}}
	b, e := setup(t, llm)
	ctx := context.Background()
	a, err := b.Ask(ctx, e.deniz, "evin sütü bitti, ekle")
	if err != nil {
		t.Fatal(err)
	}
	if a.Text != "Ekledim! Süt bitmesin 🥛" || a.Confirm != nil {
		t.Fatalf("cevap: %+v", a)
	}
	board, _ := e.svc.Board(ctx, e.efe)
	if len(board.Family) != 1 || board.Family[0].Title != "Süt al" || board.Family[0].Source != core.SourceKiara {
		t.Fatalf("aile listesi: %+v", board.Family)
	}
	// yüz: önce düşündü, sonra cevabı Deniz'in kendi yüzünde, robotunun adıyla gösterdi
	if e.face.shows[0].mode != "dusunuyor" || e.face.last().mode != "gosteriyor" ||
		e.face.last().user != e.deniz.ID || e.face.last().title != "Boncuk" {
		t.Fatalf("yüz: %+v", e.face.shows)
	}
	if !strings.Contains(llm.systems[0], "Sen Boncuk'sın") || !strings.Contains(llm.systems[0], "Deniz ile konuşuyorsun") {
		t.Fatalf("sistem: %s", llm.systems[0])
	}
}

func TestDeleteNeedsConfirmation(t *testing.T) {
	b, e := setup(t, nil)
	ctx := context.Background()
	task, _ := e.svc.AddTask(ctx, e.efe, store.ListPersonal, "Kitap oku", core.SourceScreen)
	b.llm = &fakeLLM{replies: []Reply{
		call(ToolDelete, map[string]int64{"id": task.ID}),
		text("Ekrandan onaylar mısın?"),
	}}
	a, err := b.Ask(ctx, e.efe, "kitap okumayı sil")
	if err != nil {
		t.Fatal(err)
	}
	if a.Confirm == nil || a.Confirm.TaskID != task.ID || a.Confirm.Title != "Kitap oku" {
		t.Fatalf("onay yok: %+v", a)
	}
	if _, err := e.svc.Store().Task(ctx, task.ID); err != nil {
		t.Fatal("onaysız silindi")
	}
	// başkası Efe'nin onayına basamaz; yanlış numara da olmaz
	if _, err := b.Confirm(ctx, e.deniz, task.ID, true); !errors.Is(err, ErrNoAsk) {
		t.Fatalf("Deniz onayladı: %v", err)
	}
	if _, err := b.Confirm(ctx, e.efe, task.ID+1, true); !errors.Is(err, ErrNoAsk) {
		t.Fatalf("yanlış numara: %v", err)
	}
	a, err = b.Confirm(ctx, e.efe, task.ID, true)
	if err != nil || a.Text != "Sildim: Kitap oku" {
		t.Fatalf("%+v %v", a, err)
	}
	if _, err := e.svc.Store().Task(ctx, task.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatal("silinmedi")
	}
	if _, err := b.Confirm(ctx, e.efe, task.ID, true); !errors.Is(err, ErrNoAsk) {
		t.Fatal("ikinci onay")
	}
}

func TestCannotTouchOthersPersonalTask(t *testing.T) {
	b, e := setup(t, nil)
	ctx := context.Background()
	task, _ := e.svc.AddTask(ctx, e.efe, store.ListPersonal, "Efe'nin işi", core.SourceScreen)
	llm := &fakeLLM{replies: []Reply{
		call(ToolDone, map[string]int64{"id": task.ID}),
		call(ToolDelete, map[string]int64{"id": task.ID}),
		text("Olmadı"),
	}}
	b.llm = llm
	a, err := b.Ask(ctx, e.deniz, "ablamın işini bitir")
	if err != nil {
		t.Fatal(err)
	}
	if a.Confirm != nil {
		t.Fatal("başkasının görevi için onay soruldu")
	}
	got, _ := e.svc.Store().Task(ctx, task.ID)
	if got.DoneAt != 0 {
		t.Fatal("Deniz, Efe'nin kişisel görevini bitirdi")
	}
}

func TestShowToolSkipsAnswerCard(t *testing.T) {
	llm := &fakeLLM{replies: []Reply{
		call(ToolShow, map[string]any{"baslik": "Bugün", "satirlar": []string{"Süt al", "Kitap oku"}}),
		text("Ekrana koydum!"),
	}}
	b, e := setup(t, llm)
	if _, err := b.Ask(context.Background(), e.efe, "bugünü göster"); err != nil {
		t.Fatal(err)
	}
	l := e.face.last()
	if l.title != "Bugün" || len(l.lines) != 2 || l.user != e.efe.ID {
		t.Fatalf("yüz: %+v", e.face.shows)
	}
}

func TestModelErrorLeavesNoHalfConversation(t *testing.T) {
	llm := &fakeLLM{err: errors.New("ağ yok")}
	b, e := setup(t, llm)
	ctx := context.Background()
	if _, err := b.Ask(ctx, e.efe, "merhaba"); err == nil {
		t.Fatal("hata beklendi")
	}
	if got := len(b.convs[e.efe.ID].turns); got != 0 {
		t.Fatalf("yarım konuşma kaldı: %d", got)
	}
	if e.face.last().mode != "bos" {
		t.Fatalf("yüz düşünür halde kaldı: %+v", e.face.last())
	}
}

func TestToolLoopIsBounded(t *testing.T) {
	var rs []Reply
	for i := 0; i < 20; i++ {
		rs = append(rs, call(ToolList, map[string]any{}))
	}
	b, e := setup(t, &fakeLLM{replies: rs})
	a, err := b.Ask(context.Background(), e.efe, "döngü")
	if err != nil || !strings.Contains(a.Text, "karıştı") {
		t.Fatalf("%+v %v", a, err)
	}
	if got := len(b.convs[e.efe.ID].turns); got != 0 {
		t.Fatalf("konuşma temizlenmedi: %d", got)
	}
}

func TestDailyLimitAndMonthlyBudget(t *testing.T) {
	llm := &fakeLLM{}
	b, e := setup(t, llm)
	b.SetLimits(Limits{MonthlyUSD: 3, DailyMessages: 2, Unlimited: UnlimitedNames("Efe")})
	ctx := context.Background()
	for i := 0; i < 2; i++ {
		if a, _ := b.Ask(ctx, e.deniz, "selam"); a.Text != "bitti" {
			t.Fatalf("%d. mesaj: %q", i, a.Text)
		}
	}
	a, _ := b.Ask(ctx, e.deniz, "selam")
	if !strings.Contains(a.Text, "Bugünlük") {
		t.Fatalf("günlük sınır çalışmadı: %q", a.Text)
	}
	if llm.calls != 0 && len(llm.systems) != 2 {
		t.Fatalf("sınırdayken model çağrıldı: %d", len(llm.systems))
	}
	// Efe sınırsız
	for i := 0; i < 3; i++ {
		if a, _ := b.Ask(ctx, e.efe, "selam"); a.Text != "bitti" {
			t.Fatalf("Efe %d: %q", i, a.Text)
		}
	}
	// ertesi gün Deniz yine konuşabilir
	*e.now = e.now.Add(24 * time.Hour)
	if a, _ := b.Ask(ctx, e.deniz, "selam"); a.Text != "bitti" {
		t.Fatalf("ertesi gün: %q", a.Text)
	}
	// aylık bütçe dolunca herkes durur (Efe de)
	e.svc.Store().AddUsage(ctx, store.Usage{Day: dayKey(*e.now), UserID: e.efe.ID, OutputTokens: 6_000_000})
	if c, _ := b.MonthCost(ctx); c < 3 {
		t.Fatalf("harcama %.2f", c)
	}
	if a, _ := b.Ask(ctx, e.efe, "selam"); !strings.Contains(a.Text, "Bu ayki") {
		t.Fatalf("bütçe freni çalışmadı: %q", a.Text)
	}
	// ay dönünce sıfırlanır
	*e.now = time.Date(2027, 1, 1, 9, 0, 0, 0, e.now.Location())
	if a, _ := b.Ask(ctx, e.efe, "selam"); a.Text != "bitti" {
		t.Fatalf("yeni ay: %q", a.Text)
	}
}

func TestTokensAreRecorded(t *testing.T) {
	llm := &fakeLLM{replies: []Reply{call(ToolList, map[string]any{}), text("Boş!")}}
	b, e := setup(t, llm)
	ctx := context.Background()
	b.Ask(ctx, e.efe, "neler var")
	us, _ := e.svc.Store().UsageSince(ctx, dayKey(*e.now))
	if len(us) != 1 || us[0].Messages != 1 || us[0].InputTokens != 2000 || us[0].OutputTokens != 200 {
		t.Fatalf("kayıt: %+v", us)
	}
}

type fakeGH struct{}

func (fakeGH) Summary(context.Context) (string, error) { return "Açık PR'lar (1)", nil }

// Boş -github-kisi "herkes" demek değildir: kimseye GitHub aracı verilmez.
func TestGitHubWithoutOwner(t *testing.T) {
	for _, kisi := range []string{"", "  "} {
		b, e := setup(t, &fakeLLM{})
		b.SetGitHub(fakeGH{}, kisi)
		for _, u := range []store.User{e.efe, e.deniz, {}} {
			if b.canSeeGitHub(u) {
				t.Fatalf("%q ayarıyla %q GitHub'ı gördü", kisi, u.Name)
			}
		}
	}
}

func TestGitHubOnlyForOwner(t *testing.T) {
	llm := &fakeLLM{replies: []Reply{call(ToolGitHub, map[string]any{}), text("1 PR var")}}
	b, e := setup(t, llm)
	b.SetGitHub(fakeGH{}, "Efe")
	ctx := context.Background()
	if _, err := b.Ask(ctx, e.efe, "github'da ne var"); err != nil {
		t.Fatal(err)
	}
	if !contains(llm.tools[0], ToolGitHub) {
		t.Fatal("Efe'ye GitHub aracı verilmedi")
	}
	// Deniz'e araç hiç tanıtılmaz; model yine de çağırırsa hata döner
	llm2 := &fakeLLM{replies: []Reply{call(ToolGitHub, map[string]any{}), text("O işlere Efe bakıyor")}}
	b.llm = llm2
	b.Ask(ctx, e.deniz, "github'da ne var")
	if contains(llm2.tools[0], ToolGitHub) {
		t.Fatal("Deniz'e GitHub aracı verildi")
	}
	if !strings.Contains(llm2.systems[0], "sadece Efe bakıyor") {
		t.Fatal("sistem mesajında yönlendirme yok")
	}
	res := b.convs[e.deniz.ID].turns[2].Results[0]
	if !res.IsError {
		t.Fatalf("Deniz GitHub bilgisini aldı: %+v", res)
	}
}

func contains(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}

// Sistem mesajı bir konuşma boyunca değişmemeli: Claude eski düşünme
// bloklarını ancak aynı sistem mesajıyla kabul eder (gerçek hata, 2026-12-25).
func TestSystemPromptStableWithinConversation(t *testing.T) {
	llm := &fakeLLM{replies: []Reply{text("Merhaba!"), text("Saat ilerledi")}}
	b, e := setup(t, llm)
	ctx := context.Background()
	b.Ask(ctx, e.efe, "selam")
	*e.now = e.now.Add(3 * time.Minute)
	b.Ask(ctx, e.efe, "saat kaç")
	if len(llm.systems) != 2 || llm.systems[0] != llm.systems[1] {
		t.Fatalf("sistem mesajı değişti:\n%s\n---\n%s", llm.systems[0], llm.systems[1])
	}
	h := llm.histories[1]
	if !strings.HasPrefix(h[len(h)-1].Text, "(Saat 22:03) saat kaç") {
		t.Fatalf("saat mesaja yazılmadı: %q", h[len(h)-1].Text)
	}
	// 10 dakika susunca yeni konuşma, yeni sistem mesajı olabilir
	*e.now = e.now.Add(15 * time.Minute)
	b.Ask(ctx, e.efe, "yine ben")
	if len(llm.histories[2]) != 1 {
		t.Fatalf("eski konuşma sürdü: %d sıra", len(llm.histories[2]))
	}
}

func TestModelErrorResetsWholeConversation(t *testing.T) {
	llm := &fakeLLM{replies: []Reply{text("Merhaba!")}}
	b, e := setup(t, llm)
	ctx := context.Background()
	b.Ask(ctx, e.efe, "selam")
	llm.err = errors.New("400 geçersiz imza")
	if _, err := b.Ask(ctx, e.efe, "ikinci"); err == nil {
		t.Fatal("hata beklendi")
	}
	llm.err = nil
	b.Ask(ctx, e.efe, "üçüncü")
	if got := len(llm.histories[len(llm.histories)-1]); got != 1 {
		t.Fatalf("hatadan sonra eski konuşma gönderildi: %d sıra", got)
	}
}

func TestEnglishForChosenUsers(t *testing.T) {
	llm := &fakeLLM{}
	b, e := setup(t, llm)
	ctx := context.Background()
	e.efe.Lang = store.LangEN
	b.Ask(ctx, e.efe, "selam")
	b.Ask(ctx, e.deniz, "selam")
	if !strings.Contains(llm.systems[0], "HER ZAMAN İngilizce") || !strings.Contains(llm.systems[0], "translate et") {
		t.Fatalf("Efe İngilizce değil: %s", llm.systems[0])
	}
	if strings.Contains(llm.systems[1], "İngilizce") || !strings.Contains(llm.systems[1], "Türkçe konuş") {
		t.Fatalf("Deniz Türkçe değil: %s", llm.systems[1])
	}
	if !strings.Contains(llm.systems[0], "HER SEFERİNDE "+ToolList) {
		t.Fatal("listeye yeniden bakma kuralı yok")
	}
	// Efe dilini Türkçe yapınca konuşma baştan, Türkçe başlar.
	e.efe.Lang = store.LangTR
	b.Ask(ctx, e.efe, "selam")
	last := llm.systems[len(llm.systems)-1]
	if !strings.Contains(last, "Türkçe konuş") || len(llm.histories[len(llm.histories)-1]) != 1 {
		t.Fatalf("dil değişince konuşma sıfırlanmadı: %s", last)
	}
}

func TestGorevAdi(t *testing.T) {
	for _, c := range []struct{ baslik, mesaj, want string }{
		{"Su ekle", "su ekle", "Su"},
		{"Süt almayı ekle", "süt almayı ekle.", "Süt al"},
		{"kalem almayi ekle", "kalem almayi ekle", "kalem al"},
		{"Elmayı ekle", "elmayı ekle", "Elmayı"},
		{"Add milk", "add milk", "milk"},
		{"Süt al", "süt almayı ekle", "Süt al"},
		{"Siteye link ekle", "listeme siteye link ekle diye yaz", "Siteye link ekle"},
		{"Ekle", "ekle", "Ekle"},
	} {
		if got := gorevAdi(c.baslik, c.mesaj); got != c.want {
			t.Errorf("%q / %q: %q, beklenen %q", c.baslik, c.mesaj, got, c.want)
		}
	}
}

// Onay cevabı kişinin dilindedir; konuşma bitince eski onayın notu yenisine taşmaz.
func TestOnayDiliVeNotu(t *testing.T) {
	b, e := setup(t, nil)
	ctx := context.Background()
	e.efe.Lang = store.LangEN
	task, _ := e.svc.AddTask(ctx, e.efe, store.ListPersonal, "Read", core.SourceScreen)
	llm := &fakeLLM{replies: []Reply{call(ToolDelete, map[string]int64{"id": task.ID}), text("Confirm?"), text("Hi!")}}
	b.llm = llm
	now := time.Now()
	b.SetClock(func() time.Time { return now })
	if _, err := b.Ask(ctx, e.efe, "delete read"); err != nil {
		t.Fatal(err)
	}
	if a, err := b.Confirm(ctx, e.efe, task.ID, false); err != nil || a.Text != "Okay, I kept it." {
		t.Fatalf("%+v %v", a, err)
	}
	now = now.Add(convIdle + time.Minute)
	if _, err := b.Ask(ctx, e.efe, "hello"); err != nil {
		t.Fatal(err)
	}
	if h := llm.histories[len(llm.histories)-1]; len(h) != 1 || strings.Contains(h[0].Text, "Bilgi") {
		t.Fatalf("eski not yeni konuşmaya taştı: %+v", h)
	}
}
