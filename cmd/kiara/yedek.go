package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/store"
)

func backupOnce(args []string) error {
	fs := flag.NewFlagSet("yedekle", flag.ExitOnError)
	out := fs.String("dosya", "", "yedek dosyası")
	st, err := openDB(fs, args)
	if err != nil {
		return err
	}
	defer st.Close()
	if *out == "" {
		return errors.New("-dosya gerekli")
	}
	return st.Backup(context.Background(), *out)
}

// nightlyBackups her gece 03:30'da veritabanını yedekler ve son `keep` yedeği tutar.
func nightlyBackups(ctx context.Context, st *store.Store, dir string, keep int) {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		log.Printf("yedek klasörü açılamadı: %v", err)
		return
	}
	for {
		now := time.Now()
		next := time.Date(now.Year(), now.Month(), now.Day(), 3, 30, 0, 0, now.Location())
		if !next.After(now) {
			next = next.AddDate(0, 0, 1)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Until(next)):
		}
		path := filepath.Join(dir, "kiara-"+time.Now().Format("2006-01-02")+".db")
		os.Remove(path) // VACUUM INTO var olan dosyanın üstüne yazmaz
		if err := st.Backup(ctx, path); err != nil {
			log.Printf("gece yedeği başarısız: %v", err)
			continue
		}
		log.Printf("gece yedeği alındı: %s", path)
		pruneBackups(dir, keep)
	}
}

func pruneBackups(dir string, keep int) {
	files, _ := filepath.Glob(filepath.Join(dir, "kiara-*.db"))
	sort.Strings(files)
	for len(files) > keep {
		os.Remove(files[0])
		files = files[1:]
	}
}
