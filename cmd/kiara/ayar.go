package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/araclar"
)

const seslerAciklama = "kim hangi sesle: Kişi=Ses:dil[:jarvis], virgülle"

// temizYazi, baştaki ve sondaki boşlukları atan bir seçenek değeridir.
type temizYazi string

func (t *temizYazi) String() string     { return string(*t) }
func (t *temizYazi) Set(s string) error { *t = temizYazi(strings.TrimSpace(s)); return nil }

// ayar, eve özel bir değerdir ve koda yazılmaz: önce komut satırı seçeneğine,
// o yoksa ortam değişkenine bakılır. İkisi de yoksa boştur ve özelliği kapalı kalır.
func ayar(fs *flag.FlagSet, ad, env, aciklama string) *string {
	v := new(string)
	*v = strings.TrimSpace(os.Getenv(env))
	fs.Var((*temizYazi)(v), ad, aciklama+" ["+env+"]")
	return v
}

// havaKur, konum hiç verilmediyse nil döner (hava kapalı). Yarım ya da bozuk
// konum hatadır: yanlış yerin havası gösterilmesin.
func havaKur(yer, enlem, boylam string) (*araclar.Hava, error) {
	if yer == "" && enlem == "" && boylam == "" {
		return nil, nil
	}
	if yer == "" || enlem == "" || boylam == "" {
		return nil, errors.New("konumun adı, enlemi ve boylamı birlikte verilmeli")
	}
	e, err := derece(enlem, 90)
	if err != nil {
		return nil, fmt.Errorf("enlem: %w", err)
	}
	b, err := derece(boylam, 180)
	if err != nil {
		return nil, fmt.Errorf("boylam: %w", err)
	}
	return araclar.NewHava(yer, e, b), nil
}

func derece(s string, sinir float64) (float64, error) {
	d, err := strconv.ParseFloat(s, 64)
	if err != nil || !(d >= -sinir && d <= sinir) {
		return 0, fmt.Errorf("%q anlaşılamadı (ör. 48.85)", s)
	}
	return d, nil
}
