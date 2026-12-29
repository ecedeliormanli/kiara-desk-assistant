package store

import (
	"context"
	"database/sql"
	"errors"
)

// Takvim ve fotoğraflar. Günlü notlar notes.gun sütununda, hatırlatmalar
// reminders tablosunda durur; burada sadece doğum günleri ve fotoğraflar var.
// AUTOINCREMENT: silinen fotoğrafın numarası yenisine verilmesin, doğum günü yanlış fotoğrafı göstermesin.
const calendarSchema = `
CREATE TABLE IF NOT EXISTS photos (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	owner_id   INTEGER NOT NULL REFERENCES users(id),
	shared     INTEGER NOT NULL,
	created_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS birthdays (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	name       TEXT NOT NULL,
	month      INTEGER NOT NULL,
	day        INTEGER NOT NULL,
	year       INTEGER NOT NULL DEFAULT 0,
	photo_id   INTEGER NOT NULL DEFAULT 0,
	created_by INTEGER NOT NULL REFERENCES users(id),
	created_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS birthday_greetings (
	user_id     INTEGER NOT NULL,
	birthday_id INTEGER NOT NULL,
	year        INTEGER NOT NULL,
	PRIMARY KEY (user_id, birthday_id, year)
);
`

// ---- Fotoğraflar (dosyaların kendisi web paketinin klasöründe) ----

type Photo struct {
	ID        int64
	OwnerID   int64
	Shared    bool // aile görür; değilse sadece sahibi
	CreatedAt int64
}

func (s *Store) AddPhoto(ctx context.Context, p Photo) (Photo, error) {
	res, err := s.db.ExecContext(ctx, `INSERT INTO photos(owner_id, shared, created_at) VALUES(?,?,?)`, p.OwnerID, p.Shared, p.CreatedAt)
	if err != nil {
		return Photo{}, err
	}
	p.ID, err = res.LastInsertId()
	return p, err
}

func (s *Store) Photo(ctx context.Context, id int64) (Photo, error) {
	var p Photo
	err := s.db.QueryRowContext(ctx, `SELECT id, owner_id, shared, created_at FROM photos WHERE id=?`, id).
		Scan(&p.ID, &p.OwnerID, &p.Shared, &p.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNotFound
	}
	return p, err
}

// Photos, kişinin görebildiği fotoğraflardır (yeniden eskiye).
func (s *Store) Photos(ctx context.Context, userID int64) ([]Photo, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, owner_id, shared, created_at FROM photos WHERE shared=1 OR owner_id=? ORDER BY id DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Photo
	for rows.Next() {
		var p Photo
		if err := rows.Scan(&p.ID, &p.OwnerID, &p.Shared, &p.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) SharePhoto(ctx context.Context, ownerID, id int64, shared bool) error {
	return affected(s.db.ExecContext(ctx, `UPDATE photos SET shared=? WHERE id=? AND owner_id=?`, shared, id, ownerID))
}

func (s *Store) DeletePhoto(ctx context.Context, ownerID, id int64) error {
	return affected(s.db.ExecContext(ctx, `DELETE FROM photos WHERE id=? AND owner_id=?`, id, ownerID))
}

// ---- Doğum günleri (herkes görür) ----

type Birthday struct {
	ID        int64
	Name      string
	Month     int
	Day       int
	Year      int   // 0: bilinmiyor
	PhotoID   int64 // 0: fotoğraf yok
	CreatedBy int64
	CreatedAt int64
}

func (s *Store) AddBirthday(ctx context.Context, b Birthday) (Birthday, error) {
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO birthdays(name, month, day, year, photo_id, created_by, created_at) VALUES(?,?,?,?,?,?,?)`,
		b.Name, b.Month, b.Day, b.Year, b.PhotoID, b.CreatedBy, b.CreatedAt)
	if err != nil {
		return Birthday{}, err
	}
	b.ID, err = res.LastInsertId()
	return b, err
}

// Birthdays, bütün doğum günleridir. Fotoğrafı silinmiş ya da aileye
// kapatılmışsa PhotoID 0 gelir.
func (s *Store) Birthdays(ctx context.Context) ([]Birthday, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT b.id, b.name, b.month, b.day, b.year, COALESCE(p.id,0), b.created_by, b.created_at
		FROM birthdays b LEFT JOIN photos p ON p.id=b.photo_id AND p.shared=1 ORDER BY b.month, b.day, b.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Birthday
	for rows.Next() {
		var b Birthday
		if err := rows.Scan(&b.ID, &b.Name, &b.Month, &b.Day, &b.Year, &b.PhotoID, &b.CreatedBy, &b.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (s *Store) DeleteBirthday(ctx context.Context, id int64) error {
	return affected(s.db.ExecContext(ctx, `DELETE FROM birthdays WHERE id=?`, id))
}

// GreetOnce, bu doğum günü bu yıl bu kişiye ilk kez gösterilecekse true döner ve işaretler.
func (s *Store) GreetOnce(ctx context.Context, userID, birthdayID int64, year int) (bool, error) {
	err := affected(s.db.ExecContext(ctx,
		`INSERT OR IGNORE INTO birthday_greetings(user_id, birthday_id, year) VALUES(?,?,?)`, userID, birthdayID, year))
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}

// RemindersBetween, kişinin o aralıktaki hatırlatmalarıdır; çalmış olanlar da gelir.
func (s *Store) RemindersBetween(ctx context.Context, userID, from, to int64) ([]Reminder, error) {
	return s.queryReminders(ctx, `canceled_at IS NULL AND user_id=? AND kind=? AND due_at>=? AND due_at<?`, userID, KindReminder, from, to)
}
