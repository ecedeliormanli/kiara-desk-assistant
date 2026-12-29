package main

import (
	"flag"
	"testing"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/ses"
)

// Önce seçenek, sonra ortam değişkeni; ikisi de yoksa boş.
func TestAyarOnceligi(t *testing.T) {
	for _, d := range []struct {
		env   string
		args  []string
		bekle string
	}{
		{"", nil, ""},
		{" Cem ", nil, "Cem"},
		{"Cem", []string{"-github-kisi", " Efe"}, "Efe"},
		{"Cem", []string{"-github-kisi", ""}, ""}, // boş seçenek ortamdakini kapatır
	} {
		t.Setenv("KIARA_GITHUB_KISI", d.env)
		fs := flag.NewFlagSet("x", flag.ContinueOnError)
		v := ayar(fs, "github-kisi", "KIARA_GITHUB_KISI", "deneme")
		if err := fs.Parse(d.args); err != nil || *v != d.bekle {
			t.Errorf("%+v: %q %v", d, *v, err)
		}
	}
}

func TestHavaKur(t *testing.T) {
	if h, err := havaKur("", "", ""); h != nil || err != nil {
		t.Fatalf("konum yokken hava sessizce kapalı olmalı: %v %v", h, err)
	}
	if h, err := havaKur("Paris", "48.85", "2.35"); err != nil || h.Yer != "Paris" {
		t.Fatalf("%v %v", h, err)
	}
	for _, k := range [][3]string{{"Paris", "", ""}, {"", "48.85", "2.35"}, {"Paris", "48,85", "2.35"}, {"Paris", "NaN", "2.35"}, {"Paris", "48.85", "200"}} {
		if h, err := havaKur(k[0], k[1], k[2]); err == nil || h != nil {
			t.Errorf("%v kabul edildi", k)
		}
	}
}

func TestIlkSes(t *testing.T) {
	v, err := firstVoice(" Efe=Leda:en:jarvis, Cem=Enceladus:tr")
	if err != nil || v != (ses.Voice{Name: "Leda", Lang: ses.English, Jarvis: true}) {
		t.Fatalf("%+v %v", v, err)
	}
	for _, s := range []string{"", "Efe"} {
		if _, err := firstVoice(s); err == nil {
			t.Errorf("%q kabul edildi", s)
		}
	}
}
