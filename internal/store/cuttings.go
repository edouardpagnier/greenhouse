package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/edouardpagnier/greenhouse/internal/domain"
)

// ErrNoCutting means that the cutting does not exist.
var ErrNoCutting = errors.New("cutting not found")

const cuttingColumns = `id, topic_id, title, next_date, due_date, done_at, created_at`

func scanCutting(r rowScanner) (domain.Cutting, error) {
	var (
		c         domain.Cutting
		next, due sql.NullString
		done      sql.NullInt64
		created   int64
	)
	if err := r.Scan(&c.ID, &c.TopicID, &c.Title, &next, &due, &done, &created); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			err = ErrNoCutting
		}
		return c, err
	}
	if next.Valid {
		c.NextDate = &next.String
	}
	if due.Valid {
		c.DueDate = &due.String
	}
	if done.Valid {
		t := time.UnixMilli(done.Int64)
		c.DoneAt = &t
	}
	c.CreatedAt = time.UnixMilli(created)
	return c, nil
}

func nullable(s *string) any {
	if s == nil {
		return nil
	}
	return *s
}

// SaveCutting inserts or replaces a cutting.
func (s *Store) SaveCutting(ctx context.Context, c domain.Cutting) error {
	var done any
	if c.DoneAt != nil {
		done = c.DoneAt.UnixMilli()
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO cuttings (`+cuttingColumns+`) VALUES (?,?,?,?,?,?,?)
		ON CONFLICT (id) DO UPDATE SET title = excluded.title, next_date = excluded.next_date,
		due_date = excluded.due_date, done_at = excluded.done_at`,
		c.ID, c.TopicID, c.Title, nullable(c.NextDate), nullable(c.DueDate), done, c.CreatedAt.UnixMilli())
	return err
}

// Cutting returns one cutting.
func (s *Store) Cutting(ctx context.Context, id string) (domain.Cutting, error) {
	return scanCutting(s.db.QueryRowContext(ctx, `SELECT `+cuttingColumns+` FROM cuttings WHERE id = ?`, id))
}

// Cuttings returns the cuttings of a topic, oldest first.
func (s *Store) Cuttings(ctx context.Context, topicID string) ([]domain.Cutting, error) {
	return s.cuttings(ctx, `WHERE topic_id = ?`, topicID)
}

// OpenCuttings returns the cuttings still to do, of every topic.
func (s *Store) OpenCuttings(ctx context.Context) ([]domain.Cutting, error) {
	return s.cuttings(ctx, `WHERE done_at IS NULL`)
}

func (s *Store) cuttings(ctx context.Context, where string, args ...any) ([]domain.Cutting, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+cuttingColumns+` FROM cuttings `+where+` ORDER BY topic_id, created_at, id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Cutting{}
	for rows.Next() {
		c, err := scanCutting(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// DeleteCuttingsOf removes the cuttings of a topic.
func (s *Store) DeleteCuttingsOf(ctx context.Context, topicID string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM cuttings WHERE topic_id = ?`, topicID)
	return err
}

// DeleteCutting removes one cutting.
func (s *Store) DeleteCutting(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM cuttings WHERE id = ?`, id)
	return err
}
