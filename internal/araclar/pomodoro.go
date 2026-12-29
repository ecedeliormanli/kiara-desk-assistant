package araclar

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/store"
)

// Pomodoro: 25 dakika çalış, 5 dakika mola, 4 tur. Sayacı hatırlatmalarla
// aynı tabloda durur (store.KindPomodoro) ve onlarla birlikte çalar, böylece
// sayfa yenilense de netbook yeniden başlasa da kaldığı yerden sürer.
// Kaydın yazısı aşama ve turdur: "calis 1", "mola 1".
const (
	PomodoroCalis = "calis"
	PomodoroMola  = "mola"

	calisSuresi    = 25 * time.Minute
	molaSuresi     = 5 * time.Minute
	pomodoroTur    = 4
	pomodoroKarti  = 60              // saniye: mola kartı bütün molayı kapatmasın
	pomodoroGecmis = 2 * time.Minute // netbook kapalıyken bundan eski kaldıysa sürdürme
)

// PomodoroDurum, yüzdeki sayacın bilgisidir. Süreler saniyedir: tabletin
// saati yanlış olabilir, bitiş saati değil kalan süre gönderilir.
type PomodoroDurum struct {
	Asama string `json:"asama"` // PomodoroCalis, PomodoroMola
	Tur   int    `json:"tur"`
	Turu  int    `json:"tur_sayisi"`
	Kalan int64  `json:"kalan"`
	Sure  int64  `json:"sure"`
}

func asamaSuresi(asama string) time.Duration {
	if asama == PomodoroMola {
		return molaSuresi
	}
	return calisSuresi
}

func pomodoroDurumu(r store.Reminder, now time.Time) *PomodoroDurum {
	asama, tur, _ := strings.Cut(r.Text, " ")
	n, _ := strconv.Atoi(tur)
	return &PomodoroDurum{Asama: asama, Tur: n, Turu: pomodoroTur, Kalan: max(0, r.DueAt-now.Unix()), Sure: int64(asamaSuresi(asama).Seconds())}
}

// Pomodoro, kişinin süren pomodorosudur; yoksa nil.
func (t *Tools) Pomodoro(ctx context.Context, userID int64) (*PomodoroDurum, error) {
	rs, err := t.st.Reminders(ctx, userID, store.KindPomodoro)
	if err != nil || len(rs) == 0 {
		return nil, err
	}
	return pomodoroDurumu(rs[0], t.now()), nil
}

// pomodoroAsama, yeni aşamayı başlatır ve kişinin yüzlerine duyurur.
func (t *Tools) pomodoroAsama(ctx context.Context, userID int64, asama string, tur int) error {
	now := t.now()
	r, err := t.st.AddReminder(ctx, store.Reminder{UserID: userID, Kind: store.KindPomodoro, Text: fmt.Sprintf("%s %d", asama, tur),
		DueAt: now.Add(asamaSuresi(asama)).Unix(), CreatedAt: now.Unix()})
	if err == nil && t.face != nil {
		t.face.Pomodoro(userID, pomodoroDurumu(r, now))
	}
	return err
}

func (t *Tools) pomodoroDurdur(ctx context.Context, userID int64) (vardi bool, err error) {
	rs, err := t.st.Reminders(ctx, userID, store.KindPomodoro)
	if err != nil {
		return false, err
	}
	for _, r := range rs {
		if err := t.st.CancelReminder(ctx, userID, r.ID, t.now().Unix()); err != nil {
			return false, err
		}
	}
	if len(rs) > 0 && t.face != nil {
		t.face.Pomodoro(userID, nil)
	}
	return len(rs) > 0, nil
}

var pomodoroBitirRe = regexp.MustCompile(`\b(bitir\w*|bitsin|dur|yeter)\b`)

// pomodoroCumle: "pomodoro", "pomodoro başlat", "pomodoroyu durdur", "pomodoro ne kadar kaldı".
func (t *Tools) pomodoroCumle(ctx context.Context, u store.User, m *metin, en bool) (string, bool, error) {
	if iptalRe.MatchString(m.kat) || pomodoroBitirRe.MatchString(m.kat) {
		vardi, err := t.pomodoroDurdur(ctx, u.ID)
		if err != nil {
			return "", false, err
		}
		if !vardi {
			return dil(en, "Süren bir pomodoro yok.", "There's no pomodoro running."), true, nil
		}
		return dil(en, "Pomodoroyu bitirdim.", "Pomodoro stopped."), true, nil
	}
	p, err := t.Pomodoro(ctx, u.ID)
	if err != nil {
		return "", false, err
	}
	if p != nil { // yanlışlıkla ikinci kez basınca baştan başlamasın
		return pomodoroKalan(p, en) + "\n" + dil(en, "Bitirmek için \"pomodoroyu durdur\" de.", "Say \"stop the pomodoro\" to end it."), true, nil
	}
	if kalanRe.MatchString(m.kat) {
		return dil(en, "Süren bir pomodoro yok.", "There's no pomodoro running."), true, nil
	}
	if err := t.pomodoroAsama(ctx, u.ID, PomodoroCalis, 1); err != nil {
		return "", false, err
	}
	return dil(en, "Pomodoro başladı: 25 dakika çalış, 5 dakika mola, 4 tur. Kolay gelsin!",
		"Pomodoro started: 25 minutes of work, 5 minutes of break, 4 rounds. Good luck!"), true, nil
}

func pomodoroKalan(p *PomodoroDurum, en bool) string {
	k := kalanYaz(time.Duration(p.Kalan) * time.Second)
	if p.Asama == PomodoroMola {
		return dil(en, "Molanın bitmesine "+k+" kaldı.", k+" of break left.")
	}
	return dil(en, fmt.Sprintf("%d. turdasın, molaya %s kaldı.", p.Tur, k), fmt.Sprintf("Round %d, %s until your break.", p.Tur, k))
}

// pomodoroCaldi, süresi dolan aşamadan sonrakine geçer. Sözler hep aynı kalsın:
// söylenmiş cümle diskten gelir, ses harfi harcamaz.
func (t *Tools) pomodoroCaldi(ctx context.Context, u store.User, r store.Reminder) error {
	now, en := t.now(), u.English()
	if now.Sub(time.Unix(r.DueAt, 0)) > pomodoroGecmis {
		if t.face != nil {
			t.face.Pomodoro(u.ID, nil)
		}
		return nil
	}
	p := pomodoroDurumu(r, now)
	title, line, asama, tur := dil(en, "Mola zamanı!", "Break time!"), dil(en, "5 dakika dinlen, biraz kalk gez.", "Rest for 5 minutes, get up and stretch."), PomodoroMola, p.Tur
	switch {
	case p.Asama == PomodoroMola:
		title, line, asama, tur = dil(en, "Mola bitti!", "Break is over!"), dil(en, "Hadi, 25 dakika daha.", "Let's go, 25 more minutes."), PomodoroCalis, p.Tur+1
	case p.Tur >= pomodoroTur:
		title, line, asama = dil(en, "Pomodoro bitti!", "Pomodoro finished!"), dil(en, "4 turu da tamamladın, aferin sana.", "You finished all 4 rounds, well done."), ""
	}
	var err error
	if asama != "" {
		err = t.pomodoroAsama(ctx, u.ID, asama, tur)
	} else if t.face != nil {
		t.face.Pomodoro(u.ID, nil)
	}
	if t.face != nil {
		t.face.Alarm(u.ID, title, []string{line}, pomodoroKarti)
	}
	return err
}
