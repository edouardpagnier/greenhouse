package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/edouardpagnier/greenhouse/internal/domain"
)

// SaveMeeting creates a meeting, or updates its recording.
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
	rows, err := s.db.QueryContext(ctx, `SELECT id, topic_id, mode, status, started_at, duration_ms,
		has_audio, transcript IS NOT NULL, engine, language, COALESCE(pending, '') FROM meetings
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
		if err := rows.Scan(&m.ID, &m.TopicID, &m.Mode, &m.Status, &started, &duration,
			&m.HasAudio, &m.HasTranscript, &m.Engine, &m.Language, &m.Pending); err != nil {
			return nil, err
		}
		m.StartedAt, m.Duration = time.UnixMilli(started), time.Duration(duration)*time.Millisecond
		out = append(out, m)
	}
	return out, rows.Err()
}

// SaveTranscript stores the transcript of a meeting, which waits no more.
func (s *Store) SaveTranscript(ctx context.Context, id, engine, language string, segments []domain.Segment) error {
	b, err := json.Marshal(segments)
	if err != nil {
		return err
	}
	return s.updateMeeting(ctx, `UPDATE meetings SET transcript = ?, engine = ?, language = ?, pending = NULL WHERE id = ?`, string(b), engine, language, id)
}

// SetPending queues a meeting for transcription, or with "" removes it.
func (s *Store) SetPending(ctx context.Context, id, language string) error {
	return s.updateMeeting(ctx, `UPDATE meetings SET pending = NULLIF(?, '') WHERE id = ?`, language, id)
}

// EditTranscript replaces the text of a transcript.
func (s *Store) EditTranscript(ctx context.Context, id string, segments []domain.Segment) error {
	b, err := json.Marshal(segments)
	if err != nil {
		return err
	}
	return s.updateMeeting(ctx, `UPDATE meetings SET transcript = ? WHERE id = ? AND transcript IS NOT NULL`, string(b), id)
}

// Transcript returns the transcript of a meeting, nil if it has none.
func (s *Store) Transcript(ctx context.Context, id string) ([]domain.Segment, error) {
	var text sql.NullString
	err := s.db.QueryRowContext(ctx, `SELECT transcript FROM meetings WHERE id = ?`, id).Scan(&text)
	if err != nil || !text.Valid {
		return nil, err
	}
	var out []domain.Segment
	return out, json.Unmarshal([]byte(text.String), &out)
}

// AudioDeleted records that a meeting has no audio any more.
func (s *Store) AudioDeleted(ctx context.Context, id string) error {
	return s.updateMeeting(ctx, `UPDATE meetings SET has_audio = 0 WHERE id = ?`, id)
}

func (s *Store) updateMeeting(ctx context.Context, query string, args ...any) error {
	res, err := s.db.ExecContext(ctx, query, args...)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return errors.Join(errors.New("meeting not found"), err)
	}
	return nil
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
