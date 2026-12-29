package mail

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/store"
)

const pw = "abcdefghijklmnop"

// sahteGmail, Gmail'in cevaplarını taklit eder ve gelen komutları yazar.
type sahteGmail struct {
	mu     sync.Mutex
	uids   []int
	login  string // boşsa giriş kabul
	komut  []string
	zarf   map[int]string
	server Server
}

func (g *sahteGmail) set(f func()) { g.mu.Lock(); defer g.mu.Unlock(); f() }

func yeniGmail(t *testing.T) *sahteGmail {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tpl := &x509.Certificate{SerialNumber: big.NewInt(1), IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)}, NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, _ := x509.ParseCertificate(der)
	pool := x509.NewCertPool()
	pool.AddCert(cert)
	l, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	g := &sahteGmail{zarf: map[int]string{}, server: Server{Addr: l.Addr().String(), TLS: &tls.Config{RootCAs: pool}}}
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go g.konus(c)
		}
	}()
	return g
}

func (g *sahteGmail) konus(c net.Conn) {
	defer c.Close()
	fmt.Fprint(c, "* OK Gimap ready for requests from 1.2.3.4\r\n")
	r := bufio.NewScanner(c)
	for r.Scan() {
		tag, cmd, _ := strings.Cut(r.Text(), " ")
		g.mu.Lock()
		g.komut = append(g.komut, cmd)
		uids, login := g.uids, g.login
		out, son := "", "OK Success"
		switch up := strings.ToUpper(cmd); {
		case strings.HasPrefix(up, "CAPABILITY"):
			out = "* CAPABILITY IMAP4rev1 UNSELECT IDLE X-GM-EXT-1\r\n"
		case strings.HasPrefix(up, "LOGIN"):
			if login != "" {
				son = login
			}
		case strings.HasPrefix(up, "EXAMINE"):
			next := 1
			for _, u := range uids {
				next = max(next, u+1)
			}
			out = fmt.Sprintf("* FLAGS (\\Seen)\r\n* OK [PERMANENTFLAGS ()] Flags permitted.\r\n* OK [UIDVALIDITY 7] UIDs valid.\r\n* %d EXISTS\r\n* 0 RECENT\r\n* OK [UIDNEXT %d] Predicted next UID.\r\n", len(uids), next)
			son = "OK [READ-ONLY] INBOX selected. (Success)"
		case strings.HasPrefix(up, "UID SEARCH"):
			out = "* SEARCH"
			for _, u := range uids {
				out += fmt.Sprint(" ", u)
			}
			out += "\r\n"
		case strings.HasPrefix(up, "UID FETCH"):
			for i, u := range uids {
				z := g.zarf[u]
				if z == "" {
					z = fmt.Sprintf(`"Konu %d" (("Ayşe" NIL "ayse" "ornek.com"))`, u)
				}
				if i >= len(uids)-listMax {
					out += fmt.Sprintf("* %d FETCH (UID %d INTERNALDATE \"26-Dec-2026 09:00:00 +0000\" ENVELOPE (\"Sat, 26 Dec 2026 12:00:00 +0300\" %s NIL NIL NIL NIL NIL NIL \"<x@y>\"))\r\n", i+1, u, z)
				}
			}
		case strings.HasPrefix(up, "LOGOUT"):
			out = "* BYE\r\n"
		default:
			son = "BAD bilinmeyen komut"
		}
		g.mu.Unlock()
		fmt.Fprintf(c, "%s%s %s\r\n", out, tag, son)
	}
}

