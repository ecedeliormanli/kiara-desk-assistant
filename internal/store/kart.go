package store

import "context"

// Zamanlı kartlar: kişinin seçtiği gün ve saatlerde Kiara'nın gözlerinin
// altında duran kartlar (mantığı internal/araclar/kart.go'da).
const cardSchema = `
CREATE TABLE IF NOT EXISTS cards (
	id         INTEGER PRIMARY KEY,
	user_id    INTEGER NOT NULL REFERENCES users(id),
	title      TEXT NOT NULL,
	text       TEXT NOT NULL,
	weather    INTEGER NOT NULL,
	uv         INTEGER NOT NULL,
	start_min  INTEGER NOT NULL,
	end_min    INTEGER NOT NULL,
	days       INTEGER NOT NULL,
	date       TEXT NOT NULL,
	alarm      INTEGER NOT NULL,
	enabled    INTEGER NOT NULL
);
`

// Card, bir zamanlı karttır. Days doluysa her hafta o günlerde tekrarlar
// (bit 0 = pazar, time.Weekday sırası); 0 ise bir kez, Date gününde çıkar.
type Card struct {
	ID         int64
	UserID     int64
	Title      string
	Text       string
	Weather    bool
	UV         bool
	Brief      bool // günün özeti
	Start, End int  // gün içindeki dakika
	Days       int
	Date       string // "2026-12-28"
	Alarm      bool
	Enabled    bool
}

const cardCols = `id, user_id, title, text, weather, uv, brief, start_min, end_min, days, date, alarm, enabled`

func (s *Store) cards(ctx context.Context, q string, args ...any) ([]Card, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+cardCols+` FROM cards WHERE `+q+` ORDER BY start_min, id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var cs []Card
	for rows.Next() {
		var c Card
		if err := rows.Scan(&c.ID, &c.UserID, &c.Title, &c.Text, &c.Weather, &c.UV, &c.Brief, &c.Start, &c.End, &c.Days, &c.Date, &c.Alarm, &c.Enabled); err != nil {
			return nil, err
		}
		cs = append(cs, c)
	}
	return cs, rows.Err()
}

// Cards, kişinin bütün kartlarıdır (saat sırasıyla).
func (s *Store) Cards(ctx context.Context, userID int64) ([]Card, error) {
	return s.cards(ctx, `user_id=?`, userID)
}

// EnabledCards, herkesin açık kartlarıdır.
func (s *Store) EnabledCards(ctx context.Context) ([]Card, error) {
	return s.cards(ctx, `enabled=1`)
}

// SaveCard, ID 0 ise yeni kart ekler, değilse o kişinin kartını değiştirir.
func (s *Store) SaveCard(ctx context.Context, c Card) (Card, error) {
	if c.ID == 0 {
		res, err := s.db.ExecContext(ctx, `INSERT INTO cards(user_id, title, text, weather, uv, brief, start_min, end_min, days, date, alarm, enabled)
			VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`, c.UserID, c.Title, c.Text, c.Weather, c.UV, c.Brief, c.Start, c.End, c.Days, c.Date, c.Alarm, c.Enabled)
		if err != nil {
			return Card{}, err
		}
		c.ID, err = res.LastInsertId()
		return c, err
	}
	return c, affected(s.db.ExecContext(ctx, `UPDATE cards SET title=?, text=?, weather=?, uv=?, brief=?, start_min=?, end_min=?, days=?, date=?, alarm=?, enabled=?
		WHERE id=? AND user_id=?`, c.Title, c.Text, c.Weather, c.UV, c.Brief, c.Start, c.End, c.Days, c.Date, c.Alarm, c.Enabled, c.ID, c.UserID))
}

// DeleteCard, sadece o kişinin kartını siler.
func (s *Store) DeleteCard(ctx context.Context, userID, id int64) error {
	return affected(s.db.ExecContext(ctx, `DELETE FROM cards WHERE id=? AND user_id=?`, id, userID))
}
