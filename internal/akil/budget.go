package akil

import (
	"context"
	"strings"
	"time"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/store"
)

// Claude Haiku 5.5 fiyatı, milyon token başına dolar (100 bin tokenın altındaki istekler).
const (
	PriceInputPerMTok  = 0.10
	PriceOutputPerMTok = 0.50
)

// Cost, token sayılarının dolar karşılığıdır.
func Cost(in, out int64) float64 {
	return float64(in)/1e6*PriceInputPerMTok + float64(out)/1e6*PriceOutputPerMTok
}

// Limits, Kiara'nın kendi frenleridir. Console'daki harcama limiti en son frendir.
type Limits struct {
	MonthlyUSD    float64         // ay boyunca tüm ev için en fazla bu kadar (0 = sınırsız)
	DailyMessages int             // kişi başı günlük mesaj sınırı (0 = sınırsız)
	Unlimited     map[string]bool // günlük sınıra takılmayanlar (küçük harf isim)
}

// UnlimitedNames, "Efe, Cem" gibi bir yazıyı Limits.Unlimited'a çevirir.
func UnlimitedNames(s string) map[string]bool {
	m := map[string]bool{}
	for _, n := range strings.Split(s, ",") {
		if n = strings.TrimSpace(n); n != "" {
			m[strings.ToLower(n)] = true
		}
	}
	return m
}

func dayKey(t time.Time) string   { return t.Format("2006-01-02") }
func monthKey(t time.Time) string { return t.Format("2006-01") + "-01" }

// MonthCost, bu ayın şimdiye kadarki harcamasıdır (dolar).
func (b *Brain) MonthCost(ctx context.Context) (float64, error) {
	return MonthCost(ctx, b.svc.Store(), b.now())
}

// MonthCost, now'ın ayında şimdiye kadar harcanan dolardır.
func MonthCost(ctx context.Context, st *store.Store, now time.Time) (float64, error) {
	us, err := st.UsageSince(ctx, monthKey(now))
	if err != nil {
		return 0, err
	}
	var total float64
	for _, u := range us {
		total += Cost(u.InputTokens, u.OutputTokens)
	}
	return total, nil
}

// checkLimits, kişi konuşabilir mi diye bakar. Konuşamıyorsa Kiara'nın
// söyleyeceği cümleyi döner (bu bir hata değil, nazik bir cevap).
func (b *Brain) checkLimits(ctx context.Context, u store.User) (string, error) {
	if b.limits.MonthlyUSD > 0 {
		spent, err := b.MonthCost(ctx)
		if err != nil {
			return "", err
		}
		if spent >= b.limits.MonthlyUSD {
			if u.English() {
				return "I've used up this month's chat budget, I'll be back at the start of next month! You can still do everything on the screen.", nil
			}
			return "Bu ayki konuşma hakkım bitti, ay başında yine buradayım! Ekrandan her şeyi yapmaya devam edebilirsin.", nil
		}
	}
	if b.limits.DailyMessages > 0 && !b.limits.Unlimited[strings.ToLower(u.Name)] {
		us, err := b.svc.Store().UsageSince(ctx, dayKey(b.now()))
		if err != nil {
			return "", err
		}
		for _, x := range us {
			if x.UserID == u.ID && x.Messages >= int64(b.limits.DailyMessages) {
				if u.English() {
					return "You've used up today's chats, let's talk again tomorrow! You can still add tasks on the screen.", nil
				}
				return "Bugünlük konuşma hakkın doldu, yarın yine konuşuruz! Görevleri ekrandan ekleyebilirsin.", nil
			}
		}
	}
	return "", nil
}

func (b *Brain) record(ctx context.Context, u store.User, msgs, in, out int64) {
	b.svc.Store().AddUsage(ctx, store.Usage{
		Day: dayKey(b.now()), UserID: u.ID, Messages: msgs, InputTokens: in, OutputTokens: out,
	})
}
