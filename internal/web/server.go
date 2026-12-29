// Package web, Kiara'nın HTTP sunucusudur: JSON API, canlı güncelleme (SSE)
// ve tabletlerin açtığı sade HTML/JS dosyaları.
package web

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"strconv"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/akil"
	"github.com/ecedeliormanli/kiara-desk-assistant/internal/araclar"
	"github.com/ecedeliormanli/kiara-desk-assistant/internal/core"
	"github.com/ecedeliormanli/kiara-desk-assistant/internal/kulak"
	"github.com/ecedeliormanli/kiara-desk-assistant/internal/mail"
	"github.com/ecedeliormanli/kiara-desk-assistant/internal/store"
)

//go:embed static
var staticFS embed.FS

const cookieName = "kiara_oturum"

type Server struct {
	svc    *core.Service
	st     *store.Store
	hub    *hub
	lock   *pinLock
	brain  *akil.Brain // nil: API anahtarı yok, Kiara sadece ekran olarak çalışır
	tools  *araclar.Tools
	voices voices
	ear    *kulak.Ear // nil: anahtar yok, Kiara dinleyemez
	lg     lgEkran
	olcer  olcer
	muzik  muzik
	foto   fotolar
	mail   *mail.Watcher // nil: mail takibi yok
}

// SetBrain, Kiara'nın akıllı kısmını bağlar.
func (s *Server) SetBrain(b *akil.Brain) { s.brain = b }