func TestBakis(t *testing.T) {
	g := yeniGmail(t)
	g.uids = []int{3, 9}
	g.zarf[9] = `"=?ISO-8859-9?Q?=DE=FDk_=F6=F0le_yeme=F0i?=" (("=?UTF-8?B?w4dhxJ9sYQ==?=" NIL "cagla" "ornek.com"))`
	g.zarf[3] = `NIL ((NIL NIL "fatura" "banka.com"))`
	in, err := g.server.Check(t.Context(), "efe@example.com", pw)
	if err != nil {
		t.Fatal(err)
	}
	if in.Unread != 2 || in.LastUID != 9 || in.Validity != 7 || len(in.List) != 2 {
		t.Fatalf("%+v", in)
	}
	if m := in.List[0]; m.From != "Çağla" || m.Subject != "Şık öğle yemeği" || m.At != time.Date(2026, 12, 26, 9, 0, 0, 0, time.UTC).Unix() {
		t.Fatalf("%+v", m)
	}
	if m := in.List[1]; m.From != "fatura@banka.com" || m.Subject != "" {
		t.Fatalf("%+v", m)
	}
	hepsi := strings.Join(g.komut, "\n")
	if !strings.Contains(hepsi, `UID SEARCH X-GM-RAW "category:primary is:unread"`) || !strings.Contains(hepsi, "EXAMINE") {
		t.Fatal(hepsi)
	}
	for _, yasak := range []string{"SELECT", "STORE", "BODY", "RFC822", "EXPUNGE", "COPY", "MOVE"} {
		if strings.Contains(strings.ToUpper(hepsi), yasak) {
			t.Fatalf("sadece okumalı, ama %s gönderdi:\n%s", yasak, hepsi)
		}
	}
}

func TestSifreHatasi(t *testing.T) {
	g := yeniGmail(t)
	for cevap, auth := range map[string]bool{
		"NO [AUTHENTICATIONFAILED] Invalid credentials (Failure)":     true,
		"NO [ALERT] Application-specific password required (Failure)": true,
		"NO [UNAVAILABLE] Temporary System Error (Failure)":           false,
	} {
		g.set(func() { g.login = cevap })
		if _, err := g.server.Check(t.Context(), "a@gmail.com", pw); err == nil || errors.Is(err, ErrAuth) != auth {
			t.Errorf("%s: %v", cevap, err)
		}
	}
	guvensiz := Server{Addr: g.server.Addr} // tanınmayan sertifika
	if _, err := guvensiz.Check(t.Context(), "a@gmail.com", pw); err == nil {
		t.Fatal("tanınmayan sertifikaya şifre gönderilmemeli")
	}
}

type haber struct {
	yeni    [][]Message
	kilitli int
}

func (h *haber) NewMail(_ int64, m []Message) { h.yeni = append(h.yeni, m) }
func (h *haber) MailLocked(int64)             { h.kilitli++ }

func TestTakip(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "k.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := t.Context()
	u, err := st.AddUser(ctx, "Efe", "#ffffff", "x")
	if err != nil {
		t.Fatal(err)
	}
	key := filepath.Join(dir, KeyFile)
	kaydet := func() {
		t.Helper()
		v, err := OpenVault(key)
		if err != nil {
			t.Fatal(err)
		}
		s, err := v.Seal(u.ID, "efe@example.com", pw)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(s, []byte(pw)) {
			t.Fatal("şifre açık duruyor")
		}
		if err := st.SetMailAccount(ctx, store.MailAccount{UserID: u.ID, Address: "efe@example.com", Secret: s}); err != nil {
			t.Fatal(err)
		}
	}
	g, h := yeniGmail(t), &haber{}
	g.uids = []int{1, 2}
	simdi := time.Now()
	w := NewWatcher(st, key, g.server, 2*time.Minute, h)
	w.now = func() time.Time { return simdi }
	tur := func() {
		t.Helper()
		if err := w.round(ctx, t.Logf); err != nil {
			t.Fatal(err)
		}
		simdi = simdi.Add(2 * time.Minute)
	}
	if tur(); w.State(u.ID).Linked {
		t.Fatal("hesap yokken bağlı olmamalı")
	}
	kaydet()
	if tur(); w.State(u.ID).Unread != 2 || len(h.yeni) != 0 {
		t.Fatalf("ilk bakışta kart çıkmamalı: %+v %v", w.State(u.ID), h.yeni)
	}
	g.set(func() { g.uids = []int{1, 2, 5} })
	if tur(); len(h.yeni) != 1 || len(h.yeni[0]) != 1 || h.yeni[0][0].UID != 5 {
		t.Fatalf("%+v", h.yeni)
	}
	if tur(); len(h.yeni) != 1 {
		t.Fatal("aynı mail iki kere haber verildi")
	}
	g.set(func() { g.uids = nil }) // telefonda okundu
	if tur(); w.State(u.ID).Unread != 0 {
		t.Fatal("okununca sayı düşmeli")
	}
	g.set(func() { g.uids = []int{2} }) // eskisi yeniden okunmadı yapıldı
	if tur(); len(h.yeni) != 1 {
		t.Fatal("eski mail yeni sayılmamalı")
	}
	g.set(func() { g.login = "NO [AUTHENTICATIONFAILED] Invalid credentials" })
	tur()
	n := len(g.komut)
	if tur(); h.kilitli != 1 || w.State(u.ID).Problem != ProblemAuth || len(g.komut) != n {
		t.Fatalf("bir kere haber verip bir saat beklemeli: %d %+v", h.kilitli, w.State(u.ID))
	}
	g.set(func() { g.login = "" })
	kaydet() // yeni şifre: beklemeden dener
	if tur(); w.State(u.ID).Problem != ProblemNone || w.State(u.ID).Unread != 1 {
		t.Fatalf("%+v", w.State(u.ID))
	}
	if err := st.DeleteMailAccount(ctx, u.ID); err != nil {
		t.Fatal(err)
	}
	if tur(); w.State(u.ID).Linked {
		t.Fatal("silinen hesap ekranda kalmamalı")
	}
}

