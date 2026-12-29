// Package mail, kişilerin Gmail gelen kutusuna SADECE OKUYARAK bakar: kaç
// okunmamış mail var, kimden, konusu ne. Maillerin içini hiç indirmez,
// okundu diye işaretlemez, hiçbir şeyi değiştirmez ve yapay zekaya göndermez.
package mail

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"log"
	"net"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/emersion/go-imap"
	"github.com/emersion/go-imap/client"
	"github.com/emersion/go-imap/commands"
	"github.com/emersion/go-imap/responses"
	"github.com/emersion/go-message/charset"
)

// GmailAddr, Gmail'in okuma kapısıdır.
const GmailAddr = "imap.gmail.com:993"

const (
	listMax     = 20 // panelde en çok bu kadar mail
	netTimeout  = 30 * time.Second
	unreadQuery = "category:primary is:unread" // Gmail'in kendi arama dili: Tanıtımlar ve Sosyal sayılmaz
)

// ErrAuth: Google şifreyi kabul etmedi (silinmiş ya da yanlış).
var ErrAuth = errors.New("Google uygulama şifresini kabul etmedi")

func init() { imap.CharsetReader = charset.Reader } // eski Türkçe mailler (ISO-8859-9, windows-1254)

// Message, bir mailin zarfıdır.
type Message struct {
	UID     uint32 `json:"-"`
	From    string `json:"kimden"`
	Subject string `json:"konu"`
	At      int64  `json:"vakit"`
}

// Inbox, bir bakışta görülen durumdur. List yeniden eskiye sıralıdır.
type Inbox struct {
	Validity uint32
	LastUID  uint32 // kutudaki en son mailin numarası
	Unread   int
	List     []Message
}

// Server, bağlanılacak yer (testlerde sahte sunucu).
type Server struct {
	Addr string
	TLS  *tls.Config
}

// Check, gelen kutusuna bağlanır, bakar ve çıkar.
func (s Server) Check(ctx context.Context, address, password string) (Inbox, error) {
	var in Inbox
	d := tls.Dialer{NetDialer: &net.Dialer{Timeout: netTimeout}, Config: s.TLS}
	conn, err := d.DialContext(ctx, "tcp", s.Addr)
	if err != nil {
		return in, err
	}
	defer conn.Close()
	defer context.AfterFunc(ctx, func() { conn.Close() })() // Kiara kapanırken bekletmesin
	conn.SetDeadline(time.Now().Add(netTimeout))
	c, err := client.New(conn)
	if err != nil {
		return in, err
	}
	c.Timeout = netTimeout
	c.ErrorLog = log.New(io.Discard, "", 0) // mail içeriği günlüğe düşmesin
	// c.Login ret sebebinin kodunu vermiyor; şifre mi yanlış, Gmail mi meşgul ayıralım.
	st, err := c.Execute(&commands.Login{Username: address, Password: password}, nil)
	if err != nil {
		return in, err
	}
	if err := st.Err(); err != nil {
		if st.Code == "AUTHENTICATIONFAILED" || st.Code == imap.CodeAlert {
			return in, ErrAuth
		}
		return in, err
	}
	c.SetState(imap.AuthenticatedState, nil)
	defer c.Logout()

	box, err := c.Select("INBOX", true) // EXAMINE: salt okunur
	if err != nil {
		return in, err
	}
	in.Validity = box.UidValidity
	if box.UidNext > 0 {
		in.LastUID = box.UidNext - 1
	}
	found := &responses.Search{}
	st, err = c.Execute(&commands.Uid{Cmd: gmailSearch(unreadQuery)}, found)
	if err != nil {
		return in, err
	}
	if err := st.Err(); err != nil {
		return in, err
	}
	ids := found.Ids
	in.Unread = len(ids)
	if len(ids) == 0 {
		return in, nil
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] > ids[j] })
	in.LastUID = max(in.LastUID, ids[0])
	set := new(imap.SeqSet)
	set.AddNum(ids[:min(len(ids), listMax)]...)
	ch := make(chan *imap.Message, listMax)
	done := make(chan error, 1)
	go func() {
		done <- c.UidFetch(set, []imap.FetchItem{imap.FetchUid, imap.FetchInternalDate, imap.FetchEnvelope}, ch)
	}()
	for m := range ch {
		if m.Envelope == nil {
			continue
		}
		in.List = append(in.List, Message{UID: m.Uid, From: sender(m.Envelope.From), Subject: clean(m.Envelope.Subject), At: m.InternalDate.Unix()})
	}
	if err := <-done; err != nil {
		return in, err
	}
	sort.Slice(in.List, func(i, j int) bool { return in.List[i].UID > in.List[j].UID })
	return in, nil
}

// gmailSearch, Gmail'in arama kutusuna yazılan cümlenin aynısını sorar.
type gmailSearch string

func (q gmailSearch) Command() *imap.Command {
	return &imap.Command{Name: "SEARCH", Arguments: []interface{}{imap.RawString("X-GM-RAW"), string(q)}}
}

func sender(from []*imap.Address) string {
	if len(from) == 0 {
		return "?"
	}
	if n := clean(from[0].PersonalName); n != "" {
		return n
	}
	return clean(from[0].Address())
}

// clean, görünmeyen ve satır bozan karakterleri atar, uzun yazıyı keser.
func clean(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return ' '
		}
		if unicode.IsControl(r) || r == unicode.ReplacementChar || unicode.Is(unicode.Bidi_Control, r) || r == '\u200b' || r == '\ufeff' {
			return -1
		}
		return r
	}, strings.ToValidUTF8(s, ""))
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > 150 {
		s = string(r[:149]) + "…"
	}
	return s
}
