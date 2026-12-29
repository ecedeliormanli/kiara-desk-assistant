package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"regexp"
	"strings"

	"golang.org/x/crypto/bcrypt"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/core"
	"github.com/ecedeliormanli/kiara-desk-assistant/internal/store"
	"github.com/ecedeliormanli/kiara-desk-assistant/internal/web"
)

var pinRe = regexp.MustCompile(`^[0-9]{4}$`)

func hashPin(pin string) (string, error) {
	if !pinRe.MatchString(pin) {
		return "", errors.New("PIN 4 rakam olmalı")
	}
	h, err := bcrypt.GenerateFromPassword([]byte(pin), bcrypt.DefaultCost)
	return string(h), err
}

func addUser(args []string) error {
	fs := flag.NewFlagSet("kullanici-ekle", flag.ExitOnError)
	name := fs.String("ad", "", "isim")
	color := fs.String("renk", "#388bfd", "ekran rengi (#rrggbb)")
	pin := fs.String("pin", "", "4 haneli PIN")
	st, err := openDB(fs, args)
	if err != nil {
		return err
	}
	defer st.Close()
	if strings.TrimSpace(*name) == "" {
		return errors.New("-ad gerekli")
	}
	if err := core.CheckScreenColor(*color); err != nil {
		return err
	}
	h, err := hashPin(*pin)
	if err != nil {
		return err
	}
	u, err := st.AddUser(context.Background(), strings.TrimSpace(*name), *color, h)
	if err != nil {
		return err
	}
	fmt.Printf("eklendi: %s (id %d)\n", u.Name, u.ID)
	return nil
}

func changePin(args []string) error {
	fs := flag.NewFlagSet("pin-degistir", flag.ExitOnError)
	name := fs.String("ad", "", "isim")
	pin := fs.String("pin", "", "yeni 4 haneli PIN")
	st, err := openDB(fs, args)
	if err != nil {
		return err
	}
	defer st.Close()
	h, err := hashPin(*pin)
	if err != nil {
		return err
	}
	ctx := context.Background()
	u, err := findUser(ctx, st, *name)
	if err != nil {
		return err
	}
	if err := st.SetPin(ctx, u.ID, h); err != nil {
		return err
	}
	fmt.Println("PIN değişti:", u.Name)
	return nil
}

func listUsers(args []string) error {
	st, err := openDB(flag.NewFlagSet("kullanicilar", flag.ExitOnError), args)
	if err != nil {
		return err
	}
	defer st.Close()
	us, err := st.Users(context.Background())
	if err != nil {
		return err
	}
	for _, u := range us {
		fmt.Printf("%d\t%s\t%s\trobotun adı: %s\n", u.ID, u.Name, u.Color, u.Assistant)
	}
	return nil
}

// changeColor, kişinin ekran ve göz rengini değiştirir.
func changeColor(args []string) error {
	fs := flag.NewFlagSet("renk-degistir", flag.ExitOnError)
	name := fs.String("ad", "", "isim")
	color := fs.String("renk", "", "ekran rengi (#rrggbb): menü, kartlar, liste, LG ekranı")
	eye := fs.String("goz", "", "göz rengi (#rrggbb); boşsa ekranla aynı")
	st, err := openDB(fs, args)
	if err != nil {
		return err
	}
	defer st.Close()
	ctx := context.Background()
	u, err := findUser(ctx, st, *name)
	if err != nil {
		return err
	}
	if *color == "" {
		return errors.New("-renk gerekli")
	}
	if err := core.New(st, web.NewHub()).SetColors(ctx, u, *color, *eye); err != nil {
		return err
	}
	fmt.Println("renk değişti:", u.Name, *color, *eye)
	return nil
}

// findUser, -ad ile verilen kişiyi bulur; bulamazsa ne yapılacağını anlatan bir hata döner.
func findUser(ctx context.Context, st *store.Store, name string) (store.User, error) {
	u, err := st.UserByName(ctx, name)
	if errors.Is(err, store.ErrNotFound) {
		err = fmt.Errorf("%q adlı kişi yok (kişiler: kiara kullanicilar)", name)
	}
	return u, err
}