func New(svc *core.Service, h *hub) *Server {
	return &Server{svc: svc, st: svc.Store(), hub: h, lock: newPinLock()}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	sub, _ := fs.Sub(staticFS, "static")
	mux.Handle("GET /", noCache(http.FileServer(http.FS(sub))))
	// Yüz ve liste artık tek sayfa; ana ekrana eklenmiş eski simgeler de onu açar.
	mux.Handle("GET /yuz.html", noCache(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeFileFS(w, r, sub, "index.html")
	})))

	mux.HandleFunc("GET /manifest.json", s.manifest)
	mux.HandleFunc("GET /simge.png", s.simgeResmi)
	mux.HandleFunc("GET /api/users", s.users)
	mux.HandleFunc("POST /api/login", s.login)
	mux.HandleFunc("POST /api/logout", s.logout)
	mux.HandleFunc("GET /api/me", s.auth(s.me))
	mux.HandleFunc("POST /api/me/assistant", s.auth(s.setAssistant))
	mux.HandleFunc("POST /api/me/gorunum", s.auth(s.setLook))
	mux.HandleFunc("POST /api/me/dil", s.auth(s.setLang))
	mux.HandleFunc("GET /api/board", s.auth(s.board))
	mux.HandleFunc("POST /api/tasks", s.auth(s.addTask))
	mux.HandleFunc("POST /api/tasks/{id}/done", s.auth(s.setDone))
	mux.HandleFunc("POST /api/tasks/{id}/delete", s.auth(s.deleteTask))
	mux.HandleFunc("POST /api/seen", s.auth(s.seen))
	mux.HandleFunc("GET /api/events", s.auth(s.events))
	mux.HandleFunc("GET /api/ekran", s.ekranAkisi)
	mux.HandleFunc("POST /api/ekran/yaz", s.ekranKlavyesi(s.ask))
	mux.HandleFunc("POST /api/ekran/onay", s.ekranKlavyesi(s.confirm))
	mux.HandleFunc("GET /api/muzik", s.auth(s.sarkilar))
	mux.HandleFunc("POST /api/muzik", s.auth(s.sarkiYukle))
	mux.HandleFunc("GET /api/muzik/{ad}", s.sarkiVer)
	mux.HandleFunc("POST /api/muzik/{ad}/sil", s.auth(s.sarkiSil))
	mux.HandleFunc("GET /api/foto", s.auth(s.fotoListesi))
	mux.HandleFunc("POST /api/foto", s.auth(s.fotoYukle))
	mux.HandleFunc("GET /api/foto/{dosya}", s.auth(s.fotoVer))
	mux.HandleFunc("POST /api/foto/{id}/aile", s.auth(s.fotoPaylas))
	mux.HandleFunc("POST /api/foto/{id}/sil", s.auth(s.fotoSil))
	mux.HandleFunc("GET /api/takvim", s.auth(s.takvim))
	mux.HandleFunc("GET /api/notlar", s.auth(s.notlar))
	mux.HandleFunc("POST /api/takvim", s.auth(s.takvimeEkle))
	mux.HandleFunc("POST /api/takvim/{tur}/{id}/sil", s.auth(s.takvimdenSil))
	mux.HandleFunc("GET /api/ev/mesaj", s.auth(s.mesajlar))
	mux.HandleFunc("POST /api/ev/mesaj", s.auth(s.mesajYolla))
	mux.HandleFunc("GET /api/ev/mesaj/yeni", s.auth(s.yeniMesajlar))
	mux.HandleFunc("POST /api/ev/mesaj/{id}/soyle", s.auth(s.mesajSoyle))
	mux.HandleFunc("POST /api/ev/mesaj/{id}/goruldu", s.auth(s.mesajGoruldu))
	mux.HandleFunc("GET /api/ev/aliskanlik", s.auth(s.aliskanliklar))
	mux.HandleFunc("POST /api/ev/aliskanlik", s.auth(s.aliskanlikEkle))
	mux.HandleFunc("POST /api/ev/aliskanlik/{id}/gun", s.auth(s.aliskanlikGunu))
	mux.HandleFunc("POST /api/ev/aliskanlik/{id}/sil", s.auth(s.aliskanlikSil))
	mux.HandleFunc("GET /api/ev/is", s.auth(s.evIsleri))
	mux.HandleFunc("POST /api/ev/is", s.auth(s.evIsiEkle))
	mux.HandleFunc("POST /api/ev/is/{id}/devret", s.auth(s.evIsiDevret))
	mux.HandleFunc("POST /api/ev/is/{id}/sil", s.auth(s.evIsiSil))
	mux.HandleFunc("GET /api/ev/yemek", s.auth(s.yemekler))
	mux.HandleFunc("POST /api/ev/yemek", s.auth(s.yemekYaz))
	mux.HandleFunc("POST /api/ev/yemek/eksik", s.auth(s.eksikMalzeme))
	mux.HandleFunc("GET /api/mail", s.auth(s.mailbox))
	mux.HandleFunc("GET /api/github", s.auth(s.githubSayfasi))
	mux.HandleFunc("POST /api/ozet/sabah", s.auth(s.sabahOzeti))
	mux.HandleFunc("GET /api/pomodoro", s.auth(s.pomodoro))
	mux.HandleFunc("GET /api/kartlar", s.auth(s.kartlar))
	mux.HandleFunc("POST /api/kartlar", s.auth(s.kartKaydet))
	mux.HandleFunc("POST /api/kartlar/{id}/sil", s.auth(s.kartSil))
	mux.HandleFunc("GET /api/kartlar/{id}/dene", s.auth(s.kartDene))
	mux.HandleFunc("GET /api/kartlar/simdi", s.auth(s.simdikiKartlar))
	mux.HandleFunc("GET /api/kartlar/zil", s.auth(s.zil))
	mux.HandleFunc("GET /api/gosterge", s.auth(s.gosterge))
	mux.HandleFunc("POST /api/yuz", s.auth(s.face))
	mux.HandleFunc("POST /api/kiara", s.auth(s.ask))
	mux.HandleFunc("POST /api/kiara/onay", s.auth(s.confirm))
	mux.HandleFunc("POST /api/dinle", s.auth(s.listen))
	mux.HandleFunc("GET /api/ses/{id}", s.auth(s.voice))
	mux.HandleFunc("GET /api/ses/deneme", s.auth(s.voiceSample))
	return logRequests(mux)
}

