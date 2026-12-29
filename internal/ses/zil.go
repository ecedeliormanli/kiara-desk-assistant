package ses

import "math"

// Bell, kart alarmının kısa zilidir (iki çift çan). Küçük tutuldu (40 KB
// kadar): netbook'un Wi-Fi'ı yavaş. Yüz, susturulana kadar tekrar çalar.
func Bell() Sound {
	const sr = 8000
	x := make([]float64, sr*5/2)
	for _, n := range [4]struct{ at, hz float64 }{{0, 880}, {0.25, 1318.5}, {0.9, 880}, {1.15, 1318.5}} {
		for i := int(n.at * sr); i < len(x); i++ {
			t := float64(i)/sr - n.at
			x[i] += 0.45 * math.Min(1, t/0.005) * math.Exp(-5*t) * math.Sin(2*math.Pi*n.hz*t)
		}
	}
	return Sound{Rate: sr, Samples: x}
}
