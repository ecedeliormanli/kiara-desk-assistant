package ses

import "math"

// Jarvis efekti: beğenilen ffmpeg tarifinin Go hali. ffmpeg'i
// netbook'a kurmamak için burada yazıldı. Zincir: ince/parlak ton,
// hafif sıkıştırma, üstüne kısık koro ve metalik yankı; önünde iki nota.

const (
	voiceStart = 0.65 // ses, iki notalı girişten sonra başlar (sn)
	tail       = 0.1  // son yankılar için ek süre (sn)
	targetRMS  = 0.12 // yaklaşık -18 dB
	peakMax    = 0.9
)

// Jarvis, sese efekti uygular.
func Jarvis(in Sound) Sound {
	sr := float64(in.Rate)
	dry := make([]float64, len(in.Samples)+int(tail*sr))
	copy(dry, in.Samples)
	highpass(sr, 170).run(dry)
	peaking(sr, 350, 1, -3).run(dry)
	peaking(sr, 3200, 1, 4).run(dry)
	compress(dry, sr)

	ch := chorus(dry, sr)
	highpass(sr, 700).run(ch)
	ec := echo(dry, sr)
	highpass(sr, 900).run(ec)

	for i := range dry {
		dry[i] += 0.3*ch[i] + 0.22*ec[i]
	}
	level(dry)

	start := int(voiceStart * sr)
	out := make([]float64, start+len(dry))
	copy(out[start:], dry)
	chime(out[:start], sr)
	return Sound{Rate: in.Rate, Samples: out}
}

type biquad struct{ b0, b1, b2, a1, a2 float64 }

func highpass(sr, f float64) biquad {
	w := 2 * math.Pi * f / sr
	cos, alpha := math.Cos(w), math.Sin(w)/(2*0.707)
	a0 := 1 + alpha
	return biquad{(1 + cos) / 2 / a0, -(1 + cos) / a0, (1 + cos) / 2 / a0, -2 * cos / a0, (1 - alpha) / a0}
}

func peaking(sr, f, q, db float64) biquad {
	w := 2 * math.Pi * f / sr
	a := math.Pow(10, db/40)
	cos, alpha := math.Cos(w), math.Sin(w)/(2*q)
	a0 := 1 + alpha/a
	return biquad{(1 + alpha*a) / a0, -2 * cos / a0, (1 - alpha*a) / a0, -2 * cos / a0, (1 - alpha/a) / a0}
}

func (f biquad) run(x []float64) {
	var z1, z2 float64
	for i, v := range x {
		y := f.b0*v + z1
		z1 = f.b1*v - f.a1*y + z2
		z2 = f.b2*v - f.a2*y
		if math.Abs(z1) < 1e-20 { // sessizlikte denormal sayılar Atom'u çok yavaşlatır
			z1 = 0
		}
		if math.Abs(z2) < 1e-20 {
			z2 = 0
		}
		x[i] = y
	}
}

// compress: -20 dB üstünü 3:1 sıkıştırır (atak 20 ms, bırakma 250 ms).
func compress(x []float64, sr float64) {
	const threshold, ratio = 0.1, 3.0
	attack, release := 1/(0.020*sr/4), 1/(0.250*sr/4)
	env, gain := 0.0, 1.0
	for i, v := range x {
		p := v * v
		if p > env {
			env += (p - env) * math.Min(1, attack)
		} else {
			env += (p - env) * math.Min(1, release)
		}
		if i%16 == 0 { // kazanç yavaş değişir; her örnekte Pow hesaplamak gereksiz
			gain = 1
			if env > threshold*threshold {
				gain = math.Pow(env/(threshold*threshold), (1/ratio-1)/2)
			}
		}
		x[i] = v * gain
	}
}

// chorus: 18 ms gecikmiş, hafifçe dalgalanan ikinci ses.
func chorus(x []float64, sr float64) []float64 {
	out := make([]float64, len(x))
	base, depth := 0.018*sr, 0.0012*sr
	step := 2 * math.Pi * 0.6 / sr
	for i, v := range x {
		pos := float64(i) - base - depth*(0.5+0.5*math.Sin(step*float64(i)))
		d := 0.0
		if pos >= 0 {
			k := int(pos)
			fr := pos - float64(k)
			d = x[k]*(1-fr) + x[k+1]*fr
		}
		out[i] = 0.9 * (0.7*v + 0.4*d)
	}
	return out
}

// echo: birbirine yakın dört kısa yankı, "metal oda" hissi verir.
func echo(x []float64, sr float64) []float64 {
	taps := [4]struct {
		d int
		g float64
	}{{int(0.023 * sr), 0.3}, {int(0.037 * sr), 0.22}, {int(0.053 * sr), 0.15}, {int(0.071 * sr), 0.1}}
	out := make([]float64, len(x))
	for i, v := range x {
		y := 0.8 * v
		for _, t := range taps {
			if i >= t.d {
				y += t.g * x[i-t.d]
			}
		}
		out[i] = 0.7 * y
	}
	return out
}

// level, sesi hep aynı yükseklikte tutar ve patlamayı önler.
func level(x []float64) {
	var sum, peak float64
	for _, v := range x {
		sum += v * v
		peak = math.Max(peak, math.Abs(v))
	}
	if peak == 0 {
		return
	}
	g := math.Min(targetRMS/math.Sqrt(sum/float64(len(x))), peakMax/peak)
	for i := range x {
		x[i] *= g
	}
}

// chime: iki notalı giriş (la5, mi6).
func chime(x []float64, sr float64) {
	for _, n := range [2]struct{ at, hz, amp float64 }{{0, 880, 0.09}, {0.12, 1318.5, 0.1}} {
		for i := int(n.at * sr); i < len(x); i++ {
			t := float64(i)/sr - n.at
			fade := math.Min(1, t/0.005) // tık sesi olmasın
			x[i] += n.amp * fade * math.Exp(-12*t) * math.Sin(2*math.Pi*n.hz*t)
		}
	}
}
