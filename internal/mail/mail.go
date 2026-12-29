package mail

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/store"
)

const (
	tick      = 20 * time.Second // yeni eklenen hesap en geç bu kadar sonra görülür
	afterErr  = 5 * time.Minute  // bağlantı sorunundan sonra
	afterAuth = time.Hour        // Google "şifre yanlış" dediyse ısrar etme
)

// Panelde gösterilecek sorunlar.
const (
	ProblemNone = ""
	ProblemAuth = "sifre"
	ProblemNet  = "baglanti"
)

// State, bir kişinin mail kutusunun ekrandaki halidir.
type State struct {
	Linked  bool      `json:"bagli"`
	Problem string    `json:"sorun"`
	Unread  int       `json:"okunmamis"`
	List    []Message `json:"mailler"`
	At      int64     `json:"bakis"` // en son başarılı bakış; 0 = daha bakılmadı
}

// Notifier, haber verilecek yer (yüzdeki kart).
type Notifier interface {
	NewMail(userID int64, news []Message)
	MailLocked(userID int64) // Google şifreyi artık kabul etmiyor
}

type account struct {
	secret   []byte
	next     time.Time
	seen     bool // ilk bakış yapıldı
	validity uint32
	lastUID  uint32
	state    State
}

// Watcher, hesaplara sırayla bakar ve son durumu bellekte tutar. Mail
// başlıkları veritabanına ve günlüğe yazılmaz.
type Watcher struct {
	st      *store.Store
	keyPath string
	every   time.Duration
	notify  Notifier
	check   func(ctx context.Context, address, password string) (Inbox, error)
	now     func() time.Time

	mu    sync.Mutex
	accts map[int64]*account
}

func NewWatcher(st *store.Store, keyPath string, srv Server, every time.Duration, n Notifier) *Watcher {
	return &Watcher{st: st, keyPath: keyPath, every: every, notify: n, check: srv.Check, now: time.Now, accts: map[int64]*account{}}
}

// State, kişinin son durumudur; hesabı yoksa Linked false.
func (w *Watcher) State(userID int64) State {
	w.mu.Lock()
	defer w.mu.Unlock()
	if a := w.accts[userID]; a != nil {
		return a.state
	}
	return State{}
}

func (w *Watcher) Run(ctx context.Context, logf func(string, ...any)) {
	t := time.NewTicker(tick)
	defer t.Stop()
	for {
		if err := w.round(ctx, logf); err != nil && ctx.Err() == nil {
			logf("mail: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// round, sırası gelen hesaplara bir kere bakar.
func (w *Watcher) round(ctx context.Context, logf func(string, ...any)) error {
	rows, err := w.st.MailAccounts(ctx)
	if err != nil {
		return err
	}
	w.mu.Lock()
	for id := range w.accts { // silinen hesap ekrandan da gitsin
		if !slices.ContainsFunc(rows, func(r store.MailAccount) bool { return r.UserID == id }) {
			delete(w.accts, id)
		}
	}
	w.mu.Unlock()
	for _, r := range rows {
		w.mu.Lock()
		a := w.accts[r.UserID]
		if a == nil || !bytes.Equal(a.secret, r.Secret) { // yeni ya da değişmiş
			a = &account{secret: r.Secret, state: State{Linked: true}}
			w.accts[r.UserID] = a
		}
		due := !w.now().Before(a.next)
		w.mu.Unlock()
		if due {
			w.look(ctx, r, a, logf)
		}
	}
	return nil
}

func (w *Watcher) look(ctx context.Context, r store.MailAccount, a *account, logf func(string, ...any)) {
	var in Inbox
	v, err := OpenVault(w.keyPath)
	if err == nil {
		var pw string
		if pw, err = v.Open(r.UserID, r.Address, r.Secret); err == nil {
			in, err = w.check(ctx, r.Address, pw)
		}
	}
	if ctx.Err() != nil {
		return
	}

	w.mu.Lock()
	var news []Message
	locked := false
	switch {
	case errors.Is(err, ErrAuth):
		locked = a.state.Problem != ProblemAuth
		a.state.Problem = ProblemAuth
		a.next = w.now().Add(afterAuth)
	case err != nil:
		a.state.Problem = ProblemNet
		a.next = w.now().Add(afterErr)
	default:
		// İlk bakışta duran mailler için kart çıkmaz, sadece sonradan gelenler için.
		if a.seen && a.validity == in.Validity {
			for _, m := range in.List {
				if m.UID > a.lastUID {
					news = append(news, m)
				}
			}
			in.LastUID = max(in.LastUID, a.lastUID)
		}
		a.seen, a.validity, a.lastUID = true, in.Validity, in.LastUID
		a.state = State{Linked: true, Unread: in.Unread, List: in.List, At: w.now().Unix()}
		a.next = w.now().Add(w.every)
	}
	w.mu.Unlock()

	if err != nil {
		logf("mail (kişi %d): %v", r.UserID, err)
	}
	if locked {
		w.notify.MailLocked(r.UserID)
	}
	if len(news) > 0 {
		w.notify.NewMail(r.UserID, news)
	}
}

// Fresh, son bir günde gelen okunmamış maillerin sayısıdır (sabah özeti için).
// more: listeye sığmayan daha fazlası da olabilir. ok=false: hesap bağlı değil
// ya da son bakış başarısız.
func (w *Watcher) Fresh(userID int64) (n int, more, ok bool) {
	s := w.State(userID)
	if !s.Linked || s.Problem != ProblemNone || s.At == 0 {
		return 0, false, false
	}
	since := w.now().Add(-24 * time.Hour).Unix()
	for _, m := range s.List {
		if m.At >= since {
			n++
		}
	}
	return n, n > 0 && n == len(s.List) && s.Unread > n, true
}
