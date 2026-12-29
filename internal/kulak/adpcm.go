package kulak

import (
	"encoding/binary"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/ses"
)

// Netbook'un Wi-Fi'ı çok yavaş olabildiği için tablet kaydı sıkıştırıp yollar
// (static/kulak.js, paketle): "KA" + hız (uint16) + 4 bitlik IMA ADPCM
// örnekler, bayt başına iki tane, önce alttaki. WAV'ın dörtte biri kadardır.

var imaIndex = [8]int{-1, -1, -1, -1, 2, 4, 6, 8}

var imaStep = [89]int{7, 8, 9, 10, 11, 12, 13, 14, 16, 17, 19, 21, 23, 25, 28, 31, 34, 37, 41, 45, 50, 55, 60, 66, 73, 80, 88, 97,
	107, 118, 130, 143, 157, 173, 190, 209, 230, 253, 279, 307, 337, 371, 408, 449, 494, 544, 598, 658, 724, 796, 876, 963, 1060,
	1166, 1282, 1411, 1552, 1707, 1878, 2066, 2272, 2499, 2749, 3024, 3327, 3660, 4026, 4428, 4871, 5358, 5894, 6484, 7132, 7845,
	8630, 9493, 10442, 11487, 12635, 13899, 15289, 16818, 18500, 20350, 22385, 24623, 27086, 29794, 32767}

// Unpack, tabletin yolladığı kaydı WAV yapar. WAV geldiyse dokunmaz.
func Unpack(b []byte) []byte {
	if len(b) < 5 || string(b[:2]) != "KA" {
		return b
	}
	s := ses.Sound{Rate: int(binary.LittleEndian.Uint16(b[2:])), Samples: make([]float64, 0, 2*(len(b)-4))}
	value, index := 0, 0
	for _, c := range b[4:] {
		for _, n := range [2]byte{c & 15, c >> 4} {
			step := imaStep[index]
			d := step >> 3
			if n&4 != 0 {
				d += step
			}
			if n&2 != 0 {
				d += step >> 1
			}
			if n&1 != 0 {
				d += step >> 2
			}
			if n&8 != 0 {
				d = -d
			}
			value = max(-32768, min(32767, value+d))
			index = max(0, min(88, index+imaIndex[n&7]))
			s.Samples = append(s.Samples, float64(value)/32768)
		}
	}
	return s.WAV()
}
