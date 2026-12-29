package ekran

import (
	"math"
	"math/rand"
	"sort"
)

const nodes = 95

type pulse struct {
	edge int
	p, v float64
}

// kure, ortadaki dönen nöron ağıdır.
type kure struct {
	pt     [nodes][3]float64
	q      [nodes][3]float64
	edges  [][2]int
	pulses []pulse
}

func newKure() *kure {
	k := &kure{pulses: make([]pulse, 0, 48)}
	for i := range k.pt {
		y := 1 - 2*(float64(i)+.5)/nodes
		r, a := math.Sqrt(1-y*y), float64(i)*2.39996
		k.pt[i] = [3]float64{math.Cos(a) * r, y, math.Sin(a) * r}
	}
	for i, p := range k.pt {
		type near struct {
			d float64
			j int
		}
		var ns []near
		for j, q := range k.pt {
			ns = append(ns, near{(p[0]-q[0])*(p[0]-q[0]) + (p[1]-q[1])*(p[1]-q[1]) + (p[2]-q[2])*(p[2]-q[2]), j})
		}
		sort.Slice(ns, func(a, b int) bool { return ns[a].d < ns[b].d })
		for _, n := range ns[1:4] { // kendisi hariç en yakın 3
			if i < n.j {
				k.edges = append(k.edges, [2]int{i, n.j})
			}
		}
	}
	return k
}

// adim, bağlantılarda koşan ışıkları ilerletir (saniyede 20 kez).
func (k *kure) adim(energy float64) {
	for len(k.pulses) < 4+int(energy*36) {
		k.pulses = append(k.pulses, pulse{rand.Intn(len(k.edges)), 0, .02 + rand.Float64()*.05})
	}
	keep := k.pulses[:0]
	for _, u := range k.pulses {
		if u.p += u.v * (1 + energy*2); u.p < 1 {
			keep = append(keep, u)
		}
	}
	k.pulses = keep
}

func (k *kure) ciz(c *Canvas, cx, cy, R, t, spin, energy float64) {
	sa, ca := math.Sincos(spin)
	st, ct := math.Sincos(.42)
	for i, p := range k.pt {
		s := R * (1 + energy*.1*math.Sin(t*7+float64(i)*1.7))
		x, z := p[0]*ca+p[2]*sa, -p[0]*sa+p[2]*ca
		k.q[i] = [3]float64{cx + x*s, cy + (p[1]*ct-z*st)*s, p[1]*st + z*ct}
	}
	for _, e := range k.edges {
		a, b := &k.q[e[0]], &k.q[e[1]]
		col := uint8(3)
		switch z := (a[2] + b[2]) / 2; {
		case z < -.1:
			col = 1
		case z < .5:
			col = 2
		case energy > .6:
			col = 4
		}
		c.Line(a[0], a[1], b[0], b[1], col)
	}
	for i := range k.q {
		q := &k.q[i]
		if q[2] < 0 {
			c.Dot(q[0], q[1], 2)
			continue
		}
		col := uint8(5)
		if math.Sin(t*(1+energy*5)+float64(i)*2.3) > 1.2-energy {
			col = 6
		}
		c.Dot(q[0], q[1], col)
		c.Dot(q[0]+1, q[1], col)
		c.Dot(q[0], q[1]+1, col)
		c.Dot(q[0]+1, q[1]+1, col)
	}
	for _, u := range k.pulses {
		a, b := &k.q[k.edges[u.edge][0]], &k.q[k.edges[u.edge][1]]
		if a[2] > -.2 {
			x, y := a[0]+(b[0]-a[0])*u.p, a[1]+(b[1]-a[1])*u.p
			c.Dot(x, y, 7)
			c.Dot(x+1, y, 7)
		}
	}
	ring := func(r float64, n int, sp, length float64, col uint8) {
		for j := 0; j < n; j++ {
			for d := 0.; d < length; d += 1.1 / r {
				s, co := math.Sincos(float64(j)*2*math.Pi/float64(n) + t*sp + d)
				c.Dot(cx+co*r, cy+s*r, col)
			}
		}
	}
	ring(R+6, 3, .5, 1.2, 3)
	ring(R+9, 24, -.15, .05, 2)
	if energy > .6 {
		ring(R+3, 2, -.9, .5, 7)
	} else {
		ring(R+3, 2, -.9, .5, 2)
	}
}
