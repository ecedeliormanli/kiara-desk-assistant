package ekran

import "github.com/ecedeliormanli/kiara-desk-assistant/internal/ekran/veri"

// Sunucuyla ortak tipler ayrı pakettedir ki kiara sunucusu çizim kodunu
// (ve sadece Linux'ta derlenen kısmı) içine almasın.
type (
	Mesaj = veri.Mesaj
	Durum = veri.Durum
	Gorev = veri.Gorev
	Is    = veri.Is
	Hava  = veri.Hava
)
