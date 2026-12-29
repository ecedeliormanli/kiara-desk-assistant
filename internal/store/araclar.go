package store

import (
	"context"
	"database/sql"
)

// Yapay zekasız araçların (not, zamanlayıcı, hatırlatma) tabloları. Ayrı
// dosyada duruyor ki başka işler store.go'daki şemayı rahat değiştirsin.
const toolsSchema = `
CREATE TABLE IF NOT EXISTS notes (
	id         INTEGER PRIMARY KEY,
	user_id    INTEGER NOT NULL REFERENCES users(id),
	text       TEXT NOT NULL,
	created_at INTEGER NOT NULL,
	deleted_at INTEGER
);
CREATE TABLE IF NOT EXISTS reminders (
	id          INTEGER PRIMARY KEY,
	user_id     INTEGER NOT NULL REFERENCES users(id),
	kind        TEXT NOT NULL,
	text        TEXT NOT NULL,
	due_at      INTEGER NOT NULL,
	created_at  INTEGER NOT NULL,
	fired_at    INTEGER,
	canceled_at INTEGER
);
CREATE INDEX IF NOT EXISTS reminders_due ON reminders(due_at) WHERE fired_at IS NULL AND canceled_at IS NULL;
CREATE TABLE IF NOT EXISTS morning_briefs (
	user_id INTEGER PRIMARY KEY,
	day     TEXT NOT NULL
);
`

// Hatırlatma türleri.
const (
	KindReminder = "hatirlatma"
	KindTimer    = "zamanlayici"
	KindPomodoro = "pomodoro" // yazısı aşama ve tur: "calis 1"
)

type Note struct {
	ID        int64
	UserID    int64
	Text      string
	Day       string // takvimdeki günü ("2027-03-09"); boş = günsüz not
	CreatedAt int64
}

type Reminder struct {
	ID        int64
	UserID    int64
	Kind      string
	Text      string
	DueAt     int64
	AllDay    bool // bütün gün: DueAt günün başıdır, çalmaz, o gün kart olarak durur
	CreatedAt int64
}

func (s *Store) AddNote(ctx context.Context, n Note) (Note, error) {
	res, err := s.db.ExecContext(ctx, `INSERT INTO notes(user_id, text, gun, created_at) VALUES(?,?,?,?)`, n.UserID, n.Text, n.Day, n.CreatedAt)
	if err != nil {
		return Note{}, err
	}
	n.ID, _ = res.LastInsertId()
	return n, nil
}

// Notes, kişinin silinmemiş notlarıdır (eskiden yeniye).
func (s *Store) Notes(ctx context.Context, userID int64) ([]Note, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, user_id, text, gun, created_at FROM notes WHERE user_id=? AND deleted_at IS NULL ORDER BY id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ns []Note
	for rows.Next() {
		var n Note
		if err := rows.Scan(&n.ID, &n.UserID, &n.Text, &n.Day, &n.CreatedAt); err != nil {
			return nil, err
		}
		ns = append(ns, n)
	}
	return ns, rows.Err()
}

// DeleteNote, sadece o kişinin notunu siler.
func (s *Store) DeleteNote(ctx context.Context, userID, id, ts int64) error {
	return affected(s.db.ExecContext(ctx, `UPDATE notes SET deleted_at=? WHERE id=? AND user_id=? AND deleted_at IS NULL`, ts, id, userID))
}

func (s *Store) AddReminder(ctx context.Context, r Reminder) (Reminder, error) {
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO reminders(user_id, kind, text, due_at, all_day, created_at) VALUES(?,?,?,?,?,?)`,
		r.UserID, r.Kind, r.Text, r.DueAt, r.AllDay, r.CreatedAt)
	if err != nil {
		return Reminder{}, err
	}
	r.ID, _ = res.LastInsertId()
	return r, nil
}

const reminderCols = `id, user_id, kind, text, due_at, all_day, created_at`

// reminders, bekleyenlerdir: çalmamış ve iptal edilmemiş.
func (s *Store) reminders(ctx context.Context, q string, args ...any) ([]Reminder, error) {
	return s.queryReminders(ctx, `fired_at IS NULL AND canceled_at IS NULL AND `+q, args...)
}

func (s *Store) queryReminders(ctx context.Context, q string, args ...any) ([]Reminder, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+reminderCols+` FROM reminders WHERE `+q+` ORDER BY due_at, id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var rs []Reminder
	for rows.Next() {
		var r Reminder
		if err := rows.Scan(&r.ID, &r.UserID, &r.Kind, &r.Text, &r.DueAt, &r.AllDay, &r.CreatedAt); err != nil {
			return nil, err
		}
		rs = append(rs, r)
	}
	return rs, rows.Err()
}

// Reminders, kişinin bekleyen hatırlatma ya da zamanlayıcılarıdır (en yakını önce).
func (s *Store) Reminders(ctx context.Context, userID int64, kind string) ([]Reminder, error) {
	return s.reminders(ctx, `user_id=? AND kind=?`, userID, kind)
}

// DueReminders, zamanı gelmiş (ya da netbook kapalıyken geçmiş) olanlardır; bütün gün süren, günü bitince gelir.
func (s *Store) DueReminders(ctx context.Context, now int64) ([]Reminder, error) {
	return s.reminders(ctx, `due_at + all_day*86400 <= ?`, now)
}

func (s *Store) MarkFired(ctx context.Context, id, ts int64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE reminders SET fired_at=? WHERE id=?`, ts, id)
	return err
}

// AllDayReminders, herkesin o gün bütün gün süren hatırlatmalarıdır.
func (s *Store) AllDayReminders(ctx context.Context, day int64) ([]Reminder, error) {
	return s.reminders(ctx, `all_day=1 AND due_at=?`, day)
}

// CancelReminder, sadece o kişinin hatırlatmasını iptal eder. Çalmış olan da
// silinebilir: takvimde durmaya devam eder.
func (s *Store) CancelReminder(ctx context.Context, userID, id, ts int64) error {
	return affected(s.db.ExecContext(ctx,
		`UPDATE reminders SET canceled_at=? WHERE id=? AND user_id=? AND canceled_at IS NULL`, ts, id, userID))
}

// BriefOnce, sabah özetini bu kişiye bugün ilk kez gösteriyorsak true döner ve günü yazar.
func (s *Store) BriefOnce(ctx context.Context, userID int64, day string) (bool, error) {
	res, err := s.db.ExecContext(ctx, `INSERT INTO morning_briefs(user_id, day) VALUES(?,?)
		ON CONFLICT(user_id) DO UPDATE SET day=excluded.day WHERE day<>excluded.day`, userID, day)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

func affected(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
