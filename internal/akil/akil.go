package akil

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/core"
	"github.com/ecedeliormanli/kiara-desk-assistant/internal/store"
)

const (
	maxMessageLen = 500              // tek mesajda en fazla bu kadar harf
	maxSteps      = 6                // bir mesajda en fazla bu kadar araç turu
	convIdle      = 10 * time.Minute // bu kadar susulursa konuşma sıfırdan başlar
	convMaxTurns  = 40               // konuşma bu kadar uzarsa sıfırdan başlar
)

var (
	ErrEmpty = errors.New("bir şey yazmadın")
	ErrBusy  = errors.New("bir saniye, hâlâ düşünüyorum")
	ErrModel = errors.New("Kiara'nın beynine ulaşılamadı")
	ErrNoAsk = errors.New("bekleyen bir soru yok")
)

// Face, Kiara'nın yüzünü yönetir (web.Server bunu karşılar). userID kişinin
// kendi yüz ekranlarına gider; başkasının yüzünde görünmez.
type Face interface {
	Show(userID int64, mode, title string, lines []string, secs int)
}

// Pending, ekranda Evet/Hayır bekleyen silme isteğidir.
type Pending struct {
	TaskID int64  `json:"id"`
	Title  string `json:"baslik"`
}

// Answer, kişiye dönen cevaptır.
type Answer struct {
	Text    string   `json:"cevap"`
	Confirm *Pending `json:"onay,omitempty"`
	Voice   string   `json:"ses,omitempty"` // sesli halinin adresi (web doldurur)
}

type conv struct {
	turns   []Turn
	system  string // konuşma boyunca SABİT kalmalı (düşünme blokları ona bağlı)
	last    time.Time
	busy    bool
	pending *Pending
	note    string // bir sonraki mesajın başına eklenecek bilgi (ör. onay sonucu)
	lang    string // konuşma hangi dilde başladı; kişi dilini değiştirirse baştan
}

// Brain, Kiara'nın akıllı kısmıdır.
type Brain struct {
	svc    *core.Service
	llm    LLM
	face   Face
	now    func() time.Time
	limits Limits
	github GitHub
	ghUser string // GitHub bilgilerini görebilen tek kişi (küçük harf)
	ghName string // aynı kişinin adı, olduğu gibi

	mu    sync.Mutex
	convs map[int64]*conv
}

func New(svc *core.Service, llm LLM, face Face) *Brain {
	return &Brain{svc: svc, llm: llm, face: face, now: time.Now, convs: map[int64]*conv{}}
}

// SetLimits, bütçe ve günlük sınırları ayarlar.
func (b *Brain) SetLimits(l Limits) { b.limits = l }

// SetGitHub, GitHub takibini açar. Bilgiyi sadece owner adlı kişi görür.
func (b *Brain) SetGitHub(g GitHub, owner string) {
	b.github = g
	b.ghName = strings.TrimSpace(owner)
	b.ghUser = strings.ToLower(b.ghName)
}

func (b *Brain) canSeeGitHub(u store.User) bool {
	return b.github != nil && b.ghUser != "" && strings.ToLower(u.Name) == b.ghUser
}

// SetClock testler için saati değiştirir.
func (b *Brain) SetClock(f func() time.Time) { b.now = f }

// begin, kişinin konuşmasını alır ve "düşünüyor" diye işaretler.
func (b *Brain) begin(u store.User) (*conv, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	c := b.convs[u.ID]
	if c == nil {
		c = &conv{}
		b.convs[u.ID] = c
	}
	if c.busy {
		return nil, ErrBusy
	}
	c.busy = true
	if b.now().Sub(c.last) > convIdle || len(c.turns) > convMaxTurns || c.lang != u.Lang {
		c.reset()
		c.lang = u.Lang
	}
	return c, nil
}

// reset, konuşmayı sıfırdan başlatır.
func (c *conv) reset() {
	c.turns = nil
	c.system = ""
	c.pending = nil
	c.note = ""
}

func (b *Brain) end(c *conv) {
	b.mu.Lock()
	c.busy = false
	c.last = b.now()
	b.mu.Unlock()
}

