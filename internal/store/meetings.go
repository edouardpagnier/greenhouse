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
		has_audio, transcript IS NOT NULL, engine, language, COALESCE(pending, ''),
		minutes IS NOT NULL, minutes_pending, minutes_unread FROM meetings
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
			&m.HasAudio, &m.HasTranscript, &m.Engine, &m.Language, &m.Pending,
			&m.HasMinutes, &m.MinutesPending, &m.MinutesUnread); err != nil {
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

// ErrNotQueued means that a meeting no longer waits for its minutes.
var ErrNotQueued = errors.New("these minutes were cancelled")

// QueueMinutes asks for the minutes of a transcribed meeting.
func (s *Store) QueueMinutes(ctx context.Context, id string) error {
	return s.updateMeeting(ctx, `UPDATE meetings SET minutes_pending = 1 WHERE id = ? AND transcript IS NOT NULL`, id)
}

// CancelMinutes removes a meeting from the queue. Earlier minutes are kept.
func (s *Store) CancelMinutes(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE meetings SET minutes_pending = 0 WHERE id = ?`, id)
	return err
}

// TranscriptForMinutes returns the transcript of a meeting, or ErrNotQueued.
func (s *Store) TranscriptForMinutes(ctx context.Context, id string) ([]domain.Segment, error) {
	var text string
	err := s.db.QueryRowContext(ctx, `SELECT transcript FROM meetings
		WHERE id = ? AND minutes_pending AND transcript IS NOT NULL`, id).Scan(&text)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotQueued
	}
	if err != nil {
		return nil, err
	}
	var out []domain.Segment
	return out, json.Unmarshal([]byte(text), &out)
}

// SaveMinutes stores new minutes, unread, or returns ErrNotQueued.
func (s *Store) SaveMinutes(ctx context.Context, id string, m domain.Minutes) error {
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, `UPDATE meetings SET minutes = ?, minutes_pending = 0, minutes_unread = 1
		WHERE id = ? AND minutes_pending`, string(b), id)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return errors.Join(ErrNotQueued, err)
	}
	return nil
}

// EditMinutes replaces the text of minutes. What Claude changed can no longer
// be undone.
func (s *Store) EditMinutes(ctx context.Context, id string, m domain.Minutes) error {
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return s.updateMeeting(ctx, `UPDATE meetings SET minutes = ?, minutes_before = NULL WHERE id = ? AND minutes IS NOT NULL`, string(b), id)
}

// ClaudeEditMinutes replaces the minutes with Claude's version, and keeps the
// one before for the user to undo the change. Several changes in a row keep the
// version before the first.
func (s *Store) ClaudeEditMinutes(ctx context.Context, id string, m domain.Minutes) error {
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return s.updateMeeting(ctx, `UPDATE meetings SET minutes_before = COALESCE(minutes_before, minutes), minutes = ?
		WHERE id = ? AND minutes IS NOT NULL`, string(b), id)
}

// UndoMinutes puts back the minutes from before Claude changed them.
func (s *Store) UndoMinutes(ctx context.Context, id string) error {
	return s.updateMeeting(ctx, `UPDATE meetings SET minutes = minutes_before, minutes_before = NULL
		WHERE id = ? AND minutes_before IS NOT NULL`, id)
}

// MinutesChanged reports whether Claude changed the minutes, and the user can
// undo it.
func (s *Store) MinutesChanged(ctx context.Context, id string) (bool, error) {
	var changed bool
	err := s.db.QueryRowContext(ctx, `SELECT minutes_before IS NOT NULL FROM meetings WHERE id = ?`, id).Scan(&changed)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return changed, err
}

// Minutes returns the minutes of a meeting.
func (s *Store) Minutes(ctx context.Context, id string) (domain.Minutes, error) {
	var (
		text string
		out  domain.Minutes
	)
	err := s.db.QueryRowContext(ctx, `SELECT minutes FROM meetings WHERE id = ? AND minutes IS NOT NULL`, id).Scan(&text)
	if errors.Is(err, sql.ErrNoRows) {
		return out, errors.New("this meeting has no minutes")
	}
	if err != nil {
		return out, err
	}
	return out, json.Unmarshal([]byte(text), &out)
}

// MinutesRead records that the user opened the minutes of a meeting.
func (s *Store) MinutesRead(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE meetings SET minutes_unread = 0 WHERE id = ?`, id)
	return err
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

// MeetingText is what was said in a meeting, for the search.
type MeetingText struct {
	ID, TopicID string
	StartedAt   time.Time
	Transcript  []domain.Segment
	Minutes     *domain.Minutes
}

// EachMeetingText goes through the transcribed meetings, latest first. do must
// not use the store.
func (s *Store) EachMeetingText(ctx context.Context, do func(MeetingText)) error {
	rows, err := s.db.QueryContext(ctx, `SELECT id, topic_id, started_at, transcript, minutes FROM meetings
		WHERE transcript IS NOT NULL ORDER BY started_at DESC, id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var (
			m          MeetingText
			started    int64
			transcript string
			minutes    sql.NullString
		)
		if err := rows.Scan(&m.ID, &m.TopicID, &started, &transcript, &minutes); err != nil {
			return err
		}
		m.StartedAt = time.UnixMilli(started)
		if err := json.Unmarshal([]byte(transcript), &m.Transcript); err != nil {
			return err
		}
		if minutes.Valid {
			m.Minutes = &domain.Minutes{}
			if err := json.Unmarshal([]byte(minutes.String), m.Minutes); err != nil {
				return err
			}
		}
		do(m)
	}
	return rows.Err()
}
