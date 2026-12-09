package store

import (
	"context"
	"time"

	"github.com/edouardpagnier/greenhouse/internal/domain"
)

// SaveMeeting creates or updates a meeting.
func (s *Store) SaveMeeting(ctx context.Context, m domain.Meeting) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO meetings (id, topic_id, mode, status, started_at, duration_ms)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET status = excluded.status, duration_ms = excluded.duration_ms`,
		m.ID, m.TopicID, string(m.Mode), string(m.Status), m.StartedAt.UnixMilli(), m.Duration.Milliseconds())
	return err
}

// ListMeetings returns the meetings of a topic, or of all with "", latest
// first.
func (s *Store) ListMeetings(ctx context.Context, topicID string) ([]domain.Meeting, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, topic_id, mode, status, started_at, duration_ms FROM meetings
		WHERE ? IN ('', topic_id) ORDER BY started_at DESC, id`, topicID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Meeting
	for rows.Next() {
		var (
			m                 domain.Meeting
			started, duration int64
		)
		if err := rows.Scan(&m.ID, &m.TopicID, &m.Mode, &m.Status, &started, &duration); err != nil {
			return nil, err
		}
		m.StartedAt, m.Duration = time.UnixMilli(started), time.Duration(duration)*time.Millisecond
		out = append(out, m)
	}
	return out, rows.Err()
}

// DeleteMeeting deletes one meeting.
func (s *Store) DeleteMeeting(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM meetings WHERE id = ?`, id)
	return err
}

// DeleteMeetingsOf deletes the meetings of a topic.
func (s *Store) DeleteMeetingsOf(ctx context.Context, topicID string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM meetings WHERE topic_id = ?`, topicID)
	return err
}
