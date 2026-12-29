package web

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/image/draw"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/store"
)

// Fotoğrafı yükleyen cihaz küçültür (static/foto.js): netbook'un belleği
// telefon fotoğrafını açmaya yetmez, Wi-Fi'ı da yavaş. Konum bilgisi de o
// sırada silinir. Burada sadece ölçüsü denetlenir ve küçük resmi çıkarılır.
const (
	fotoEnBuyuk = 3 << 20 // bayt
	fotoEnUzun  = 1600    // uzun kenar, piksel
	kucukKenar  = 180     // albümdeki küçük kare
)

type fotolar struct {
	kok *os.Root // nil: fotoğraflar kapalı
	yol string
	mu  sync.Mutex // aynı anda tek fotoğraf açılsın (1 GB bellek)
}

type fotoOut struct {
	ID    int64  `json:"id"`
	Adres string `json:"adres"`
	Kucuk string `json:"kucuk"`
	Aile  bool   `json:"aile"`
	Benim bool   `json:"benim"`
}

func fotoDosyasi(id int64) string  { return fmt.Sprintf("%d.jpg", id) }
func kucukDosyasi(id int64) string { return fmt.Sprintf("%d-kucuk.jpg", id) }
func fotoAdresi(id int64) string   { return "/api/foto/" + fotoDosyasi(id) }

// SetFoto, fotoğrafların durduğu klasörü açar (yoksa oluşturur).
func (s *Server) SetFoto(klasor string) error {
	if err := os.MkdirAll(klasor, 0o750); err != nil {
		return err
	}
	kok, err := os.OpenRoot(klasor)
	if err != nil {
		return err
	}
	s.foto.kok, s.foto.yol = kok, klasor
	return nil
}

func (s *Server) fotoYok(w http.ResponseWriter) bool {
	if s.foto.kok == nil {
		fail(w, http.StatusServiceUnavailable, "fotoğraf klasörü açılamadı")
		return true
	}
	return false
}

func fotoCikti(p store.Photo, u store.User) fotoOut {
	return fotoOut{p.ID, fotoAdresi(p.ID), "/api/foto/" + kucukDosyasi(p.ID), p.Shared, p.OwnerID == u.ID}
}

func (s *Server) fotoListesi(w http.ResponseWriter, r *http.Request) {
	if s.fotoYok(w) {
		return
	}
	u := userFrom(r)
	ps, err := s.st.Photos(r.Context(), u.ID)
	if err != nil {
		failErr(w, err)
		return
	}
	out := []fotoOut{}
	for _, p := range ps {
		out = append(out, fotoCikti(p, u))
	}
	writeJSON(w, 200, out)
}

// fotoVer, "12.jpg" ya da "12-kucuk.jpg" verir: aile fotoğrafını herkese, kişisel olanı sadece sahibine.
func (s *Server) fotoVer(w http.ResponseWriter, r *http.Request) {
	if s.fotoYok(w) {
		return
	}
	dosya := r.PathValue("dosya")
	no, _ := strings.CutSuffix(dosya, ".jpg")
	no, _ = strings.CutSuffix(no, "-kucuk")
	id, err := strconv.ParseInt(no, 10, 64)
	if err != nil || dosya != fotoDosyasi(id) && dosya != kucukDosyasi(id) {
		failErr(w, store.ErrNotFound)
		return
	}
	p, err := s.st.Photo(r.Context(), id)
	if err == nil && !p.Shared && p.OwnerID != userFrom(r).ID {
		err = store.ErrNotFound
	}
	if err != nil {
		failErr(w, err)
		return
	}
	f, err := s.foto.kok.Open(dosya)
	if err != nil {
		failErr(w, store.ErrNotFound)
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		failErr(w, err)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	// Wi-Fi yavaş: tablet bir kez indirsin, hep saklasın (numaranın fotoğrafı hiç değişmez).
	// Vary: kişi değişince oturum çerezi de değişir, saklanan ötekine gösterilmez.
	w.Header().Set("Cache-Control", "private, max-age=31536000")
	w.Header().Set("Vary", "Cookie")
	http.ServeContent(w, r, "", st.ModTime(), f)
}

var errFoto = errors.New("bu fotoğraf okunamadı")

// kucukResim, fotoğrafı açar (bozuksa hata) ve ortasından küçük bir kare çıkarır.
func kucukResim(b []byte) ([]byte, error) {
	c, err := jpeg.DecodeConfig(bytes.NewReader(b))
	if err != nil || c.Width < 1 || c.Height < 1 || c.Width > fotoEnUzun || c.Height > fotoEnUzun {
		return nil, errFoto
	}
	m, err := jpeg.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, errFoto
	}
	k := min(c.Width, c.Height)
	sol := m.Bounds().Min.Add(image.Pt((c.Width-k)/2, (c.Height-k)/2))
	hedef := image.NewRGBA(image.Rect(0, 0, kucukKenar, kucukKenar))
	draw.ApproxBiLinear.Scale(hedef, hedef.Bounds(), m, image.Rectangle{Min: sol, Max: sol.Add(image.Pt(k, k))}, draw.Src, nil)
	var out bytes.Buffer
	err = jpeg.Encode(&out, hedef, &jpeg.Options{Quality: 70})
	return out.Bytes(), err
}

