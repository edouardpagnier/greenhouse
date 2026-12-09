package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

// Event is one entry of the state-change journal. Meta must never contain
// prompt or message contents.
type Event struct {
	ID        int64
	TopicID   string
	At        time.Time
	Kind      string
	FromState string
	ToState   string
	Meta      map[string]string
}

// AppendEvent adds an entry to the journal.
func (s *Store) AppendEvent(ctx context.Context, e Event) error {
	var meta any
	if len(e.Meta) > 0 {
		b, err := json.Marshal(e.Meta)
		if err != nil {
			return err
		}
		meta = string(b)
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO events (topic_id, at, kind, from_state, to_state, meta) VALUES (?, ?, ?, ?, ?, ?)`,
		nullIfEmpty(e.TopicID), e.At.UnixMilli(), e.Kind, nullIfEmpty(e.FromState), nullIfEmpty(e.ToState), meta)
	return err
}

// ListEvents returns a topic's events, most recent first.
func (s *Store) ListEvents(ctx context.Context, topicID string, limit int) ([]Event, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, COALESCE(topic_id, ''), at, kind, COALESCE(from_state, ''), COALESCE(to_state, ''), meta
		 FROM events WHERE topic_id = ? ORDER BY at DESC, id DESC LIMIT ?`, topicID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Event
	for rows.Next() {
		var (
			e    Event
			at   int64
			meta sql.NullString
		)
		if err := rows.Scan(&e.ID, &e.TopicID, &at, &e.Kind, &e.FromState, &e.ToState, &meta); err != nil {
			return nil, err
		}
		e.At = time.UnixMilli(at)
		if meta.Valid {
			if err := json.Unmarshal([]byte(meta.String), &e.Meta); err != nil {
				return nil, err
			}
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// GetSetting decodes the JSON value stored under key into dst. It returns
// false when the key is absent.
func (s *Store) GetSetting(ctx context.Context, key string, dst any) (bool, error) {
	var raw string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, key).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, json.Unmarshal([]byte(raw), dst)
}

// SetSetting stores v as JSON under key.
func (s *Store) SetSetting(ctx context.Context, key string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx,
		`INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`,
		key, string(b))
	return err
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}
