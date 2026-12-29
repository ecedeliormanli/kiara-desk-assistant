package ekran

import (
	"context"
	"fmt"
	"runtime"
	"strings"
	"syscall"
	"time"
)

// Rapor, hız ölçümüdür.
type Rapor struct {
	Ekran     string
	Sure      time.Duration
	Kare      int
	IsMs      float64 // kare başına ortalama iş
	EnYavas   time.Duration
	CPU       float64 // tek çekirdeğin yüzdesi
	KarePerSn float64
	Hedef     int
	BellekMB  float64
	Yavasladi int // kaç kez kendiliğinden yavaşladı
}

// Akici, tam ekranı kurmaya yetecek hız var mı.
func (r Rapor) Akici() bool { return r.KarePerSn >= .9*float64(r.Hedef) && r.CPU < 50 }

func (r Rapor) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "Ekran           : %s\n", r.Ekran)
	fmt.Fprintf(&b, "Hız             : saniyede %.1f kare (hedef %d)\n", r.KarePerSn, r.Hedef)
	fmt.Fprintf(&b, "Kare başına iş  : ortalama %.1f ms, en yavaş %.1f ms\n", r.IsMs, float64(r.EnYavas.Microseconds())/1000)
	fmt.Fprintf(&b, "İşlemci payı    : %%%.0f (bir çekirdeğin)\n", r.CPU)
	fmt.Fprintf(&b, "Bellek          : %.0f MB\n", r.BellekMB)
	if r.Akici() {
		b.WriteString("Sonuç           : AKICI\n")
	} else {
		b.WriteString("Sonuç           : YAVAŞ, hafifletmek lazım\n")
	}
	return b.String()
}

func cpuTime() time.Duration {
	var u syscall.Rusage
	syscall.Getrusage(syscall.RUSAGE_SELF, &u)
	return time.Duration(u.Utime.Nano() + u.Stime.Nano())
}

// Dongu, ekranı saniyede fps kez çizer. once her kareden önce çağrılır
// (mesajları işlemek için). gorunur false dönerse çizmez, bekler.
func Dongu(ctx context.Context, s *Sahne, yuzey Surface, fps int, gorunur func() bool, once func()) Rapor {
	r := Rapor{Hedef: fps}
	aralik := time.Second / time.Duration(fps)
	tik := time.NewTicker(aralik)
	defer tik.Stop()
	basla, cpu := time.Now(), cpuTime()
	son, gizli := basla, false
	var is time.Duration
	var pay float64 // son karelerde işin, kare aralığına oranı
	for ctx.Err() == nil {
		now := time.Now()
		once()
		if !gorunur() {
			gizli, son = true, now
			select {
			case <-ctx.Done():
			case <-time.After(300 * time.Millisecond):
			}
			continue
		}
		if gizli {
			gizli = false
			// Diğer konsoldan kalan yazılar kenarlarda durmasın.
			if fb, ok := yuzey.(*Framebuffer); ok {
				fb.Black()
			}
			s.c.Redraw()
		}
		s.Ciz(now, now.Sub(son))
		son = now
		s.c.Flush(yuzey)
		d := time.Since(now)
		is += d
		r.EnYavas = max(r.EnYavas, d)
		r.Kare++
		// Netbook yetişemiyorsa kendiliğinden yavaşla: Kiara'nın beynine yer kalsın.
		pay += (float64(d)/float64(aralik) - pay) * .02
		if pay > .5 && aralik < time.Second/6 {
			aralik, pay = aralik*4/3, .25
			tik.Reset(aralik)
			r.Yavasladi++
		}
		select {
		case <-ctx.Done():
		case <-tik.C:
		}
	}
	r.Sure = time.Since(basla)
	r.KarePerSn = float64(r.Kare) / r.Sure.Seconds()
	r.IsMs = is.Seconds() * 1000 / float64(max(1, r.Kare))
	r.CPU = 100 * (cpuTime() - cpu).Seconds() / r.Sure.Seconds()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	r.BellekMB = float64(m.Sys) / 1e6
	return r
}
