package web

import (
	"encoding/json"
	"sync"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/store"
)

// hub, açık ekranlara (SSE) olayları dağıtır.
type hub struct {
	mu   sync.Mutex
	subs map[chan []byte]int64 // hangi kişinin ekranı; 0 = LG'nin kendi ekranı, hepsini alır
}

// NewHub, core.Service'e verilecek bildirimciyi üretir.
func NewHub() *hub { return &hub{subs: map[chan []byte]int64{}} }

func (h *hub) subscribe(userID int64) chan []byte {
	ch := make(chan []byte, 16)
	h.mu.Lock()
	h.subs[ch] = userID
	h.mu.Unlock()
	return ch
}

func (h *hub) unsubscribe(ch chan []byte) {
	h.mu.Lock()
	delete(h.subs, ch)
	h.mu.Unlock()
}

// acik, şu an açık ekranı olan kişilerdir (LG hariç).
func (h *hub) acik() map[int64]bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := map[int64]bool{}
	for _, who := range h.subs {
		if who != 0 {
			out[who] = true
		}
	}
	return out
}

// Publish, core.Notifier'ı karşılar: olayı görmesi gereken ekranlara yollar.
func (h *hub) Publish(e store.Event) {
	b, err := json.Marshal(e)
	if err != nil {
		return
	}
	h.sendTo(e.OnlyFor, b)
}

// sendTo, mesajı sadece o kişinin ekranlarına (ve LG'ye) yollar; 0 = herkese.
// Yavaş bir ekran diğerlerini bekletmez.
func (h *hub) sendTo(userID int64, b []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch, who := range h.subs {
		if userID != 0 && who != 0 && who != userID {
			continue
		}
		select {
		case ch <- b:
		default:
		}
	}
}
