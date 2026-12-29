package web

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/sys/unix"
)

const (
	sarkiEnBuyuk = 100 << 20 // bir dosya, bayt
	diskBosKalan = 5 << 30   // müzik ve fotoğraflar diski doldurup Kiara'yı durdurmasın
	yarimSarki   = ".yarim-" // yüklemesi süren dosyanın ön eki
)

// Eski Android ve iPad'in de çaldığı türler.
var sarkiTurleri = map[string]string{".mp3": "audio/mpeg", ".m4a": "audio/mp4"}

var errSarkiAdi = errors.New("bu dosya adı olmaz (mp3 ya da m4a olmalı)")

type muzik struct {
	kok     *os.Root // nil: müzik kapalı
	yol     string
	anahtar string // şarkı adresine eklenir: bazı eski oynatıcılar çerez yollamaz
}

type sarki struct {
	Ad    string `json:"ad"`
	Adres string `json:"adres"`
}

// SetMuzik, şarkıların durduğu klasörü açar (yoksa oluşturur).
func (s *Server) SetMuzik(klasor string) error {
	if err := os.MkdirAll(klasor, 0o750); err != nil {
		return err
	}
	kok, err := os.OpenRoot(klasor)
	if err != nil {
		return err
	}
	// elektrik kesilmiş yarım yüklemeler
	yarimlar, _ := filepath.Glob(filepath.Join(klasor, yarimSarki+"*"))
	for _, y := range yarimlar {
		os.Remove(y)
	}
	b := make([]byte, 16)
	rand.Read(b)
	s.muzik = muzik{kok: kok, yol: klasor, anahtar: hex.EncodeToString(b)}
	return nil
}

// sarkiAdi, adın klasörden çıkmadığını ve türünün çalınabilir olduğunu denetler.
func sarkiAdi(ad string) (string, error) {
	ad = strings.TrimSpace(ad)
	if ad == "" || len(ad) > 200 || !utf8.ValidString(ad) || strings.HasPrefix(ad, ".") ||
		strings.ContainsAny(ad, `/\`) || strings.ContainsFunc(ad, unicode.IsControl) ||
		sarkiTurleri[strings.ToLower(path.Ext(ad))] == "" {
		return "", errSarkiAdi
	}
	return ad, nil
}

// diskDolu, yolun diskinde yükleme için yeterli yer kalmadıysa true.
func diskDolu(yol string) bool {
	var d unix.Statfs_t
	return unix.Statfs(yol, &d) == nil && uint64(d.Bavail)*uint64(d.Bsize) < diskBosKalan
}

func (s *Server) muzikYok(w http.ResponseWriter) bool {
	if s.muzik.kok == nil {
		fail(w, http.StatusServiceUnavailable, "müzik klasörü açılamadı")
		return true
	}
	return false
}

func (s *Server) sarkilar(w http.ResponseWriter, r *http.Request) {
	if s.muzikYok(w) {
		return
	}
	es, err := fs.ReadDir(s.muzik.kok.FS(), ".")
	if err != nil {
		failErr(w, err)
		return
	}
	out := []sarki{}
	for _, e := range es {
		if ad, err := sarkiAdi(e.Name()); err == nil && e.Type().IsRegular() {
			out = append(out, sarki{strings.TrimSuffix(ad, path.Ext(ad)), "/api/muzik/" + url.PathEscape(ad) + "?k=" + s.muzik.anahtar})
		}
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Ad) < strings.ToLower(out[j].Ad) })
	writeJSON(w, 200, out)
}

// sarkiVer, listedeki anahtarla çalışır (listeyi sadece giriş yapan alır); ileri sarma için Range destekler.
func (s *Server) sarkiVer(w http.ResponseWriter, r *http.Request) {
	if s.muzikYok(w) {
		return
	}
	if subtle.ConstantTimeCompare([]byte(r.URL.Query().Get("k")), []byte(s.muzik.anahtar)) != 1 {
		fail(w, http.StatusUnauthorized, "giriş gerekli")
		return
	}
	ad, err := sarkiAdi(r.PathValue("ad"))
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	f, err := s.muzik.kok.Open(ad)
	if err != nil {
		fail(w, http.StatusNotFound, "kayıt bulunamadı")
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		fail(w, http.StatusNotFound, "kayıt bulunamadı")
		return
	}
	w.Header().Set("Content-Type", sarkiTurleri[strings.ToLower(path.Ext(ad))])
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, "", st.ModTime(), f)
}

// sarkiYukle, dosyayı isteğin gövdesinden alır. Yarım kalan yükleme listeye girmez.
func (s *Server) sarkiYukle(w http.ResponseWriter, r *http.Request) {
	if s.muzikYok(w) {
		return
	}
	ad, err := sarkiAdi(r.URL.Query().Get("ad"))
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	if _, err := s.muzik.kok.Stat(ad); err == nil {
		fail(w, http.StatusConflict, "bu şarkı zaten var")
		return
	}
	if diskDolu(s.muzik.yol) {
		fail(w, http.StatusInsufficientStorage, "netbook'un diskinde yer kalmadı")
		return
	}
	b := make([]byte, 8)
	rand.Read(b)
	gecici := yarimSarki + hex.EncodeToString(b)
	f, err := s.muzik.kok.OpenFile(gecici, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o640)
	if err != nil {
		failErr(w, err)
		return
	}
	n, err := io.Copy(f, http.MaxBytesReader(w, r.Body, sarkiEnBuyuk))
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil && n > 0 {
		err = s.muzik.kok.Rename(gecici, ad)
	}
	if err != nil || n == 0 {
		s.muzik.kok.Remove(gecici)
		var buyuk *http.MaxBytesError
		switch {
		case errors.As(err, &buyuk):
			fail(w, http.StatusRequestEntityTooLarge, "dosya çok büyük (en fazla 100 MB)")
		case err == nil:
			fail(w, 400, "dosya boş")
		default:
			failErr(w, err)
		}
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) sarkiSil(w http.ResponseWriter, r *http.Request) {
	if s.muzikYok(w) {
		return
	}
	ad, err := sarkiAdi(r.PathValue("ad"))
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	if err := s.muzik.kok.Remove(ad); err != nil {
		fail(w, http.StatusNotFound, "kayıt bulunamadı")
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}
