package web

import (
	"strings"
	"testing"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/mail"
)

// Yeni mail kartı sadece sahibinin oturumlarına gider; LG ekranında çıkmaz.
func TestMailSadeceSahibine(t *testing.T) {
	s, efe, cem := ekranSunucusu(t)
	e, n, lg := s.hub.subscribe(efe.ID), s.hub.subscribe(cem.ID), s.hub.subscribe(0)
	s.NewMail(efe.ID, []mail.Message{{From: "Banka", Subject: "Ekstre"}, {From: "Ayşe"}})
	b := <-e
	if !strings.Contains(string(b), "Banka: Ekstre") || !strings.Contains(string(b), "Ayşe: (") || !strings.Contains(string(b), "2 ") {
		t.Fatalf("%s", b)
	}
	if len(n) != 0 {
		t.Fatal("Efe'nin maili Cem'in tabletine gitti")
	}
	if m, ok := s.ekranMesaji(t.Context(), <-lg); ok {
		t.Fatalf("mail LG ekranında görünmemeli: %+v", m)
	}
	s.SetFace(FaceCommand{Mode: FaceHappy})
	if len(e) != 1 || len(n) != 1 {
		t.Fatal("herkese gönderilen komut herkese gitmeli")
	}
}
