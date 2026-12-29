// Package store, Kiara'nın SQLite veritabanı katmanıdır.
package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// ErrNotFound, aranan kayıt yoksa döner.
var ErrNotFound = errors.New("kayıt bulunamadı")

// Liste adları.
const (
	ListPersonal = "kisisel"
	ListFamily   = "aile"
	ListShopping = "alisveris" // ortak alışveriş listesi
)

type User struct {
	ID        int64   `json:"id"`
	Name      string  `json:"name"`
	Color     string  `json:"color"`
	Assistant string  `json:"assistant"` // bu kişinin robota verdiği isim
	Look      RawJSON `json:"gorunum"`   // yüz görünümü (core.Look, JSON olarak saklanır)
	Lang      string  `json:"dil"`       // "tr" ya da "en": sayfalar, kartlar, araçlar ve Kiara'nın cevapları
	PinHash   string  `json:"-"`
	LastSeen  int64   `json:"-"`
}

// RawJSON, veritabanında metin olarak duran ve API'de olduğu gibi JSON
// nesnesi olarak giden değerdir.
type RawJSON string

func (r RawJSON) MarshalJSON() ([]byte, error) {
	if r == "" || !json.Valid([]byte(r)) {
		return []byte("{}"), nil
	}
	return []byte(r), nil
}

type Task struct {
	ID        int64  `json:"id"`
	List      string `json:"list"`
	OwnerID   int64  `json:"owner_id,omitempty"`
	Title     string `json:"title"`
	CreatedBy int64  `json:"created_by"`
	Source    string `json:"source"`
	CreatedAt int64  `json:"created_at"`
	DoneAt    int64  `json:"done_at,omitempty"`
	DoneBy    int64  `json:"done_by,omitempty"`
}

type Event struct {
	ID     int64  `json:"id"`
	TS     int64  `json:"ts"`
	UserID int64  `json:"user_id,omitempty"`
	Kind   string `json:"kind"`
	TaskID int64  `json:"task_id,omitempty"`
	Detail string `json:"detail"`
	Source string `json:"source"`

	// Sadece canlı duyuruda doludur, veritabanına yazılmaz.
	DetailEN string `json:"detail_en,omitempty"`
	OnlyFor  int64  `json:"-"` // kişisel görev: sadece bu kişinin ekranlarına gider; 0 = herkese
}

type Store struct {
	db        *sql.DB
	englishBy map[string]bool // dilini henüz seçmemiş olanlardan İngilizce başlayacaklar (küçük harf isim)
}

const schema = `
CREATE TABLE IF NOT EXISTS users (
	id         INTEGER PRIMARY KEY,
	name       TEXT NOT NULL UNIQUE,
	color      TEXT NOT NULL,
	pin_hash   TEXT NOT NULL,
	last_seen  INTEGER NOT NULL DEFAULT 0,
	created_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS sessions (
	token      TEXT PRIMARY KEY,
	user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	created_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS tasks (
	id         INTEGER PRIMARY KEY,
	list       TEXT NOT NULL,
	owner_id   INTEGER REFERENCES users(id),
	title      TEXT NOT NULL,
	created_by INTEGER NOT NULL REFERENCES users(id),
	source     TEXT NOT NULL,
	created_at INTEGER NOT NULL,
	done_at    INTEGER,
	done_by    INTEGER REFERENCES users(id),
	deleted_at INTEGER
);
CREATE INDEX IF NOT EXISTS tasks_open ON tasks(list, owner_id) WHERE deleted_at IS NULL;
CREATE TABLE IF NOT EXISTS events (
	id      INTEGER PRIMARY KEY,
	ts      INTEGER NOT NULL,
	user_id INTEGER,
	kind    TEXT NOT NULL,
	task_id INTEGER,
	detail  TEXT NOT NULL,
	source  TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS ai_usage (
	day           TEXT NOT NULL,
	user_id       INTEGER NOT NULL,
	messages      INTEGER NOT NULL DEFAULT 0,
	input_tokens  INTEGER NOT NULL DEFAULT 0,
	output_tokens INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (day, user_id)
);
`

