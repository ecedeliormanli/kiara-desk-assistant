package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/term"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/mail"
	"github.com/ecedeliormanli/kiara-desk-assistant/internal/store"
)

// mailKeyPath: anahtar dosyası veritabanının yanında durur.
func mailKeyPath(fs *flag.FlagSet) string {
	return filepath.Join(filepath.Dir(fs.Lookup("db").Value.String()), mail.KeyFile)
}

// addMail, kişinin Gmail'ini bağlar. Şifre ekrana yazılmaz, komut geçmişine
// girmez; önce Google'da denenir, çalışırsa şifreli saklanır.
func addMail(args []string) error {
	fs := flag.NewFlagSet("mail-ekle", flag.ExitOnError)
	name := fs.String("ad", "", "isim")
	st, err := openDB(fs, args)
	if err != nil {
		return err
	}
	defer st.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	u, err := findUser(ctx, st, *name)
	if err != nil {
		return err
	}
	fmt.Printf("%s için Gmail adresi: ", u.Name)
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil {
		return err
	}
	address := strings.ToLower(strings.TrimSpace(line))
	if !strings.Contains(address, "@") {
		return errors.New("bu bir mail adresi değil")
	}
	fmt.Print("16 harfli uygulama şifresi (yazarken görünmez): ")
	b, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Println()
	if err != nil {
		return err
	}
	pw, err := mail.CleanPassword(string(b))
	if err != nil {
		return err
	}
	fmt.Println("Google'a bakıyorum...")
	in, err := mail.Server{Addr: mail.GmailAddr}.Check(ctx, address, pw)
	if err != nil {
		return fmt.Errorf("olmadı, hiçbir şey kaydedilmedi: %w", err)
	}
	v, err := mail.OpenVault(mailKeyPath(fs))
	if err != nil {
		return err
	}
	secret, err := v.Seal(u.ID, address, pw)
	if err != nil {
		return err
	}
	if err := st.SetMailAccount(ctx, store.MailAccount{UserID: u.ID, Address: address, Secret: secret}); err != nil {
		return err
	}
	fmt.Printf("Tamam! %s için mail bağlandı, %d okunmamış mail var. Yarım dakikaya ekranda.\n", u.Name, in.Unread)
	return nil
}

func removeMail(args []string) error {
	fs := flag.NewFlagSet("mail-sil", flag.ExitOnError)
	name := fs.String("ad", "", "isim")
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
	if err := st.DeleteMailAccount(ctx, u.ID); err != nil {
		return err
	}
	fmt.Println("Mail bağlantısı silindi:", u.Name, "(uygulama şifresini Google hesabından da sil)")
	return nil
}
