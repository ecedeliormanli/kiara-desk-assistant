package core

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/store"
)

// Kişinin iki rengi vardır, ikisi de tek yerden (menüde "İsim, renk ve süs") seçilir:
//   - ekran rengi (users.color): menü, kartlar, liste, avatar ve LG ekranı
//   - göz rengi (Look.EyeColor): robotun gözleri; boşsa ekran rengiyle aynı

// SetColors, kişinin ekran ve göz rengini değiştirir. eye boşsa gözler ekran
// rengini izler. Göz şekli, takılar gibi diğer süslere dokunmaz.
func (s *Service) SetColors(ctx context.Context, u store.User, screen, eye string) error {
	var l Look
	if u.Look != "" {
		if err := json.Unmarshal([]byte(u.Look), &l); err != nil {
			return err
		}
	}
	l.EyeColor = eye
	_, err := s.SetLook(ctx, u, l, screen)
	return err
}

// CheckScreenColor, rengin #rrggbb biçiminde olduğunu denetler.
func CheckScreenColor(c string) error {
	if !hexColor.MatchString(c) {
		return fmt.Errorf("%w: ekran rengi #rrggbb biçiminde olmalı", ErrBadLook)
	}
	return nil
}
