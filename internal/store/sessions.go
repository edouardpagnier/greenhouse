package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/edouardpagnier/greenhouse/internal/domain"
)

// ErrNoSession means that the session does not exist.
var ErrNoSession = errors.New("session not found")

const sessionColumns = `id, topic_id, claude_session_id, claude_state, created_at`

func scanSession(r rowScanner) (domain.Session, error) {
	var (
		s       domain.Session
		state   string
		created int64
	)
	if err := r.Scan(&s.ID, &s.TopicID, &s.ClaudeSessionID, &state, &created); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			err = ErrNoSession
		}
		return s, err
	}
	s.ClaudeState = domain.ClaudeState(state)
	s.CreatedAt = time.UnixMilli(created)
	return s, nil
}

// SaveSession inserts or replaces a session.
func (s *Store) SaveSession(ctx context.Context, ss domain.Session) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO sessions (`+sessionColumns+`) VALUES (?,?,?,?,?)
		ON CONFLICT (id) DO UPDATE SET claude_session_id = excluded.claude_session_id, claude_state = excluded.claude_state`,
		ss.ID, ss.TopicID, ss.ClaudeSessionID, string(ss.ClaudeState), ss.CreatedAt.UnixMilli())
	return err
}

// Session returns one session.
func (s *Store) Session(ctx context.Context, id string) (domain.Session, error) {
	return scanSession(s.db.QueryRowContext(ctx, `SELECT `+sessionColumns+` FROM sessions WHERE id = ?`, id))
}

// Sessions returns the sessions of a topic, oldest first.
func (s *Store) Sessions(ctx context.Context, topicID string) ([]domain.Session, error) {
	return s.sessions(ctx, `WHERE topic_id = ?`, topicID)
}

// AllSessions returns every session, by topic, oldest first.
func (s *Store) AllSessions(ctx context.Context) ([]domain.Session, error) {
	return s.sessions(ctx, ``)
}

func (s *Store) sessions(ctx context.Context, where string, args ...any) ([]domain.Session, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+sessionColumns+` FROM sessions `+where+` ORDER BY topic_id, created_at, id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Session{}
	for rows.Next() {
		ss, err := scanSession(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, ss)
	}
	return out, rows.Err()
}

// DeleteSession removes one session.
func (s *Store) DeleteSession(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE id = ?`, id)
	return err
}

// DeleteSessions removes the sessions of a topic.
func (s *Store) DeleteSessions(ctx context.Context, topicID string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE topic_id = ?`, topicID)
	return err
}
