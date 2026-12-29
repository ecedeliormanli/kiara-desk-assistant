package store

import (
	"context"
	"database/sql"
	"errors"
)

// Ev düzeni: aile mesajları, alışkanlıklar, ev işi sırası ve yemek menüsü.
const houseSchema = `
CREATE TABLE IF NOT EXISTS family_messages (
	id         INTEGER PRIMARY KEY,
	from_id    INTEGER NOT NULL REFERENCES users(id),
	to_id      INTEGER NOT NULL REFERENCES users(id),
	text       TEXT NOT NULL,
	created_at INTEGER NOT NULL,
	spoken_at  INTEGER,
	read_at    INTEGER
);
CREATE INDEX IF NOT EXISTS family_messages_to ON family_messages(to_id, read_at);
CREATE TABLE IF NOT EXISTS habits (
	id         INTEGER PRIMARY KEY,
	user_id    INTEGER NOT NULL REFERENCES users(id),
	name       TEXT NOT NULL,
	created_at INTEGER NOT NULL,
	deleted_at INTEGER
);
CREATE TABLE IF NOT EXISTS habit_days (
	habit_id INTEGER NOT NULL REFERENCES habits(id),
	day      TEXT NOT NULL,
	PRIMARY KEY (habit_id, day)
);
CREATE TABLE IF NOT EXISTS chores (
	id         INTEGER PRIMARY KEY,
	name       TEXT NOT NULL,
	week       TEXT NOT NULL,
	created_by INTEGER NOT NULL REFERENCES users(id),
	deleted_at INTEGER
);
CREATE TABLE IF NOT EXISTS chore_people (
	chore_id INTEGER NOT NULL REFERENCES chores(id),
	pos      INTEGER NOT NULL,
	user_id  INTEGER NOT NULL REFERENCES users(id),
	PRIMARY KEY (chore_id, pos)
);
CREATE TABLE IF NOT EXISTS meals (
	day         TEXT PRIMARY KEY,
	name        TEXT NOT NULL,
	ingredients TEXT NOT NULL,
	updated_by  INTEGER NOT NULL REFERENCES users(id)
);
`

// ---- Aile mesajları ----

type FamilyMessage struct {
	ID        int64
	FromID    int64
	ToID      int64
	Text      string
	CreatedAt int64
	ReadAt    int64 // 0: daha görmedi
}

const messageCols = `id, from_id, to_id, text, created_at, COALESCE(read_at,0)`

func (s *Store) AddFamilyMessage(ctx context.Context, m FamilyMessage) (FamilyMessage, error) {
	res, err := s.db.ExecContext(ctx, `INSERT INTO family_messages(from_id, to_id, text, created_at) VALUES(?,?,?,?)`,
		m.FromID, m.ToID, m.Text, m.CreatedAt)
	if err != nil {
		return FamilyMessage{}, err
	}
	m.ID, err = res.LastInsertId()
	return m, err
}

