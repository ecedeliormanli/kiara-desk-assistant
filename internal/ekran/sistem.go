package ekran

import (
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// Sistem, netbook'un kendi durumudur (/proc ve /sys'ten okunur).
type Sistem struct {
	CPU      float64 // 0..1
	RAMUsed  int     // MB
	RAMTotal int
	Net      float64 // bayt/saniye, gelen + giden
	Signal   int     // Wi-Fi dBm, 0 = bilinmiyor
	Temp     int     // °C, 0 = bilinmiyor
	DiskUsed float64 // GB
	DiskAll  float64
	Load     float64
	Procs    int
	Uptime   time.Duration
}

// Olcer, art arda okumalardan CPU ve ağ hızını hesaplar.
type Olcer struct {
	busy, total uint64
	bytes       uint64
	at          time.Time
	slow        time.Time
	s           Sistem
}

func fields(path string) [][]string {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var out [][]string
	for _, l := range strings.Split(string(b), "\n") {
		if f := strings.Fields(l); len(f) > 0 {
			out = append(out, f)
		}
	}
	return out
}

func num(s string) uint64 {
	n, _ := strconv.ParseUint(s, 10, 64)
	return n
}

// Oku, güncel ölçümü döner. Yavaş değişenlere 5 saniyede bir bakar.
func (o *Olcer) Oku(now time.Time) Sistem {
	if f := firstLine("/proc/stat"); len(f) > 8 {
		var total, idle uint64
		for i, v := range f[1:9] {
			total += num(v)
			if i == 3 || i == 4 {
				idle += num(v)
			}
		}
		if d := total - o.total; o.total > 0 && total > o.total {
			o.s.CPU = math.Max(0, math.Min(1, float64(total-idle-o.busy)/float64(d)))
		}
		o.busy, o.total = total-idle, total
	}
	var bytes uint64
	for _, f := range fields("/proc/net/dev") {
		if len(f) > 9 && strings.HasSuffix(f[0], ":") && f[0] != "lo:" && !strings.HasPrefix(f[0], "tailscale") {
			bytes += num(f[1]) + num(f[9])
		}
	}
	if dt := now.Sub(o.at).Seconds(); !o.at.IsZero() && dt > 0 && bytes >= o.bytes {
		o.s.Net = float64(bytes-o.bytes) / dt
	}
	o.bytes, o.at = bytes, now
	if now.Sub(o.slow) >= 5*time.Second {
		o.slow = now
		o.yavas()
	}
	return o.s
}

func firstLine(path string) []string {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	var b [256]byte
	n, _ := f.Read(b[:])
	l, _, _ := strings.Cut(string(b[:n]), "\n")
	return strings.Fields(l)
}

func (o *Olcer) yavas() {
	s := &o.s
	var avail uint64
	for _, f := range fields("/proc/meminfo") {
		switch f[0] {
		case "MemTotal:":
			s.RAMTotal = int(num(f[1]) / 1024)
		case "MemAvailable:":
			avail = num(f[1]) / 1024
		}
	}
	s.RAMUsed = s.RAMTotal - int(avail)
	s.Signal = 0
	for _, f := range fields("/proc/net/wireless") {
		if strings.HasSuffix(f[0], ":") && len(f) > 3 {
			v, _ := strconv.ParseFloat(strings.TrimSuffix(f[3], "."), 64)
			s.Signal = int(v)
		}
	}
	s.Temp = 0
	for _, p := range []string{"/sys/class/hwmon/hwmon0/temp1_input", "/sys/class/hwmon/hwmon1/temp1_input", "/sys/class/hwmon/hwmon2/temp1_input", "/sys/class/thermal/thermal_zone0/temp"} {
		if f := firstLine(p); len(f) == 1 {
			if t := int(num(f[0]) / 1000); t > 10 && t < 120 {
				s.Temp = t
				break
			}
		}
	}
	var fs unix.Statfs_t
	if unix.Statfs("/", &fs) == nil {
		gb := float64(fs.Bsize) / 1e9
		s.DiskAll = float64(fs.Blocks) * gb
		s.DiskUsed = float64(fs.Blocks-fs.Bfree) * gb
	}
	if f := firstLine("/proc/loadavg"); len(f) > 3 {
		s.Load, _ = strconv.ParseFloat(f[0], 64)
		_, all, _ := strings.Cut(f[3], "/")
		s.Procs = int(num(all))
	}
	if f := firstLine("/proc/uptime"); len(f) > 0 {
		v, _ := strconv.ParseFloat(f[0], 64)
		s.Uptime = time.Duration(v) * time.Second
	}
}

func hiz(b float64) string {
	if b >= 1e6 {
		return fmt.Sprintf("%.1f MB/s", b/1e6)
	}
	return fmt.Sprintf("%.0f KB/s", b/1e3)
}

func sureYaz(d time.Duration, en bool) string {
	gun, saat, dk := "gün", "saat", "dk"
	if en {
		gun, saat, dk = "d", "h", "min"
	}
	h := int(d.Hours())
	switch {
	case h >= 24:
		return fmt.Sprintf("%d %s %d %s", h/24, gun, h%24, saat)
	case h > 0:
		return fmt.Sprintf("%d %s %d %s", h, saat, int(d.Minutes())%60, dk)
	}
	return fmt.Sprintf("%d %s", int(d.Minutes()), dk)
}