// Open veritabanını açar ve tabloları gerekirse oluşturur.
func Open(path string) (*Store, error) {
	dsn := "file:" + path + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	// Tek bağlantı: netbook için yeterli ve SQLITE_BUSY derdini ortadan kaldırır.
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema + toolsSchema + ttsSchema + sttSchema + mailSchema + calendarSchema + cardSchema + houseSchema); err != nil {
		db.Close()
		return nil, fmt.Errorf("şema: %w", err)
	}
	st := &Store{db: db}
	if err := st.migrate(); err != nil {
		db.Close()
		return nil, fmt.Errorf("güncelleme: %w", err)
	}
	return st, nil
}

// DefaultAssistant, kimse isim vermediyse robotun adıdır.
const DefaultAssistant = "Kiara"

// migrate, eski veritabanlarına sonradan eklenen sütunları ekler.
func (s *Store) migrate() error {
	cols := []struct{ table, col, def string }{
		{"users", "assistant", `TEXT NOT NULL DEFAULT '` + DefaultAssistant + `'`},
		{"users", "look", `TEXT NOT NULL DEFAULT '{}'`},
		{"users", "lang", `TEXT NOT NULL DEFAULT ''`}, // boş: henüz seçmedi
		{"notes", "gun", `TEXT NOT NULL DEFAULT ''`},  // takvimdeki günü
		{"cards", "brief", `INTEGER NOT NULL DEFAULT 0`},
		{"reminders", "all_day", `INTEGER NOT NULL DEFAULT 0`},
	}
	for _, c := range cols {
		has, err := s.hasColumn(c.table, c.col)
		if err != nil {
			return err
		}
		if has {
			continue
		}
		if _, err := s.db.Exec(`ALTER TABLE ` + c.table + ` ADD COLUMN ` + c.col + ` ` + c.def); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) hasColumn(table, col string) (bool, error) {
	rows, err := s.db.Query(`SELECT name FROM pragma_table_info(?)`, table)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return false, err
		}
		if name == col {
			return true, nil
		}
	}
	return false, rows.Err()
}

func (s *Store) Close() error { return s.db.Close() }

// ---- Kullanıcılar ----

func (s *Store) AddUser(ctx context.Context, name, color, pinHash string) (User, error) {
	now := time.Now().Unix()
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO users(name, color, pin_hash, created_at) VALUES(?,?,?,?)`,
		name, color, pinHash, now)
	if err != nil {
		return User{}, err
	}
	id, _ := res.LastInsertId()
	return User{ID: id, Name: name, Color: color, Assistant: DefaultAssistant, Look: "{}", PinHash: pinHash}, nil
}

func (s *Store) SetPin(ctx context.Context, userID int64, pinHash string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE users SET pin_hash=? WHERE id=?`, pinHash, userID)
	return err
}

