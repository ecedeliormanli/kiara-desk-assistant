package store

import (
	"context"
	"errors"
)

// Ses sayacı: Google'a gönderilen harfler. Satırlar hiç silinmez; ücret
// freni (internal/ses) bu tabloya dayanır.
const ttsSchema = `
CREATE TABLE IF NOT EXISTS tts_usage (
	day      TEXT NOT NULL,
	user_id  INTEGER NOT NULL,
	requests INTEGER NOT NULL DEFAULT 0,
	chars    INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (day, user_id)
);
`

// ReserveTTS hatalarında istek Google'a GÖNDERİLMEMELİDİR.
var (
	ErrTTSMonth = errors.New("aylık ses sınırı doldu")
	ErrTTSDay   = errors.New("günlük ses sınırı doldu")
	ErrTTSClock = errors.New("netbook'un saati geri gitmiş, ses sayacına güvenilemez")
)

// TTSUsage, bir kişinin ses kullanımıdır.
type TTSUsage struct {
	UserID   int64
	Requests int64
	Chars    int64
}

// ReserveTTS, chars harfi sayaca yazar; ama sadece hem ay hem gün sınırına
// sığıyorsa. Denetim ve yazma tek işlemdedir. Google'a istek ANCAK bu nil
// dönerse gider; istek sonradan başarısız olsa bile sayaç geri alınmaz.
func (s *Store) ReserveTTS(ctx context.Context, day string, userID, chars, monthLimit, dayLimit int64) error {
	if len(day) != len("2006-01-02") || chars <= 0 {
		return errors.New("geçersiz ses kaydı")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var last string
	var month, today int64
	err = tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(day), ''),
			COALESCE(SUM(CASE WHEN substr(day,1,7) = substr(?1,1,7) THEN chars END), 0),
			COALESCE(SUM(CASE WHEN day = ?1 THEN chars END), 0)
		FROM tts_usage`, day).Scan(&last, &month, &today)
	if err != nil {
		return err
	}
	switch {
	case last > day:
		return ErrTTSClock
	case month+chars > monthLimit:
		return ErrTTSMonth
	case today+chars > dayLimit:
		return ErrTTSDay
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO tts_usage(day, user_id, requests, chars) VALUES(?,?,1,?)
		ON CONFLICT(day, user_id) DO UPDATE SET requests = requests + 1, chars = chars + excluded.chars`,
		day, userID, chars); err != nil {
		return err
	}
	return tx.Commit()
}

// TTSUsageFor, bir günün ("2006-01-02") ya da ayın ("2006-01") kişi başı toplamıdır.
func (s *Store) TTSUsageFor(ctx context.Context, period string) ([]TTSUsage, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT user_id, SUM(requests), SUM(chars) FROM tts_usage
		WHERE substr(day, 1, ?) = ? GROUP BY user_id ORDER BY user_id`, len(period), period)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TTSUsage
	for rows.Next() {
		var u TTSUsage
		if err := rows.Scan(&u.UserID, &u.Requests, &u.Chars); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}