// ---- yardımcılar ----

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func failErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, core.ErrForbidden):
		fail(w, http.StatusForbidden, err.Error())
	case errors.Is(err, core.ErrNotFound):
		fail(w, http.StatusNotFound, err.Error())
	case errors.Is(err, akil.ErrBusy):
		fail(w, http.StatusConflict, err.Error())
	case errors.Is(err, akil.ErrModel):
		fail(w, http.StatusBadGateway, "Kiara'nın beynine şu an ulaşamıyorum, birazdan tekrar dene")
	case errors.Is(err, akil.ErrEmpty), errors.Is(err, akil.ErrNoAsk),
		errors.Is(err, core.ErrEmptyTitle), errors.Is(err, core.ErrBadList), errors.Is(err, core.ErrBadName),
		errors.Is(err, core.ErrBadLook), errors.Is(err, core.ErrBadLang),
		errors.Is(err, core.ErrBadDay), errors.Is(err, core.ErrBadHour), errors.Is(err, core.ErrBadKind), errors.Is(err, core.ErrEmptyText),
		errors.Is(err, core.ErrPast), errors.Is(err, core.ErrPastDay), errors.Is(err, core.ErrTooFar), errors.Is(err, core.ErrBadYear), errors.Is(err, core.ErrBadPicture),
		errors.Is(err, core.ErrBadPerson), errors.Is(err, core.ErrNoPeople), errors.Is(err, core.ErrOldDay), errors.Is(err, core.ErrTooMany):
		fail(w, http.StatusBadRequest, err.Error())
	default:
		log.Printf("hata: %v", err)
		fail(w, http.StatusInternalServerError, "bir şeyler ters gitti")
	}
}

func readJSON(r *http.Request, v any) error {
	return json.NewDecoder(http.MaxBytesReader(nil, r.Body, 16<<10)).Decode(v)
}

func noCache(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		h.ServeHTTP(w, r)
	})
}

func logRequests(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/events" {
			log.Printf("%s %s %s", r.RemoteAddr, r.Method, r.URL.Path)
		}
		h.ServeHTTP(w, r)
	})
}

type ctxKey struct{}

func userFrom(r *http.Request) store.User { return r.Context().Value(ctxKey{}).(store.User) }

func (s *Server) auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(cookieName)
		if err != nil {
			fail(w, http.StatusUnauthorized, "giriş gerekli")
			return
		}
		u, err := s.st.SessionUser(r.Context(), c.Value)
		if err != nil {
			fail(w, http.StatusUnauthorized, "giriş gerekli")
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, u)))
	}
}

// ---- giriş ----

func (s *Server) users(w http.ResponseWriter, r *http.Request) {
	us, err := s.st.Users(r.Context())
	if err != nil {
		failErr(w, err)
		return
	}
	if us == nil {
		us = []store.User{}
	}
	writeJSON(w, 200, us)
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		UserID int64  `json:"user_id"`
		Pin    string `json:"pin"`
	}
	if err := readJSON(r, &in); err != nil {
		fail(w, 400, "geçersiz istek")
		return
	}
	if wait := s.lock.wait(in.UserID); wait > 0 {
		fail(w, http.StatusTooManyRequests, fmt.Sprintf("çok fazla yanlış deneme, %d saniye bekle", int(wait.Seconds())+1))
		return
	}
	u, err := s.st.User(r.Context(), in.UserID)
	if err != nil || bcrypt.CompareHashAndPassword([]byte(u.PinHash), []byte(in.Pin)) != nil {
		s.lock.failed(in.UserID)
		fail(w, http.StatusUnauthorized, "PIN yanlış")
		return
	}
	s.lock.reset(in.UserID)
	b := make([]byte, 24)
	rand.Read(b)
	token := hex.EncodeToString(b)
	if err := s.st.AddSession(r.Context(), token, u.ID); err != nil {
		failErr(w, err)
		return
	}
	if c, err := r.Cookie(cookieName); err == nil { // kişi değişti: önceki oturum açık kalmasın
		s.st.DeleteSession(r.Context(), c.Value)
	}
	http.SetCookie(w, &http.Cookie{
		Name: cookieName, Value: token, Path: "/", HttpOnly: true,
		Expires: time.Now().AddDate(1, 0, 0), // ev ekranları: bir yıl açık kalsın
	})
	s.svc.Log(r.Context(), u, core.EventLogin, u.Name+" giriş yaptı", core.SourceScreen)
	writeJSON(w, 200, u)
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(cookieName); err == nil {
		if u, err := s.st.SessionUser(r.Context(), c.Value); err == nil {
			s.svc.Log(r.Context(), u, core.EventLogout, u.Name+" çıkış yaptı", core.SourceScreen)
		}
		s.st.DeleteSession(r.Context(), c.Value)
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/", MaxAge: -1})
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, userFrom(r)) }

