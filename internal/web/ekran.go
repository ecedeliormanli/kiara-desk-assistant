package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/akil"
	"github.com/ecedeliormanli/kiara-desk-assistant/internal/core"
	"github.com/ecedeliormanli/kiara-desk-assistant/internal/ekran/veri"
	"github.com/ecedeliormanli/kiara-desk-assistant/internal/github"
	"github.com/ecedeliormanli/kiara-desk-assistant/internal/store"
)

// ekranAralik: hiçbir şey olmasa da LG ekranının kutuları bu sıklıkta tazelenir.
const ekranAralik = 15 * time.Second

// EkranAyar, LG netbook'un kendi ekranının (kiara-ekran) neyi göstereceğidir.
type EkranAyar struct {
	Kisi   string                   // ekran kimin masasında: onun görevleri ve GitHub işleri görünür
	Butce  float64                  // aylık Claude bütçesi
	GitHub func() *github.Snapshot  // nil: takip kapalı
	Hava   func(en bool) *veri.Hava // nil ya da nil dönerse: hava henüz bilinmiyor
}

type lgEkran struct {
	ayar EkranAyar

	mu         sync.Mutex
	etab, ipad int // açık canlı bağlantı sayısı
}

// sahibi, u ekranın ve GitHub bilgilerinin sahibi mi. Kisi boşsa kimse sahibi
// değildir; boş ayar hiçbir zaman "herkes" demek olmaz.
func (a EkranAyar) sahibi(u store.User) bool {
	return strings.TrimSpace(a.Kisi) != "" && strings.EqualFold(u.Name, a.Kisi)
}

// SetEkran, sunucu başlarken bir kez çağrılır.
func (s *Server) SetEkran(a EkranAyar) { s.lg.ayar = a }

// baglandi, bir tablet canlı akışa bağlanınca sayar; dönen fonksiyon kopunca çağrılır.
func (l *lgEkran) baglandi(r *http.Request) func() {
	var n *int
	switch ua := r.UserAgent(); {
	case strings.Contains(ua, "iPad"):
		n = &l.ipad
	case strings.Contains(ua, "Android") && r.URL.Query().Has("tablet"):
		n = &l.etab
	default:
		return func() {}
	}
	add := func(d int) {
		l.mu.Lock()
		*n += d
		l.mu.Unlock()
	}
	add(1)
	return func() { add(-1) }
}

// buMakineden, istek netbook'un kendisinden mi geliyor. Giriş (PIN) istemediği
// için bu akış ev ağına bile kapalıdır.
func buMakineden(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil || r.Header.Get("X-Forwarded-For") != "" {
		return false
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// ekranAkisi, LG ekranına giden SSE akışıdır.
func (s *Server) ekranAkisi(w http.ResponseWriter, r *http.Request) {
	if !buMakineden(r) {
		fail(w, http.StatusForbidden, "bu akış sadece netbook'un kendi ekranı için")
		return
	}
	fl, ok := w.(http.Flusher)
	if !ok {
		fail(w, 500, "akış desteklenmiyor")
		return
	}
	ctx := r.Context()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	ch := s.hub.subscribe(0)
	defer s.hub.unsubscribe(ch)
	yolla := func(m veri.Mesaj) {
		b, _ := json.Marshal(m)
		fmt.Fprintf(w, "data: %s\n\n", b)
	}
	durum := func() {
		d, err := s.ekranDurumu(ctx)
		if err != nil {
			if ctx.Err() == nil {
				log.Printf("ekran: %v", err)
			}
			fmt.Fprint(w, ": ping\n\n") // bağlantı yaşıyor
		} else {
			yolla(veri.Mesaj{Tur: veri.TurDurum, Durum: d})
		}
		fl.Flush()
	}
	durum()
	tik := time.NewTicker(ekranAralik)
	defer tik.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case b := <-ch:
			if m, ok := s.ekranMesaji(ctx, b); ok {
				yolla(m)
			}
			durum()
		case <-tik.C:
			durum()
		}
	}
}

