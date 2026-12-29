package core

import (
	"context"
	"errors"
	"testing"
)

func TestSetColor(t *testing.T) {
	s, _, efe, deniz, _ := setup(t)
	ctx := context.Background()
	if _, err := s.SetLook(ctx, efe, Look{EyeColor: "#5ce1ff", EyeShape: "badem", Accessories: []Accessory{{Kind: "tac"}}}, ""); err != nil {
		t.Fatal(err)
	}
	efe, _ = s.Store().User(ctx, efe.ID)
	if err := s.SetColors(ctx, efe, "#ff70b5", "#ff2d78"); err != nil {
		t.Fatal(err)
	}
	got, _ := s.Store().User(ctx, efe.ID)
	if got.Color != "#ff70b5" || string(got.Look) != `{"goz_rengi":"#ff2d78","goz_sekli":"badem","takilar":[{"tur":"tac"}]}` {
		t.Fatalf("renk değişmeli, süsler kalmalı: %s %s", got.Color, got.Look)
	}
	// hiç süslenmemiş yüz
	if err := s.SetColors(ctx, deniz, "#35c8ff", ""); err != nil {
		t.Fatal(err)
	}
	if n, _ := s.Store().User(ctx, deniz.ID); n.Color != "#35c8ff" || string(n.Look) != `{}` {
		t.Fatalf("boş görünüm: %s", n.Look)
	}
	for _, r := range [][2]string{{"pembe", ""}, {"#ff70b5", "pembe"}} {
		if err := s.SetColors(ctx, efe, r[0], r[1]); !errors.Is(err, ErrBadLook) {
			t.Fatal("bozuk renk reddedilmeli", r)
		}
	}
	// ekran rengi verilmezse eskisi kalır
	if _, err := s.SetLook(ctx, got, Look{}, ""); err != nil {
		t.Fatal(err)
	}
	if u, _ := s.Store().User(ctx, efe.ID); u.Color != "#ff70b5" {
		t.Fatal("ekran rengi kaybolmamalı:", u.Color)
	}
}
