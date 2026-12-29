// Package veri, Kiara sunucusunun LG ekranına (kiara-ekran) yolladığı
// mesajlardır: GET /api/ekran, SSE.
package veri

// Mesaj türleri.
const (
	TurDurum    = "durum"    // ekrandaki kutuların içeriği
	TurOlay     = "olay"     // düşünce akışına bir satır
	TurYuz      = "yuz"      // Kiara dinliyor / düşünüyor / cevap veriyor
	TurBirlesti = "birlesti" // PR birleşti: kutlama
)

type Mesaj struct {
	Tur      string   `json:"tur"`
	Durum    *Durum   `json:"durum,omitempty"`
	Metin    string   `json:"metin,omitempty"`
	Mod      string   `json:"mod,omitempty"`
	Satirlar []string `json:"satirlar,omitempty"`
	Sure     int      `json:"sure,omitempty"`
}

type Gorev struct {
	Baslik string `json:"baslik"`
	Bitti  bool   `json:"bitti"`
}

// Is, AGENT İŞLERİ kutusundaki bir satırdır.
type Is struct {
	Ad    string `json:"ad"`    // kiara #9
	Durum string `json:"durum"` // testler geçti, birleşti 01:26 ...
	Canli bool   `json:"canli"` // hâlâ sürüyor: yanında çubuk döner
	Onem  bool   `json:"onem"`  // sahibini bekliyor ya da kırık: açık mavi
}

type Hava struct {
	Derece int     `json:"derece"`
	Metin  string  `json:"metin"` // güneşli
	UV     float64 `json:"uv"`
}

// Ekranın dili.
const (
	TR = "tr"
	EN = "en"
)

type Durum struct {
	Dil      string  `json:"dil"`            // ekranın sahibinin dili: TR ya da EN
	Renk     string  `json:"renk,omitempty"` // sahibinin ekran rengi, #rrggbb
	Gorevler []Gorev `json:"gorevler"`
	Harcama  float64 `json:"harcama"`
	Butce    float64 `json:"butce"`
	Beyin    bool    `json:"beyin"`           // Claude bağlı mı
	GitHub   bool    `json:"github"`          // takip açık mı
	Bakis    int64   `json:"bakis,omitempty"` // GitHub'a son bakış (unix), 0 = henüz yok
	Isler    []Is    `json:"isler"`
	Hava     *Hava   `json:"hava,omitempty"`
	Etab     bool    `json:"etab"` // yüz ekranı bağlı mı
	Ipad     bool    `json:"ipad"`
}

// Say, biten ve açık görevleri sayar.
func (d *Durum) Say() (biten, acik int) {
	for _, g := range d.Gorevler {
		if g.Bitti {
			biten++
		} else {
			acik++
		}
	}
	return
}