// ekranKlavyesi, LG'nin klavyesinden yazılanları ekranın sahibi (-github-kisi) adına
// işler. PIN sormaz: istek sadece netbook'un kendisinden gelebilir.
func (s *Server) ekranKlavyesi(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !buMakineden(r) {
			fail(w, http.StatusForbidden, "bu sadece netbook'un kendi klavyesi için")
			return
		}
		u, err := s.ekranKisisi(r.Context())
		if err != nil {
			failErr(w, err)
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, u)))
	}
}

func (s *Server) ekranKisisi(ctx context.Context) (store.User, error) {
	if strings.TrimSpace(s.lg.ayar.Kisi) == "" {
		return store.User{}, store.ErrNotFound
	}
	return s.st.UserByName(ctx, s.lg.ayar.Kisi)
}

// ekranDurumu, kutuların içeriğini toplar.
func (s *Server) ekranDurumu(ctx context.Context) (*veri.Durum, error) {
	u, err := s.ekranKisisi(ctx)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	return s.kisiDurumu(ctx, u, true)
}

// kisiDurumu, bir kişinin göreceği kutulardır. GitHub işleri ve harcama
// sadece sahibine (-github-kisi) gösterilir. u.ID 0 ise görev yoktur.
func (s *Server) kisiDurumu(ctx context.Context, u store.User, sahibi bool) (*veri.Durum, error) {
	a := s.lg.ayar
	var err error
	d := &veri.Durum{Gorevler: []veri.Gorev{}, Isler: []veri.Is{}, Beyin: s.brain != nil, GitHub: sahibi && a.GitHub != nil && a.sahibi(u)}
	d.Dil = veri.TR
	if u.ID != 0 {
		d.Dil = u.Lang
		d.Renk = u.Color
		b, err := s.svc.Board(ctx, u)
		if err != nil {
			return nil, err
		}
		for _, t := range append(b.Personal, b.Family...) {
			d.Gorevler = append(d.Gorevler, veri.Gorev{Baslik: t.Title, Bitti: t.DoneAt != 0})
		}
		// Önce yapılacaklar: kutuda sadece birkaç satır var.
		sort.SliceStable(d.Gorevler, func(i, j int) bool { return !d.Gorevler[i].Bitti && d.Gorevler[j].Bitti })
	}
	if sahibi {
		d.Butce = a.Butce
		if d.Harcama, err = akil.MonthCost(ctx, s.st, time.Now()); err != nil {
			return nil, err
		}
	}
	if d.GitHub {
		if snap := a.GitHub(); snap != nil {
			d.Bakis = snap.At.Unix()
			d.Isler = ekranIsleri(snap, u.English())
		}
	}
	if a.Hava != nil {
		d.Hava = a.Hava(u.English())
	}
	s.lg.mu.Lock()
	d.Etab, d.Ipad = s.lg.etab > 0, s.lg.ipad > 0
	s.lg.mu.Unlock()
	return d, nil
}

// acikPRlar: önce kırık, sonra süren, sonra bekleyen, en son taslak.
func acikPRlar(snap *github.Snapshot) []github.PR {
	open := append([]github.PR(nil), snap.Open...)
	sort.SliceStable(open, func(i, j int) bool { return prSirasi(open[i]) < prSirasi(open[j]) })
	return open
}

func prSirasi(p github.PR) int {
	switch {
	case p.Checks == github.ChecksFailed:
		return 0
	case p.Checks == github.ChecksRunning:
		return 1
	case p.Draft:
		return 3
	}
	return 2
}

// prDurumu, açık bir PR'ın durumudur: LG ekranı, nöron ağı ve GitHub sayfası aynı sözü yazar.
func prDurumu(p github.PR, en bool) (metin string, onem, canli bool) {
	tr, ing := "", ""
	switch prSirasi(p) {
	case 0:
		tr, ing, onem = "test kırık", "tests failing", true
	case 1:
		tr, ing, canli = "testler sürüyor", "tests running", true
	case 2:
		tr, ing, onem = "onay bekliyor", "needs review", true
	case 3:
		tr, ing = "taslak", "draft"
	}
	if en {
		return ing, onem, canli
	}
	return tr, onem, canli
}