func (s *Server) setAssistant(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"name"`
	}
	if err := readJSON(r, &in); err != nil {
		fail(w, 400, "geçersiz istek")
		return
	}
	name, err := s.svc.SetAssistantName(r.Context(), userFrom(r), in.Name)
	if err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]string{"assistant": name})
}

// ---- görevler ----

func (s *Server) board(w http.ResponseWriter, r *http.Request) {
	b, err := s.svc.Board(r.Context(), userFrom(r))
	if err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 200, b)
}

func (s *Server) addTask(w http.ResponseWriter, r *http.Request) {
	var in struct {
		List  string `json:"list"`
		Title string `json:"title"`
	}
	if err := readJSON(r, &in); err != nil {
		fail(w, 400, "geçersiz istek")
		return
	}
	t, err := s.svc.AddTask(r.Context(), userFrom(r), in.List, in.Title, core.SourceScreen)
	if err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 200, t)
}

func taskID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id, err == nil
}

func (s *Server) setDone(w http.ResponseWriter, r *http.Request) {
	id, ok := taskID(r)
	var in struct {
		Done bool `json:"done"`
	}
	if !ok || readJSON(r, &in) != nil {
		fail(w, 400, "geçersiz istek")
		return
	}
	if err := s.svc.SetDone(r.Context(), userFrom(r), id, in.Done, core.SourceScreen); err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) deleteTask(w http.ResponseWriter, r *http.Request) {
	id, ok := taskID(r)
	if !ok {
		fail(w, 400, "geçersiz istek")
		return
	}
	if err := s.svc.DeleteTask(r.Context(), userFrom(r), id, core.SourceScreen); err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) seen(w http.ResponseWriter, r *http.Request) {
	if err := s.svc.MarkSeen(r.Context(), userFrom(r)); err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// events, Server-Sent Events akışıdır. Eski iPad (iOS 5) WebSocket'in yeni
// sürümünü konuşamadığı için SSE kullanıyoruz.
func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		fail(w, 500, "akış desteklenmiyor")
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("Connection", "keep-alive")
	ch := s.hub.subscribe(userFrom(r).ID)
	defer s.hub.unsubscribe(ch)
	defer s.lg.baglandi(r)()

	fmt.Fprint(w, "retry: 3000\n\n")
	fl.Flush()
	ping := time.NewTicker(20 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case b := <-ch:
			fmt.Fprintf(w, "data: %s\n\n", b)
			fl.Flush()
		case <-ping.C:
			fmt.Fprint(w, ": ping\n\n")
			fl.Flush()
		}
	}
}

// ---- PIN deneme kilidi ----

// pinLock, 5 yanlış PIN'den sonra o kullanıcıyı 1 dakika kilitler.
type pinLock struct {
	mu    sync.Mutex
	fails map[int64]int
	until map[int64]time.Time
}

func newPinLock() *pinLock {
	return &pinLock{fails: map[int64]int{}, until: map[int64]time.Time{}}
}

func (l *pinLock) wait(id int64) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	return time.Until(l.until[id])
}

func (l *pinLock) failed(id int64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.fails[id]++
	if l.fails[id] >= 5 {
		l.until[id] = time.Now().Add(time.Minute)
		l.fails[id] = 0
	}
}

func (l *pinLock) reset(id int64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.fails, id)
	delete(l.until, id)
}
