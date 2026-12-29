package araclar

import (
	"testing"
	"time"
)

func TestVakitVeSure(t *testing.T) {
	now := time.Date(2026, 12, 26, 10, 0, 0, 0, trt)
	for _, c := range []struct{ msg, zaman, kalan string }{
		{"yarın öğleden sonra annemi aramayı hatırlat", "27 15:00", "annemi aramayı"},
		{"öğleden sonra 3'te toplantıyı hatırlat", "26 15:00", "toplantıyı"},
		{"yarın öğleden önce ilacı hatırlat", "27 09:00", "ilacı"},
		{"yarın öğlen ilacı hatırlat", "27 13:00", "ilacı"},
		{"akşam 8'de çöpü hatırlat", "26 20:00", "çöpü"},
		{"remind me tomorrow afternoon to call mom", "27 15:00", "call mom"},
	} {
		m := yeniMetin(c.msg)
		v, ok := m.vakit(now)
		m.silHepsi(remRe)
		if got := v.Format("02 15:04"); !ok || got != c.zaman || m.kalan() != c.kalan {
			t.Errorf("%q → %s, %q", c.msg, got, m.kalan())
		}
	}
	for msg, want := range map[string]time.Duration{
		"yetmiş dakika kur": 70 * time.Minute, "seksen beş dakika kur": 85 * time.Minute,
		"bir buçuk saat kur": 90 * time.Minute, "1 saat 30 dk": 90 * time.Minute,
	} {
		if got := yeniMetin(msg).sure(); got != want {
			t.Errorf("%q → %s", msg, got)
		}
	}
}