// ekranIsleri: önce açık işler, en son bugün birleşenler.
func ekranIsleri(snap *github.Snapshot, en bool) []veri.Is {
	ad := func(p github.PR) string { return fmt.Sprintf("%s #%d", p.ShortRepo(), p.Number) }
	out := []veri.Is{}
	for _, p := range acikPRlar(snap) {
		is := veri.Is{Ad: ad(p)}
		is.Durum, is.Onem, is.Canli = prDurumu(p, en)
		out = append(out, is)
	}
	birlesti := "birleşti "
	if en {
		birlesti = "merged "
	}
	for _, p := range snap.Merged {
		out = append(out, veri.Is{Ad: ad(p), Durum: birlesti + p.MergedAt.Local().Format("15:04")})
	}
	return out
}

// ekranMesaji, tabletlere giden bir canlı mesajı LG ekranının diline çevirir.
// Başkalarının kişisel şeyleri LG'de görünmez.
func (s *Server) ekranMesaji(ctx context.Context, b []byte) (veri.Mesaj, bool) {
	yok := veri.Mesaj{}
	var tur struct {
		Kind string `json:"kind"`
	}
	if json.Unmarshal(b, &tur) != nil {
		return yok, false
	}
	u, err := s.ekranKisisi(ctx)
	if err != nil {
		return yok, false
	}
	if tur.Kind == "yuz" {
		var c FaceCommand
		if json.Unmarshal(b, &c) != nil || c.Private || c.For != 0 && c.For != u.ID {
			return yok, false
		}
		switch {
		case baslik(c.Title, github.TitleMerged):
			return veri.Mesaj{Tur: veri.TurBirlesti, Metin: strings.Join(c.Lines, " ")}, true
		case baslik(c.Title, github.TitleNewPR), baslik(c.Title, github.TitleBroken):
			return veri.Mesaj{Tur: veri.TurOlay, Metin: c.Title + ": " + strings.Join(c.Lines, " ")}, true
		}
		m := veri.Mesaj{Tur: veri.TurYuz, Mod: c.Mode, Sure: c.Secs}
		if c.Title != "" && c.Title != u.Assistant {
			m.Satirlar = append(m.Satirlar, c.Title)
		}
		m.Satirlar = append(m.Satirlar, c.Lines...)
		return m, true
	}
	var e store.Event
	if json.Unmarshal(b, &e) != nil {
		return yok, false
	}
	metin, ok := s.olayMetni(ctx, u, e)
	return veri.Mesaj{Tur: veri.TurOlay, Metin: metin}, ok
}

// olayMetni, olay günlüğündeki bir satırın u kişisinin göreceği, onun
// dilindeki halidir. Başkasının kişisel görevinin başlığı gizli kalır.
func (s *Server) olayMetni(ctx context.Context, u store.User, e store.Event) (string, bool) {
	if e.Detail == "" {
		return "", false
	}
	kim, err := s.st.User(ctx, e.UserID)
	if err != nil {
		return "", false
	}
	bizim, gorev, liste := e.UserID == u.ID, false, ""
	switch e.Kind {
	case core.EventTaskAdded, core.EventTaskDone, core.EventTaskReopened, core.EventTaskDeleted:
		gorev = true
		if t, err := s.st.Task(ctx, e.TaskID); err == nil {
			liste = t.List
		}
	case core.EventLogin, core.EventLogout, core.EventRenamed, core.EventKiaraTalked, core.EventLangChanged:
	default:
		if !bizim {
			return "", false
		}
	}
	metin := e.Detail
	switch {
	case gorev && !bizim && !core.Shared(liste):
		// Aile listesi ortak; kişisel listenin (ya da artık bulunamayanın) başlığı gizli kalır.
		if metin = kim.Name + " listesini güncelledi"; u.English() {
			metin = kim.Name + " updated their list"
		}
	case u.English():
		metin = core.EventEnglish(e, kim, liste)
	}
	return metin, true
}

// baslik: kart başlığı bu GitHub başlığı mı (hangi dilde olursa olsun).
func baslik(t, b string) bool { return t == b || t == github.TitleIn(b, true) }
