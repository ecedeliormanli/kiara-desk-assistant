package web

import (
	"net/http"
	"time"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/github"
	"github.com/ecedeliormanli/kiara-desk-assistant/internal/store"
)

const (
	githubBirlesen = 20               // sayfada en çok bu kadar birleşen PR durur
	githubEski     = 30 * time.Minute // bundan eskiyse GitHub'a ulaşılamıyordur
)

type githubPR struct {
	Depo   string `json:"depo"` // efe/kiara
	No     int    `json:"no"`
	Baslik string `json:"baslik"`
	Durum  string `json:"durum,omitempty"` // açıksa
	Onem   bool   `json:"onem,omitempty"`  // sahibini bekliyor ya da kırık
	Vakit  string `json:"vakit,omitempty"` // birleştiyse: bugünse saat, değilse gün.ay
}

type githubSayfa struct {
	Var      bool       `json:"var"` // bu kişiye GitHub sayfası var mı
	Bakis    string     `json:"bakis,omitempty"`
	Eski     bool       `json:"eski,omitempty"`
	Acik     []githubPR `json:"acik"`
	Birlesen []githubPR `json:"birlesen"`
}

// githubSayfasi, menüdeki GitHub sayfasını doldurur. Sadece sahibi (-github-kisi) görür;
// başkasına "var: false" döner, menüsünde kutusu da çıkmaz. GitHub'a yeniden
// sormaz, takibin son baktığını verir.
func (s *Server) githubSayfasi(w http.ResponseWriter, r *http.Request) {
	u, a := userFrom(r), s.lg.ayar
	d := githubSayfa{Acik: []githubPR{}, Birlesen: []githubPR{}}
	if a.GitHub == nil || !a.sahibi(u) {
		writeJSON(w, 200, d)
		return
	}
	d.Var = true
	if snap := a.GitHub(); snap != nil {
		now := time.Now()
		d.Bakis, d.Eski = kisaVakit(snap.At, now), now.Sub(snap.At) > githubEski
		for _, p := range acikPRlar(snap) {
			g := githubPR{Depo: p.Repo, No: p.Number, Baslik: p.Title}
			g.Durum, g.Onem, _ = prDurumu(p, u.English())
			d.Acik = append(d.Acik, g)
		}
		for _, p := range snap.Recent[:min(len(snap.Recent), githubBirlesen)] {
			d.Birlesen = append(d.Birlesen, githubPR{Depo: p.Repo, No: p.Number, Baslik: p.Title, Vakit: kisaVakit(p.MergedAt, now)})
		}
	}
	writeJSON(w, 200, d)
}

// kisaVakit: bugünse saat, değilse gün.ay (tabletin saati yanlış olabilir, netbook'unki doğru).
func kisaVakit(t, now time.Time) string {
	t, now = t.Local(), now.Local()
	if t.YearDay() == now.YearDay() && t.Year() == now.Year() {
		return t.Format("15:04")
	}
	return t.Format("02.01")
}

// GitHubKarti, takipteki bir değişikliği kişinin yüzünde gösterir; kartın
// düğmesi GitHub sayfasını açar.
func (s *Server) GitHubKarti(u store.User, c github.Change) {
	s.SetFace(FaceCommand{Mode: FaceShowing, Title: github.TitleIn(c.Title, u.English()), Lines: c.Lines, Secs: 30, For: u.ID, Panel: "github"})
}