func (s *Store) Users(ctx context.Context) ([]User, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, color, assistant, look, lang, pin_hash, last_seen FROM users ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []User
	for rows.Next() {
		var u User
		if err := rows.Scan(&u.ID, &u.Name, &u.Color, &u.Assistant, &u.Look, &u.Lang, &u.PinHash, &u.LastSeen); err != nil {
			return nil, err
		}
		s.fillLang(&u)
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *Store) User(ctx context.Context, id int64) (User, error) {
	var u User
	err := s.db.QueryRowContext(ctx,
		`SELECT id, name, color, assistant, look, lang, pin_hash, last_seen FROM users WHERE id=?`, id).
		Scan(&u.ID, &u.Name, &u.Color, &u.Assistant, &u.Look, &u.Lang, &u.PinHash, &u.LastSeen)
	if errors.Is(err, sql.ErrNoRows) {
		return u, ErrNotFound
	}
	s.fillLang(&u)
	return u, err
}

// UserByName, kişiyi adıyla bulur; büyük küçük harf fark etmez.
func (s *Store) UserByName(ctx context.Context, name string) (User, error) {
	us, err := s.Users(ctx)
	if err != nil {
		return User{}, err
	}
	for _, u := range us {
		if strings.EqualFold(u.Name, name) {
			return u, nil
		}
	}
	return User{}, ErrNotFound
}

// SetLook, kişinin ekran rengini ve yüz görünümünü birlikte yazar.
func (s *Store) SetLook(ctx context.Context, userID int64, color string, look RawJSON) error {
	_, err := s.db.ExecContext(ctx, `UPDATE users SET color=?, look=? WHERE id=?`, color, look, userID)
	return err
}

// Diller.
const (
	LangTR = "tr"
	LangEN = "en"
)

// SetDefaultEnglish: dilini henüz seçmemiş kişilerden bunlar İngilizce
// başlar (virgülle isimler). Kişi menüden seçince onun seçimi geçerlidir.
func (s *Store) SetDefaultEnglish(names string) {
	s.englishBy = map[string]bool{}
	for _, n := range strings.Split(names, ",") {
		if n = strings.TrimSpace(n); n != "" {
			s.englishBy[strings.ToLower(n)] = true
		}
	}
}

// fillLang, seçilmemiş dili varsayılanla doldurur.
func (s *Store) fillLang(u *User) {
	if u.Lang != LangTR && u.Lang != LangEN {
		u.Lang = LangTR
		if s.englishBy[strings.ToLower(u.Name)] {
			u.Lang = LangEN
		}
	}
}

// English, kişi İngilizce mi istiyor?
func (u User) English() bool { return u.Lang == LangEN }

func (s *Store) SetLang(ctx context.Context, userID int64, lang string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE users SET lang=? WHERE id=?`, lang, userID)
	return err
}

func (s *Store) SetAssistant(ctx context.Context, userID int64, name string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE users SET assistant=? WHERE id=?`, name, userID)
	return err
}

func (s *Store) SetLastSeen(ctx context.Context, userID, ts int64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE users SET last_seen=? WHERE id=?`, ts, userID)
	return err
}

// ---- Oturumlar ----

func (s *Store) AddSession(ctx context.Context, token string, userID int64) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO sessions(token, user_id, created_at) VALUES(?,?,?)`, token, userID, time.Now().Unix())
	return err
}

func (s *Store) SessionUser(ctx context.Context, token string) (User, error) {
	var id int64
	err := s.db.QueryRowContext(ctx, `SELECT user_id FROM sessions WHERE token=?`, token).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, err
	}
	return s.User(ctx, id)
}

func (s *Store) DeleteSession(ctx context.Context, token string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE token=?`, token)
	return err
}

// ---- Görevler ----

const taskCols = `id, list, COALESCE(owner_id,0), title, created_by, source, created_at, COALESCE(done_at,0), COALESCE(done_by,0)`

func scanTask(sc interface{ Scan(...any) error }) (Task, error) {
	var t Task
	err := sc.Scan(&t.ID, &t.List, &t.OwnerID, &t.Title, &t.CreatedBy, &t.Source, &t.CreatedAt, &t.DoneAt, &t.DoneBy)
	return t, err
}

func nullable(v int64) any {
	if v == 0 {
		return nil
	}
	return v
}

func (s *Store) AddTask(ctx context.Context, t Task) (Task, error) {
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO tasks(list, owner_id, title, created_by, source, created_at) VALUES(?,?,?,?,?,?)`,
		t.List, nullable(t.OwnerID), t.Title, t.CreatedBy, t.Source, t.CreatedAt)
	if err != nil {
		return Task{}, err
	}
	t.ID, _ = res.LastInsertId()
	return t, nil
}

