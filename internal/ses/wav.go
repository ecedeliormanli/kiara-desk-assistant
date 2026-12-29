package ses

import (
	"encoding/binary"
	"errors"
	"math"
)

// Sound, tek kanallı ses örnekleridir (-1..1).
type Sound struct {
	Rate    int
	Samples []float64
}

// Seconds, sesin uzunluğudur.
func (s Sound) Seconds() float64 {
	if s.Rate == 0 {
		return 0
	}
	return float64(len(s.Samples)) / float64(s.Rate)
}

var errWAV = errors.New("ses dosyası anlaşılamadı (16 bit tek kanal WAV olmalı)")

// ParseWAV, Google'ın LINEAR16 cevabını (WAV) okur.
func ParseWAV(b []byte) (Sound, error) {
	if len(b) < 12 || string(b[0:4]) != "RIFF" || string(b[8:12]) != "WAVE" {
		return Sound{}, errWAV
	}
	var s Sound
	for p := 12; p+8 <= len(b); {
		id, size := string(b[p:p+4]), uint64(binary.LittleEndian.Uint32(b[p+4:p+8]))
		body := b[p+8:]
		if size > uint64(len(body)) {
			size = uint64(len(body)) // akış başlıklarında boyut uydurma olabilir
		}
		body = body[:size]
		switch id {
		case "fmt ":
			if len(body) < 16 || binary.LittleEndian.Uint16(body) != 1 ||
				binary.LittleEndian.Uint16(body[2:]) != 1 || binary.LittleEndian.Uint16(body[14:]) != 16 {
				return Sound{}, errWAV
			}
			s.Rate = int(binary.LittleEndian.Uint32(body[4:]))
		case "data":
			if s.Rate < 8000 || s.Rate > 96000 || len(body) < 2 {
				return Sound{}, errWAV
			}
			s.Samples = make([]float64, len(body)/2)
			for i := range s.Samples {
				s.Samples[i] = float64(int16(binary.LittleEndian.Uint16(body[2*i:]))) / 32768
			}
			return s, nil
		}
		p += 8 + int(size) + int(size&1)
	}
	return Sound{}, errWAV
}

// WAV, sesi her eski tarayıcının çalabildiği 16 bit PCM dosyaya çevirir.
func (s Sound) WAV() []byte {
	n := len(s.Samples) * 2
	b := make([]byte, 44+n)
	copy(b, "RIFF")
	binary.LittleEndian.PutUint32(b[4:], uint32(36+n))
	copy(b[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(b[16:], 16)
	binary.LittleEndian.PutUint16(b[20:], 1)
	binary.LittleEndian.PutUint16(b[22:], 1)
	binary.LittleEndian.PutUint32(b[24:], uint32(s.Rate))
	binary.LittleEndian.PutUint32(b[28:], uint32(s.Rate*2))
	binary.LittleEndian.PutUint16(b[32:], 2)
	binary.LittleEndian.PutUint16(b[34:], 16)
	copy(b[36:], "data")
	binary.LittleEndian.PutUint32(b[40:], uint32(n))
	for i, v := range s.Samples {
		v = math.Max(-1, math.Min(1, v))
		binary.LittleEndian.PutUint16(b[44+2*i:], uint16(int16(math.Round(v*32767))))
	}
	return b
}
