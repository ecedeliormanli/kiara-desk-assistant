package mail

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
)

// KeyFile, anahtar dosyasının adıdır (veritabanının yanında durur). Gece
// yedeği sadece veritabanını kopyalar; yedeği ele geçiren şifreyi açamaz.
const KeyFile = "mail.anahtar"

// Vault, uygulama şifrelerini veritabanına şifreli koyar (AES-256-GCM).
type Vault struct{ gcm cipher.AEAD }

// OpenVault, anahtar dosyasını okur; yoksa yenisini üretir.
func OpenVault(path string) (*Vault, error) {
	key, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		key = make([]byte, 32)
		if _, err = rand.Read(key); err != nil {
			return nil, err
		}
		var f *os.File
		if f, err = os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600); err != nil {
			return nil, err
		}
		_, err = f.Write(key)
		if err2 := f.Close(); err == nil {
			err = err2
		}
	}
	if err != nil {
		return nil, err
	}
	if len(key) != 32 {
		return nil, fmt.Errorf("%s bozuk", path)
	}
	b, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(b)
	return &Vault{gcm}, err
}

// aad, şifreyi sahibine bağlar: satır başka kişiye kopyalanırsa açılmaz.
func aad(userID int64, address string) []byte {
	return []byte(fmt.Sprintf("%d %s", userID, address))
}

func (v *Vault) Seal(userID int64, address, password string) ([]byte, error) {
	nonce := make([]byte, v.gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return v.gcm.Seal(nonce, nonce, []byte(password), aad(userID, address)), nil
}

func (v *Vault) Open(userID int64, address string, secret []byte) (string, error) {
	n := v.gcm.NonceSize()
	if len(secret) < n {
		return "", errors.New("kayıtlı mail şifresi bozuk")
	}
	b, err := v.gcm.Open(nil, secret[:n], secret[n:], aad(userID, address))
	if err != nil {
		return "", errors.New("kayıtlı mail şifresi açılamadı (anahtar dosyası değişmiş olabilir)")
	}
	return string(b), nil
}

// CleanPassword, Google'ın "abcd efgh ijkl mnop" diye gösterdiği uygulama
// şifresini düzeltir. 16 harf değilse kabul etmez: yanlışlıkla asıl Google
// şifresi yazılırsa hiçbir yere gitmesin.
func CleanPassword(s string) (string, error) {
	s = strings.ToLower(strings.Join(strings.Fields(s), ""))
	if len(s) != 16 || strings.Trim(s, "abcdefghijklmnopqrstuvwxyz") != "" {
		return "", errors.New("bu bir uygulama şifresi değil (16 harf olmalı); asıl Google şifreni yazma")
	}
	return s, nil
}
