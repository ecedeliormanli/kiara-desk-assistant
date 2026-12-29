package store

import (
	"context"
	"time"
)

// Mail hesapları. Şifre burada açık durmaz: internal/mail onu ayrı bir
// dosyadaki anahtarla şifreleyip verir.
const mailSchema = `
CREATE TABLE IF NOT EXISTS mail_accounts (
	user_id    INTEGER PRIMARY KEY REFERENCES users(id),
	address    TEXT NOT NULL,
	secret     BLOB NOT NULL,
	created_at INTEGER NOT NULL
);
`

type MailAccount struct {
	UserID  int64
	Address string
	Secret  []byte // şifreli uygulama şifresi
}

// SetMailAccount, kişinin mail hesabını ekler ya da değiştirir.
func (s *Store) SetMailAccount(ctx context.Context, a MailAccount) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO mail_accounts(user_id, address, secret, created_at) VALUES(?,?,?,?)
		ON CONFLICT(user_id) DO UPDATE SET address=excluded.address, secret=excluded.secret, created_at=excluded.created_at`,
		a.UserID, a.Address, a.Secret, time.Now().Unix())
	return err
}

func (s *Store) DeleteMailAccount(ctx context.Context, userID int64) error {
	return affected(s.db.ExecContext(ctx, `DELETE FROM mail_accounts WHERE user_id=?`, userID))
}

func (s *Store) MailAccounts(ctx context.Context) ([]MailAccount, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT user_id, address, secret FROM mail_accounts ORDER BY user_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MailAccount
	for rows.Next() {
		var a MailAccount
		if err := rows.Scan(&a.UserID, &a.Address, &a.Secret); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
