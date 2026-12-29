package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/store"
)

// Look, bir kişinin Kiara'sının yüzüdür: göz rengi, göz şekli, kirpik,
// yanak ve takılar (toka, gözlük, şapka...). Yüzü çizen yuz.js bu alanları okur.
//
// Yeni bir takı eklemek için: aşağıdaki Accessories listesine bir satır,
// yuz-takilar.js'e bir çizim fonksiyonu. Başka hiçbir yere dokunma.
type Look struct {
	EyeColor    string      `json:"goz_rengi,omitempty"` // "#ff2d78"; boşsa ekran rengi
	EyeShape    string      `json:"goz_sekli,omitempty"` // EyeShapes'ten biri
	Lashes      bool        `json:"kirpik,omitempty"`
	Cheeks      bool        `json:"yanak,omitempty"`
	Accessories []Accessory `json:"takilar,omitempty"`
}

type Accessory struct {
	Kind  string `json:"tur"`
	Color string `json:"renk,omitempty"`
}

// EyeShapes, izin verilen göz şekilleridir.
var EyeShapes = map[string]bool{"yuvarlak": true, "kare": true, "daire": true, "badem": true}

// Accessories, takı türü → yuvası. Aynı yuvaya tek takı takılır
// (iki toka ya da iki gözlük olmaz).
var Accessories = map[string]string{
	"toka-fiyonk":     "toka",
	"toka-kalp":       "toka",
	"toka-yildiz":     "toka",
	"gozluk-yuvarlak": "gozluk",
	"gozluk-kare":     "gozluk",
	"gozluk-gunes":    "gozluk",
	"sapka-parti":     "bas",
	"tac":             "bas",
	"kulaklik":        "bas",
	"papyon":          "boyun",
}

var ErrBadLook = errors.New("yüz ayarı geçersiz")

var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// Normalize, gelen ayarı denetler; bilinmeyen takıları ve aynı yuvadaki
// ikinci takıyı atar, renkleri doğrular.
func (l Look) Normalize() (Look, error) {
	if l.EyeColor != "" && !hexColor.MatchString(l.EyeColor) {
		return Look{}, fmt.Errorf("%w: göz rengi", ErrBadLook)
	}
	if l.EyeShape != "" && !EyeShapes[l.EyeShape] {
		return Look{}, fmt.Errorf("%w: göz şekli", ErrBadLook)
	}
	used := map[string]bool{}
	var acc []Accessory
	for _, a := range l.Accessories {
		slot, ok := Accessories[a.Kind]
		if !ok {
			return Look{}, fmt.Errorf("%w: bilinmeyen takı %q", ErrBadLook, a.Kind)
		}
		if a.Color != "" && !hexColor.MatchString(a.Color) {
			return Look{}, fmt.Errorf("%w: takı rengi", ErrBadLook)
		}
		if used[slot] {
			continue
		}
		used[slot] = true
		acc = append(acc, a)
	}
	l.Accessories = acc
	return l, nil
}

// SetLook, kişinin Kiara yüzünü ve ekran rengini kaydeder. screen boşsa ekran
// rengi değişmez.
func (s *Service) SetLook(ctx context.Context, actor store.User, l Look, screen string) (Look, error) {
	if screen == "" {
		screen = actor.Color
	} else if err := CheckScreenColor(screen); err != nil {
		return Look{}, err
	}
	l, err := l.Normalize()
	if err != nil {
		return Look{}, err
	}
	b, err := json.Marshal(l)
	if err != nil {
		return Look{}, err
	}
	if err := s.st.SetLook(ctx, actor.ID, screen, store.RawJSON(b)); err != nil {
		return Look{}, err
	}
	s.Log(ctx, actor, EventLookChanged, actor.Name+" robotunu süsledi", SourceScreen)
	return l, nil
}
