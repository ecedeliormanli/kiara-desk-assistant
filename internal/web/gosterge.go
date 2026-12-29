package web

import (
	"net/http"
	"sync"
	"time"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/ekran"
	"github.com/ecedeliormanli/kiara-desk-assistant/internal/ekran/veri"
	"github.com/ecedeliormanli/kiara-desk-assistant/internal/store"
)

// olcer, netbook'un ölçümünü tabletlere paylaştırır: kaç tablet sorarsa
// sorsun /proc'a en çok saniyede bir bakılır.
type olcer struct {
	mu  sync.Mutex
	o   ekran.Olcer
	son ekran.Sistem
	at  time.Time
}

func (o *olcer) oku() ekran.Sistem {
	o.mu.Lock()
	defer o.mu.Unlock()
	if now := time.Now(); now.Sub(o.at) >= time.Second {
		o.son, o.at = o.o.Oku(now), now
	}
	return o.son
}

type gostergeOlay struct {
	ID    int64  `json:"id"`
	Metin string `json:"metin"`
}

type gostergeSayac struct {
	Ad    string `json:"ad"`
	Vakit int64  `json:"vakit"`
	Sayac bool   `json:"sayac"` // zamanlayıcı mı, hatırlatma mı
	Butun bool   `json:"butun_gun"`
}

// gosterge, LG'nin havalı ekranının tabletteki halini besler. Herkes sadece
// kendi görevlerini ve hatırlatmalarını görür; GitHub ve harcama cihaz sahibinindir.
func (s *Server) gosterge(w http.ResponseWriter, r *http.Request) {
	ctx, u := r.Context(), userFrom(r)
	sahibi := s.lg.ayar.sahibi(u)
	d, err := s.kisiDurumu(ctx, u, sahibi)
	if err != nil {
		failErr(w, err)
		return
	}
	es, err := s.st.RecentEvents(ctx, 10)
	if err != nil {
		failErr(w, err)
		return
	}
	olaylar := []gostergeOlay{}
	for i := len(es) - 1; i >= 0; i-- { // eskiden yeniye
		if m, ok := s.olayMetni(ctx, u, es[i]); ok {
			olaylar = append(olaylar, gostergeOlay{es[i].ID, m})
		}
	}
	sayaclar := []gostergeSayac{}
	for _, tur := range []string{store.KindTimer, store.KindReminder} {
		rs, err := s.st.Reminders(ctx, u.ID, tur)
		if err != nil {
			failErr(w, err)
			return
		}
		for _, h := range rs {
			sayaclar = append(sayaclar, gostergeSayac{h.Text, h.DueAt, tur == store.KindTimer, h.AllDay})
		}
	}
	y := s.olcer.oku()
	writeJSON(w, 200, struct {
		*veri.Durum
		Sahibi   bool            `json:"sahibi"`
		Simdi    int64           `json:"simdi"` // tabletin saati yanlış olabilir
		Sistem   map[string]any  `json:"sistem"`
		Olaylar  []gostergeOlay  `json:"olaylar"`
		Sayaclar []gostergeSayac `json:"sayaclar"`
	}{d, sahibi, time.Now().UnixMilli(), map[string]any{
		"cpu": y.CPU, "ram": y.RAMUsed, "ram_top": y.RAMTotal, "ag": y.Net, "sinyal": y.Signal, "sicaklik": y.Temp,
		"disk": y.DiskUsed, "disk_top": y.DiskAll, "uyanik": int64(y.Uptime.Seconds()),
	}, olaylar, sayaclar})
}