func (s *Store) Task(ctx context.Context, id int64) (Task, error) {
	t, err := scanTask(s.db.QueryRowContext(ctx,
		`SELECT `+taskCols+` FROM tasks WHERE id=? AND deleted_at IS NULL`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return t, ErrNotFound
	}
	return t, err
}

// SetDone görevi bitmiş (doneAt>0) ya da bitmemiş (doneAt==0) yapar.
func (s *Store) SetDone(ctx context.Context, id, doneAt, doneBy int64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE tasks SET done_at=?, done_by=? WHERE id=?`,
		nullable(doneAt), nullable(doneBy), id)
	return err
}

func (s *Store) DeleteTask(ctx context.Context, id, ts int64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE tasks SET deleted_at=? WHERE id=?`, ts, id)
	return err
}

// VisibleTasks, kullanıcının kişisel listesini, aile ve alışveriş listelerini döner:
// bitmemiş olanların hepsi ve doneSince'ten sonra bitenler.
func (s *Store) VisibleTasks(ctx context.Context, userID, doneSince int64) ([]Task, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+taskCols+` FROM tasks
		WHERE deleted_at IS NULL
		  AND ((list=? AND owner_id=?) OR list IN (?,?))
		  AND (done_at IS NULL OR done_at >= ?)
		ORDER BY created_at, id`, ListPersonal, userID, ListFamily, ListShopping, doneSince)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Task
	for rows.Next() {
		t, err := scanTask(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// ---- Olay günlüğü ("düşünce akışı") ----

func (s *Store) AddEvent(ctx context.Context, e Event) (Event, error) {
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO events(ts, user_id, kind, task_id, detail, source) VALUES(?,?,?,?,?,?)`,
		e.TS, nullable(e.UserID), e.Kind, nullable(e.TaskID), e.Detail, e.Source)
	if err != nil {
		return e, err
	}
	e.ID, _ = res.LastInsertId()
	return e, nil
}

func (s *Store) RecentEvents(ctx context.Context, limit int) ([]Event, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, ts, COALESCE(user_id,0), kind, COALESCE(task_id,0), detail, source
		FROM events ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Event
	for rows.Next() {
		var e Event
		if err := rows.Scan(&e.ID, &e.TS, &e.UserID, &e.Kind, &e.TaskID, &e.Detail, &e.Source); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// Backup veritabanının tutarlı bir kopyasını path'e yazar.
func (s *Store) Backup(ctx context.Context, path string) error {
	_, err := s.db.ExecContext(ctx, `VACUUM INTO ?`, path)
	return err
}

// ---- Kiara'nın API harcaması ----

// Usage, Claude kullanımıdır (gün = "2006-01-02").
type Usage struct {
	Day          string `json:"day"`
	UserID       int64  `json:"user_id"`
	Messages     int64  `json:"messages"`
	InputTokens  int64  `json:"input_tokens"`
	OutputTokens int64  `json:"output_tokens"`
}

// AddUsage, o günün sayaçlarına ekler.
func (s *Store) AddUsage(ctx context.Context, u Usage) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO ai_usage(day, user_id, messages, input_tokens, output_tokens)
		VALUES(?,?,?,?,?)
		ON CONFLICT(day, user_id) DO UPDATE SET
			messages = messages + excluded.messages,
			input_tokens = input_tokens + excluded.input_tokens,
			output_tokens = output_tokens + excluded.output_tokens`,
		u.Day, u.UserID, u.Messages, u.InputTokens, u.OutputTokens)
	return err
}

// UsageSince, from gününden (dahil) bugüne kişi başı toplamları verir.
func (s *Store) UsageSince(ctx context.Context, from string) ([]Usage, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT user_id, SUM(messages), SUM(input_tokens), SUM(output_tokens)
		FROM ai_usage WHERE day >= ? GROUP BY user_id ORDER BY user_id`, from)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Usage
	for rows.Next() {
		u := Usage{Day: from}
		if err := rows.Scan(&u.UserID, &u.Messages, &u.InputTokens, &u.OutputTokens); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}
