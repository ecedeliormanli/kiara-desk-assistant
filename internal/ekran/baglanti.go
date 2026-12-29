package ekran

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
)

const (
	yenidenDene = 3 * time.Second
	sessizlik   = 50 * time.Second // sunucu en geç 15 sn'de bir yazar
)

// Haber, bağlantıdan gelen bir şeydir: ya mesaj ya da bağlantı durumu.
type Haber struct {
	Bagli bool
	Mesaj *Mesaj
}

// Dinle, sunucunun akışını okur; koparsa kendiliğinden yeniden bağlanır.
func Dinle(ctx context.Context, url string, ch chan<- Haber) {
	for ctx.Err() == nil {
		akis(ctx, url, ch)
		gonder(ctx, ch, Haber{})
		select {
		case <-ctx.Done():
		case <-time.After(yenidenDene):
		}
	}
}

func gonder(ctx context.Context, ch chan<- Haber, h Haber) {
	select {
	case ch <- h:
	case <-ctx.Done():
	}
}

func akis(ctx context.Context, url string, ch chan<- Haber) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	bekci := time.AfterFunc(sessizlik, cancel)
	defer bekci.Stop()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return errors.New(resp.Status)
	}
	gonder(ctx, ch, Haber{Bagli: true})
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 0, 16<<10), 1<<20)
	for sc.Scan() {
		bekci.Reset(sessizlik)
		satir, ok := strings.CutPrefix(sc.Text(), "data: ")
		if !ok {
			continue
		}
		var m Mesaj
		if json.Unmarshal([]byte(satir), &m) == nil {
			gonder(ctx, ch, Haber{Bagli: true, Mesaj: &m})
		}
	}
	return sc.Err()
}