// Ask, kişinin yazdığını Kiara'ya sorar.
func (b *Brain) Ask(ctx context.Context, u store.User, msg string) (Answer, error) {
	msg = strings.TrimSpace(msg)
	if msg == "" {
		return Answer{}, ErrEmpty
	}
	if utf8.RuneCountInString(msg) > maxMessageLen {
		msg = string([]rune(msg)[:maxMessageLen])
	}
	c, err := b.begin(u)
	if err != nil {
		return Answer{}, err
	}
	defer b.end(c)

	if say, err := b.checkLimits(ctx, u); err != nil || say != "" {
		return Answer{Text: say}, err
	}
	b.record(ctx, u, 1, 0, 0)

	b.face.Show(u.ID, "dusunuyor", "", nil, 0)
	if len(c.turns) == 0 || c.system == "" {
		c.reset()
		if c.system, err = b.systemPrompt(ctx, u); err != nil {
			b.face.Show(u.ID, "bos", "", nil, 0)
			return Answer{}, err
		}
	}
	system := c.system

	// Saat sistem mesajına değil buraya yazılır: sistem mesajı değişirse
	// Claude eski düşünme bloklarını reddeder.
	text := fmt.Sprintf("(Saat %s) %s", b.now().Format("15:04"), msg)
	if c.note != "" {
		text = c.note + "\n" + text
		c.note = ""
	}
	c.turns = append(c.turns, Turn{Role: "user", Text: text})
	run := &runState{user: u, msg: msg}

	var final string
	for step := 0; ; step++ {
		if step == maxSteps {
			// Model kendini döngüye soktu: konuşmayı temizle ki yarım kalmasın.
			c.reset()
			b.face.Show(u.ID, "bos", "", nil, 0)
			return Answer{Text: dil(u, "Kafam biraz karıştı, daha kısa söyler misin?", "I got a bit confused, could you say that more simply?")}, nil
		}
		r, err := b.llm.Next(ctx, system, b.toolsFor(u), c.turns)
		b.record(ctx, u, 0, r.InputTokens, r.OutputTokens)
		if err != nil {
			// Konuşmayı sıfırla: geçmişteki bir sorun yüzünden hata aldıysak
			// bir sonraki mesaj temiz bir sayfayla çalışsın.
			c.reset()
			b.face.Show(u.ID, "bos", "", nil, 0)
			log.Printf("akıl: %v", err)
			return Answer{}, err
		}
		c.turns = append(c.turns, r.Turn)
		if !r.WantsTools {
			final = strings.TrimSpace(r.Turn.Text)
			break
		}
		results := make([]ToolResult, 0, len(r.Turn.Calls))
		for _, call := range r.Turn.Calls {
			results = append(results, b.runTool(ctx, run, c, call))
		}
		c.turns = append(c.turns, Turn{Role: "user", Results: results})
	}
	if final == "" {
		final = dil(u, "Tamamdır!", "Done!")
	}

	b.svc.Log(ctx, u, core.EventKiaraTalked, fmt.Sprintf("%s, %s ile konuştu", u.Name, u.Assistant), core.SourceKiara)
	if !run.shown {
		// Cevap e-tab'daki yüzde de kart olarak görünsün.
		b.face.Show(u.ID, "gosteriyor", u.Assistant, splitLines(final), 20)
	}
	a := Answer{Text: final}
	if c.pending != nil {
		p := *c.pending
		a.Confirm = &p
	}
	return a, nil
}

// Confirm, ekrandaki Evet/Hayır'a basılınca çağrılır. Silme ancak burada olur.
func (b *Brain) Confirm(ctx context.Context, u store.User, taskID int64, yes bool) (Answer, error) {
	c, err := b.begin(u)
	if err != nil {
		return Answer{}, err
	}
	defer b.end(c)
	p := c.pending
	if p == nil || p.TaskID != taskID {
		return Answer{}, ErrNoAsk
	}
	c.pending = nil
	if !yes {
		c.note = fmt.Sprintf("(Bilgi: kullanıcı ekranda \"Hayır\" dedi, \"%s\" silinmedi.)", p.Title)
		return Answer{Text: dil(u, "Tamam, silmedim.", "Okay, I kept it.")}, nil
	}
	if err := b.svc.DeleteTask(ctx, u, p.TaskID, core.SourceKiara); err != nil {
		return Answer{}, err
	}
	c.note = fmt.Sprintf("(Bilgi: kullanıcı ekranda \"Evet\" dedi, \"%s\" silindi.)", p.Title)
	b.face.Show(u.ID, "mutlu", "", nil, 3)
	return Answer{Text: dil(u, "Sildim: ", "Deleted: ") + p.Title}, nil
}

// dil, iki dildeki cevaptan kişininkini seçer.
func dil(u store.User, tr, en string) string {
	if u.English() {
		return en
	}
	return tr
}

// runState, tek bir mesaj boyunca olanları tutar.
type runState struct {
	user  store.User
	msg   string // kişinin bu mesajda yazdığı
	shown bool   // ekranda_goster kullanıldı
}