func TestKasa(t *testing.T) {
	yol := filepath.Join(t.TempDir(), KeyFile)
	v, err := OpenVault(yol)
	if err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Stat(yol); fi.Mode().Perm() != 0o600 {
		t.Fatal(fi.Mode())
	}
	s, _ := v.Seal(1, "a@gmail.com", pw)
	v2, err := OpenVault(yol)
	if err != nil {
		t.Fatal(err)
	}
	if p, err := v2.Open(1, "a@gmail.com", s); err != nil || p != pw {
		t.Fatal(p, err)
	}
	if _, err := v2.Open(2, "a@gmail.com", s); err == nil {
		t.Fatal("başka kişiye kopyalanan şifre açılmamalı")
	}
	if p, err := CleanPassword(" Abcd efgh ijkl mnop\n"); err != nil || p != pw {
		t.Fatal(p, err)
	}
	for _, k := range []string{"", "Hunter2!Hunter2!", "abcd"} {
		if _, err := CleanPassword(k); err == nil {
			t.Fatal(k)
		}
	}
}

func TestIptal(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0") // bağlanır ama hiç cevap vermez
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	t0 := time.Now()
	if _, err := (Server{Addr: l.Addr().String()}).Check(ctx, "a", pw); err == nil || time.Since(t0) > 5*time.Second {
		t.Fatal(err, time.Since(t0))
	}
}

func TestFresh(t *testing.T) {
	now := time.Date(2026, 12, 26, 8, 0, 0, 0, time.UTC)
	w := &Watcher{now: func() time.Time { return now }, accts: map[int64]*account{}}
	if _, _, ok := w.Fresh(1); ok {
		t.Error("hesap yokken ok=false olmalı")
	}
	saat := func(h int) Message { return Message{At: now.Add(-time.Duration(h) * time.Hour).Unix()} }
	a := &account{state: State{Linked: true, At: 1, Unread: 253, List: []Message{saat(1), saat(23), saat(25)}}}
	w.accts[1] = a
	if n, more, ok := w.Fresh(1); n != 2 || more || !ok {
		t.Errorf("son bir gün: %d %v %v", n, more, ok)
	}
	a.state.List = a.state.List[:2]
	if n, more, _ := w.Fresh(1); n != 2 || !more {
		t.Errorf("listenin hepsi yeniyse daha fazlası olabilir: %d %v", n, more)
	}
	a.state.Problem = ProblemNet
	if _, _, ok := w.Fresh(1); ok {
		t.Error("bakılamadıysa sayı söylenmemeli")
	}
}