func (s *Store) familyMessages(ctx context.Context, q string, args ...any) ([]FamilyMessage, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+messageCols+` FROM family_messages WHERE `+q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []FamilyMessage
	for rows.Next() {
		var m FamilyMessage
		if err := rows.Scan(&m.ID, &m.FromID, &m.ToID, &m.Text, &m.CreatedAt, &m.ReadAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// FamilyMessages, kişinin yolladığı ve ona gelen son mesajlardır (yeniden eskiye).
func (s *Store) FamilyMessages(ctx context.Context, userID int64, limit int) ([]FamilyMessage, error) {
	return s.familyMessages(ctx, `from_id=? OR to_id=? ORDER BY id DESC LIMIT ?`, userID, userID, limit)
}

// UnreadMessages, kişinin daha görmediği mesajlardır (eskiden yeniye).
func (s *Store) UnreadMessages(ctx context.Context, userID int64) ([]FamilyMessage, error) {
	return s.familyMessages(ctx, `to_id=? AND read_at IS NULL ORDER BY id`, userID)
}

func (s *Store) MarkMessageRead(ctx context.Context, userID, id, ts int64) error {
	return affected(s.db.ExecContext(ctx, `UPDATE family_messages SET read_at=COALESCE(read_at, ?) WHERE id=? AND to_id=?`, ts, id, userID))
}

// SpeakMessageOnce, mesaj ilk kez okunacaksa onu döner ve okundu diye işaretler;
// kişinin ikinci ekranı da gösterirse ErrNotFound gelir, ses bir kez çıkar.
func (s *Store) SpeakMessageOnce(ctx context.Context, userID, id, ts int64) (FamilyMessage, error) {
	var m FamilyMessage
	err := s.db.QueryRowContext(ctx, `UPDATE family_messages SET spoken_at=?
		WHERE id=? AND to_id=? AND spoken_at IS NULL AND read_at IS NULL RETURNING `+messageCols, ts, id, userID).
		Scan(&m.ID, &m.FromID, &m.ToID, &m.Text, &m.CreatedAt, &m.ReadAt)
	if errors.Is(err, sql.ErrNoRows) {
		return m, ErrNotFound
	}
	return m, err
}

// ---- Alışkanlıklar (kişiye özel) ----

type Habit struct {
	ID     int64
	UserID int64
	Name   string
}

func (s *Store) AddHabit(ctx context.Context, h Habit, ts int64) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO habits(user_id, name, created_at) VALUES(?,?,?)`, h.UserID, h.Name, ts)
	return err
}

func (s *Store) Habits(ctx context.Context, userID int64) ([]Habit, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, user_id, name FROM habits WHERE user_id=? AND deleted_at IS NULL ORDER BY id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Habit
	for rows.Next() {
		var h Habit
		if err := rows.Scan(&h.ID, &h.UserID, &h.Name); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

func (s *Store) DeleteHabit(ctx context.Context, userID, id, ts int64) error {
	return affected(s.db.ExecContext(ctx, `UPDATE habits SET deleted_at=? WHERE id=? AND user_id=? AND deleted_at IS NULL`, ts, id, userID))
}

// HabitDays, kişinin alışkanlıklarının yapıldığı günlerdir.
func (s *Store) HabitDays(ctx context.Context, userID int64) (map[int64]map[string]bool, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT d.habit_id, d.day FROM habit_days d
		JOIN habits h ON h.id=d.habit_id WHERE h.user_id=? AND h.deleted_at IS NULL`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]map[string]bool{}
	for rows.Next() {
		var id int64
		var day string
		if err := rows.Scan(&id, &day); err != nil {
			return nil, err
		}
		if out[id] == nil {
			out[id] = map[string]bool{}
		}
		out[id][day] = true
	}
	return out, rows.Err()
}

// SetHabitDay, sadece kişinin kendi alışkanlığını o gün için işaretler ya da işareti kaldırır.
func (s *Store) SetHabitDay(ctx context.Context, userID, id int64, day string, done bool) error {
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM habits WHERE id=? AND user_id=? AND deleted_at IS NULL`, id, userID).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	q := `DELETE FROM habit_days WHERE habit_id=? AND day=?`
	if done {
		q = `INSERT OR IGNORE INTO habit_days(habit_id, day) VALUES(?,?)`
	}
	_, err := s.db.ExecContext(ctx, q, id, day)
	return err
}

// ---- Ev işleri (ortak) ----

type Chore struct {
	ID     int64
	Name   string
	Week   string  // sıranın ilk kişide olduğu haftanın pazartesisi
	People []int64 // sıra
}

func (s *Store) AddChore(ctx context.Context, c Chore, by int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `INSERT INTO chores(name, week, created_by) VALUES(?,?,?)`, c.Name, c.Week, by)
	if err != nil {
		return err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return err
	}
	for i, u := range c.People {
		if _, err := tx.ExecContext(ctx, `INSERT INTO chore_people(chore_id, pos, user_id) VALUES(?,?,?)`, id, i, u); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) Chores(ctx context.Context) ([]Chore, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT c.id, c.name, c.week, p.user_id FROM chores c
		JOIN chore_people p ON p.chore_id=c.id WHERE c.deleted_at IS NULL ORDER BY c.id, p.pos`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Chore
	for rows.Next() {
		var c Chore
		var u int64
		if err := rows.Scan(&c.ID, &c.Name, &c.Week, &u); err != nil {
			return nil, err
		}
		if n := len(out); n == 0 || out[n-1].ID != c.ID {
			out = append(out, c)
		}
		last := &out[len(out)-1]
		last.People = append(last.People, u)
	}
	return out, rows.Err()
}

func (s *Store) SetChoreWeek(ctx context.Context, id int64, week string) error {
	return affected(s.db.ExecContext(ctx, `UPDATE chores SET week=? WHERE id=? AND deleted_at IS NULL`, week, id))
}

func (s *Store) DeleteChore(ctx context.Context, id, ts int64) error {
	return affected(s.db.ExecContext(ctx, `UPDATE chores SET deleted_at=? WHERE id=? AND deleted_at IS NULL`, ts, id))
}

// ---- Yemek menüsü (ortak) ----

type Meal struct {
	Day         string
	Name        string
	Ingredients string // satır satır
}

func (s *Store) SetMeal(ctx context.Context, m Meal, by int64) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO meals(day, name, ingredients, updated_by) VALUES(?,?,?,?)
		ON CONFLICT(day) DO UPDATE SET name=excluded.name, ingredients=excluded.ingredients, updated_by=excluded.updated_by`,
		m.Day, m.Name, m.Ingredients, by)
	return err
}

func (s *Store) DeleteMeal(ctx context.Context, day string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM meals WHERE day=?`, day)
	return err
}

func (s *Store) meals(ctx context.Context, q string, args ...any) ([]Meal, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT day, name, ingredients FROM meals `+q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Meal
	for rows.Next() {
		var m Meal
		if err := rows.Scan(&m.Day, &m.Name, &m.Ingredients); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// Meals, iki gün arasındaki (dahil) yemeklerdir.
func (s *Store) Meals(ctx context.Context, from, to string) ([]Meal, error) {
	return s.meals(ctx, `WHERE day>=? AND day<=? ORDER BY day`, from, to)
}

// LatestMeals, en son yazılan yemeklerdir (yeniden eskiye); aynı yemek birden çok kez gelebilir.
func (s *Store) LatestMeals(ctx context.Context, limit int) ([]Meal, error) {
	return s.meals(ctx, `ORDER BY day DESC LIMIT ?`, limit)
}
