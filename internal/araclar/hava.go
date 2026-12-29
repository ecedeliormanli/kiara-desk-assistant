package araclar

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"sync"
	"time"
)

// Hava, Open-Meteo'dan (ücretsiz, anahtarsız) hava durumu ve UV alır.
type Hava struct {
	Yer           string // ekranda görünen ad, ör. "Paris"
	enlem, boylam float64
	base          string
	http          *http.Client
	now           func() time.Time

	mu  sync.Mutex
	son *Tahmin
	zmn time.Time
}

// Gun, bir günün özeti.
type Gun struct {
	Kod    int
	En, Az float64
	Yagmur int     // yağış ihtimali, %
	UV     float64 // günün en yüksek UV'si
}

// Tahmin, şu an + bugün + yarın.
type Tahmin struct {
	Sicaklik, Hissedilen float64
	Kod                  int
	Bugun, Yarin         Gun
}

const havaOnbellek = 10 * time.Minute

func NewHava(yer string, enlem, boylam float64) *Hava {
	return &Hava{Yer: yer, enlem: enlem, boylam: boylam, base: "https://api.open-meteo.com",
		http: &http.Client{Timeout: 15 * time.Second}, now: time.Now}
}

// Getir, son 10 dakikada alınmış tahmin varsa onu, yoksa yenisini döner.
func (h *Hava) Getir(ctx context.Context) (*Tahmin, error) {
	h.mu.Lock()
	if h.son != nil && h.now().Sub(h.zmn) < havaOnbellek {
		defer h.mu.Unlock()
		return h.son, nil
	}
	h.mu.Unlock() // ağı beklerken Son() okuyanları bekletme
	q := url.Values{}
	q.Set("latitude", fmt.Sprintf("%.4f", h.enlem))
	q.Set("longitude", fmt.Sprintf("%.4f", h.boylam))
	q.Set("current", "temperature_2m,apparent_temperature,weather_code")
	q.Set("daily", "weather_code,temperature_2m_max,temperature_2m_min,precipitation_probability_max,uv_index_max")
	q.Set("timezone", "auto")
	q.Set("forecast_days", "2")
	req, err := http.NewRequestWithContext(ctx, "GET", h.base+"/v1/forecast?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	res, err := h.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("open-meteo: %s", res.Status)
	}
	var v struct {
		Current struct {
			Temp     float64 `json:"temperature_2m"`
			Apparent float64 `json:"apparent_temperature"`
			Code     int     `json:"weather_code"`
		} `json:"current"`
		Daily struct {
			Code []int      `json:"weather_code"`
			Max  []float64  `json:"temperature_2m_max"`
			Min  []float64  `json:"temperature_2m_min"`
			Rain []*float64 `json:"precipitation_probability_max"`
			UV   []*float64 `json:"uv_index_max"`
		} `json:"daily"`
	}
	if err := json.NewDecoder(res.Body).Decode(&v); err != nil {
		return nil, err
	}
	d := v.Daily
	if len(d.Code) < 2 || len(d.Max) < 2 || len(d.Min) < 2 {
		return nil, fmt.Errorf("open-meteo: eksik cevap")
	}
	gun := func(i int) Gun {
		g := Gun{Kod: d.Code[i], En: d.Max[i], Az: d.Min[i]}
		if i < len(d.Rain) && d.Rain[i] != nil {
			g.Yagmur = int(math.Round(*d.Rain[i]))
		}
		if i < len(d.UV) && d.UV[i] != nil {
			g.UV = *d.UV[i]
		}
		return g
	}
	t := &Tahmin{Sicaklik: v.Current.Temp, Hissedilen: v.Current.Apparent, Kod: v.Current.Code, Bugun: gun(0), Yarin: gun(1)}
	h.mu.Lock()
	h.son, h.zmn = t, h.now()
	h.mu.Unlock()
	return t, nil
}

// Son, ağa çıkmadan en son alınan tahmini ve ne zaman alındığını döner.
// Hiç alınmadıysa ok=false. (LG ekranının BUGÜN kutusu bunu kullanır.)
func (h *Hava) Son() (t *Tahmin, alindi time.Time, ok bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.son, h.zmn, h.son != nil
}

// Durum, WMO hava kodunun kısa adıdır ("parçalı bulutlu" / "partly cloudy").
func Durum(kod int, en bool) string {
	switch {
	case kod == 0:
		return dil(en, "açık", "clear")
	case kod <= 2:
		return dil(en, "parçalı bulutlu", "partly cloudy")
	case kod == 3:
		return dil(en, "kapalı", "overcast")
	case kod == 45 || kod == 48:
		return dil(en, "sisli", "foggy")
	case kod >= 51 && kod <= 57:
		return dil(en, "çisenti", "drizzle")
	case kod >= 61 && kod <= 67, kod >= 80 && kod <= 82:
		return dil(en, "yağmurlu", "rainy")
	case kod >= 71 && kod <= 77, kod == 85 || kod == 86:
		return dil(en, "karlı", "snowy")
	case kod >= 95:
		return dil(en, "gök gürültülü fırtına", "thunderstorms")
	}
	return dil(en, "değişken", "mixed")
}

// uvSeviye, Dünya Sağlık Örgütü'nün UV basamakları.
func uvSeviye(uv float64, en bool) string {
	switch u := math.Round(uv); {
	case u <= 2:
		return dil(en, "düşük", "low")
	case u <= 5:
		return dil(en, "orta", "moderate")
	case u <= 7:
		return dil(en, "yüksek", "high")
	case u <= 10:
		return dil(en, "çok yüksek", "very high")
	}
	return dil(en, "aşırı", "extreme")
}

// uvOneri, UV'ye göre ne yapılacağı.
func uvOneri(uv float64, en bool) string {
	switch u := math.Round(uv); {
	case u <= 2:
		return dil(en, "Güneş kremi gerekmez.", "No sunscreen needed.")
	case u <= 5:
		return dil(en, "Öğlen dışarı çıkarsan güneş kremi sür.", "Wear sunscreen if you go out at midday.")
	}
	return dil(en, "⚠️ Güneş kremi sür, şapka tak, 11:00-16:00 arası gölgede kal.",
		"⚠️ Wear sunscreen and a hat, stay in the shade 11:00-16:00.")
}

func derece(f float64) string { return fmt.Sprintf("%.0f°", math.Round(f)) }

// gunYaz: "6°/11°, yağmurlu, yağmur ihtimali %80. UV en fazla 1 (düşük). Şemsiye al ☔"
func gunYaz(g Gun, en bool) string {
	s := derece(g.Az) + "/" + derece(g.En) + ", " + Durum(g.Kod, en)
	if g.Yagmur >= 20 {
		s += fmt.Sprintf(dil(en, ", yağmur ihtimali %%%d", ", %d%% chance of rain"), g.Yagmur)
	}
	s += fmt.Sprintf(dil(en, ". UV en fazla %.0f (%s).", ". UV up to %.0f (%s)."), math.Round(g.UV), uvSeviye(g.UV, en))
	if g.Yagmur >= 50 {
		s += dil(en, " Şemsiye al ☔", " Take an umbrella ☔")
	}
	return s
}
