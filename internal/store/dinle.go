package store

import (
	"context"
	"errors"
)

// Dinleme sayacı: sesten yazıya çevirme servisine giden kayıtlar. Satırlar
// hiç silinmez; kullanım freni (internal/kulak) bu tabloya dayanır.
const sttSchema = `
CREATE TABLE IF NOT EXISTS stt_usage (
	day      TEXT NOT NULL,
	user_id  INTEGER NOT NULL,
	requests INTEGER NOT NULL DEFAULT 0,
	ms       INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (day, user_id)
);
`

// ReserveSTT hatalarında kayıt dışarıya GÖNDERİLMEMELİDİR.
var (
	ErrSTTDay   = errors.New("günlük dinleme sınırı doldu")
	ErrSTTClock = errors.New("netbook'un saati geri gitmiş, dinleme sayacına güvenilemez")
)

// STTUsage, bir kişinin dinleme kullanımıdır.
type STTUsage struct {
	UserID   int64
	Requests int64
	Ms       int64
}

// ReserveSTT, ms uzunluğundaki bir kaydı sayaca yazar; ama sadece bugünkü
// istek sınırına (herkes birlikte) sığıyorsa. Denetim ve yazma tek
// işlemdedir; istek başarısız olsa bile sayaç geri alınmaz.
func (s *Store) ReserveSTT(ctx context.Context, day string, userID, ms, dayLimit int64) error {
	if len(day) != len("2006-01-02") || ms <= 0 {
		return errors.New("geçersiz dinleme kaydı")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var last string
	var today int64
	err = tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(day), ''),
			COALESCE(SUM(CASE WHEN day = ?1 THEN requests END), 0)
		FROM stt_usage`, day).Scan(&last, &today)
	if err != nil {
		return err
	}
	switch {
	case last > day:
		return ErrSTTClock
	case today+1 > dayLimit:
		return ErrSTTDay
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO stt_usage(day, user_id, requests, ms) VALUES(?,?,1,?)
		ON CONFLICT(day, user_id) DO UPDATE SET requests = requests + 1, ms = ms + excluded.ms`,
		day, userID, ms); err != nil {
		return err
	}
	return tx.Commit()
}

// STTUsageFor, bir günün ("2006-01-02") ya da ayın ("2006-01") kişi başı toplamıdır.
func (s *Store) STTUsageFor(ctx context.Context, period string) ([]STTUsage, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT user_id, SUM(requests), SUM(ms) FROM stt_usage
		WHERE substr(day, 1, ?) = ? GROUP BY user_id ORDER BY user_id`, len(period), period)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []STTUsage
	for rows.Next() {
		var u STTUsage
		if err := rows.Scan(&u.UserID, &u.Requests, &u.Ms); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}