func (b *Brain) runTool(ctx context.Context, run *runState, c *conv, call ToolCall) ToolResult {
	out, err := b.tool(ctx, run, c, call)
	if err != nil {
		return ToolResult{CallID: call.ID, Content: "Hata: " + err.Error(), IsError: true}
	}
	return ToolResult{CallID: call.ID, Content: out}
}

func (b *Brain) tool(ctx context.Context, run *runState, c *conv, call ToolCall) (string, error) {
	u := run.user
	switch call.Name {
	case ToolList:
		board, err := b.svc.Board(ctx, u)
		if err != nil {
			return "", err
		}
		return DescribeBoard(board), nil

	case ToolAdd:
		var in struct {
			List  string `json:"liste"`
			Title string `json:"baslik"`
		}
		if err := json.Unmarshal(call.Input, &in); err != nil {
			return "", errors.New("girdi okunamadı")
		}
		if in.List == "" {
			in.List = store.ListPersonal
		}
		t, err := b.svc.AddTask(ctx, u, in.List, gorevAdi(in.Title, run.msg), core.SourceKiara)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("Eklendi: #%d \"%s\" (%s listesi)", t.ID, t.Title, listLabel(t.List)), nil

	case ToolDone:
		var in struct {
			ID   int64 `json:"id"`
			Done *bool `json:"bitti"`
		}
		if err := json.Unmarshal(call.Input, &in); err != nil {
			return "", errors.New("girdi okunamadı")
		}
		done := in.Done == nil || *in.Done
		t, err := b.svc.TaskFor(ctx, u, in.ID)
		if err != nil {
			return "", err
		}
		if err := b.svc.SetDone(ctx, u, in.ID, done, core.SourceKiara); err != nil {
			return "", err
		}
		if done {
			return fmt.Sprintf("Bitti olarak işaretlendi: #%d \"%s\"", t.ID, t.Title), nil
		}
		return fmt.Sprintf("Yeniden açıldı: #%d \"%s\"", t.ID, t.Title), nil

	case ToolDelete:
		var in struct {
			ID int64 `json:"id"`
		}
		if err := json.Unmarshal(call.Input, &in); err != nil {
			return "", errors.New("girdi okunamadı")
		}
		t, err := b.svc.TaskFor(ctx, u, in.ID)
		if err != nil {
			return "", err
		}
		c.pending = &Pending{TaskID: t.ID, Title: t.Title}
		return fmt.Sprintf("Henüz SİLİNMEDİ. Ekranda \"%s silinsin mi?\" diye Evet/Hayır soruldu. "+
			"Kullanıcıya ekrandan onaylamasını söyle; silindi deme.", t.Title), nil

	case ToolShow:
		var in struct {
			Title string   `json:"baslik"`
			Lines []string `json:"satirlar"`
		}
		if err := json.Unmarshal(call.Input, &in); err != nil {
			return "", errors.New("girdi okunamadı")
		}
		if strings.TrimSpace(in.Title) == "" && len(in.Lines) == 0 {
			return "", errors.New("gösterilecek bir şey yok")
		}
		b.face.Show(u.ID, "gosteriyor", in.Title, in.Lines, 30)
		run.shown = true
		return "Ekranda gösterildi.", nil

	case ToolGitHub:
		if !b.canSeeGitHub(u) {
			return "", errors.New("GitHub bilgileri sadece sahibine açık")
		}
		return b.github.Summary(ctx)
	}
	return "", fmt.Errorf("bilinmeyen araç: %s", call.Name)
}

func listLabel(l string) string {
	switch l {
	case store.ListFamily:
		return "aile"
	case store.ListShopping:
		return "alışveriş"
	}
	return "kişisel"
}

// DescribeBoard, panoyu modelin okuyacağı sade bir metne çevirir.
func DescribeBoard(b core.Board) string {
	var sb strings.Builder
	write := func(name string, ts []core.BoardTask) {
		fmt.Fprintf(&sb, "%s listesi:\n", name)
		if len(ts) == 0 {
			sb.WriteString("  (boş)\n")
		}
		for _, t := range ts {
			state := "yapılacak"
			if t.DoneAt != 0 {
				state = "bugün bitti"
			} else if t.Carried {
				state = "dünden kalan"
			}
			fmt.Fprintf(&sb, "  #%d \"%s\" [%s, ekleyen %s]\n", t.ID, t.Title, state, t.CreatedByName)
		}
	}
	write("Kişisel", b.Personal)
	write("Aile", b.Family)
	write("Alışveriş", b.Shopping)
	return sb.String()
}

// splitLines, cevabı yüz kartı için satırlara böler.
func splitLines(s string) []string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}