// fotoYukle, küçültülmüş JPEG'i isteğin gövdesinden alır. "?aile=1": herkes görür.
func (s *Server) fotoYukle(w http.ResponseWriter, r *http.Request) {
	if s.fotoYok(w) {
		return
	}
	if diskDolu(s.foto.yol) {
		fail(w, http.StatusInsufficientStorage, "netbook'un diskinde yer kalmadı")
		return
	}
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, fotoEnBuyuk))
	if err != nil {
		var buyuk *http.MaxBytesError
		if errors.As(err, &buyuk) {
			fail(w, http.StatusRequestEntityTooLarge, "fotoğraf çok büyük")
		} else {
			failErr(w, err)
		}
		return
	}
	s.foto.mu.Lock()
	kucuk, err := kucukResim(b)
	s.foto.mu.Unlock()
	if err != nil {
		fail(w, 400, errFoto.Error())
		return
	}
	u := userFrom(r)
	p, err := s.st.AddPhoto(r.Context(), store.Photo{OwnerID: u.ID, Shared: r.URL.Query().Get("aile") == "1", CreatedAt: time.Now().Unix()})
	if err != nil {
		failErr(w, err)
		return
	}
	err = s.foto.kok.WriteFile(fotoDosyasi(p.ID), b, 0o640)
	if err == nil {
		err = s.foto.kok.WriteFile(kucukDosyasi(p.ID), kucuk, 0o640)
	}
	if err != nil {
		s.fotoDosyalariniSil(p.ID)
		s.st.DeletePhoto(r.Context(), u.ID, p.ID)
		failErr(w, err)
		return
	}
	writeJSON(w, 200, fotoCikti(p, u))
}

func (s *Server) fotoDosyalariniSil(id int64) {
	s.foto.kok.Remove(fotoDosyasi(id))
	s.foto.kok.Remove(kucukDosyasi(id))
}

// fotoPaylas, fotoğrafı aileye açar ya da kapatır. Sadece sahibi yapabilir.
func (s *Server) fotoPaylas(w http.ResponseWriter, r *http.Request) {
	id, ok := taskID(r)
	var in struct {
		Aile bool `json:"aile"`
	}
	if !ok || readJSON(r, &in) != nil {
		fail(w, 400, "geçersiz istek")
		return
	}
	if err := s.st.SharePhoto(r.Context(), userFrom(r).ID, id, in.Aile); err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// fotoSil, sadece sahibinin isteğiyle siler.
func (s *Server) fotoSil(w http.ResponseWriter, r *http.Request) {
	id, ok := taskID(r)
	if !ok || s.foto.kok == nil {
		fail(w, 400, "geçersiz istek")
		return
	}
	if err := s.st.DeletePhoto(r.Context(), userFrom(r).ID, id); err != nil {
		failErr(w, err)
		return
	}
	s.fotoDosyalariniSil(id)
	writeJSON(w, 200, map[string]bool{"ok": true})
}
