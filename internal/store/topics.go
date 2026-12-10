package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/edouardpagnier/greenhouse/internal/domain"
)

const topicColumns = `id, title, notes, horizon, due_date, folder,
	claude_session_id, claude_session_started, claude_state,
	last_user_activity_at, last_claude_event_at, stale_after_minutes, dormant_until,
	status, harvested_at, last_notified_key, last_notified_at, created_at, updated_at, greenhouse_id, next_date, planned_at`

// topicSelect is what scanTopic reads.
const topicSelect = `SELECT ` + topicColumns + `,
	EXISTS (SELECT 1 FROM meetings m WHERE m.topic_id = topics.id AND m.minutes_unread) FROM topics`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanTopic(r rowScanner) (domain.Topic, error) {
	var (
		t                                                                        domain.Topic
		horizon, state, status                                                   string
		dueDate, folder, sessionID, notifiedKey, greenhouse, next                sql.NullString
		lastActivity, createdAt, updatedAt                                       int64
		lastClaude, staleAfter, dormantUntil, harvestedAt, notifiedAt, plannedAt sql.NullInt64
		started                                                                  bool
	)
	err := r.Scan(&t.ID, &t.Title, &t.Notes, &horizon, &dueDate, &folder,
		&sessionID, &started, &state,
		&lastActivity, &lastClaude, &staleAfter, &dormantUntil,
		&status, &harvestedAt, &notifiedKey, &notifiedAt, &createdAt, &updatedAt, &greenhouse, &next, &plannedAt, &t.MinutesUnread)
	if err != nil {
		return t, err
	}
	t.GreenhouseID = greenhouse.String
	t.Horizon = domain.Horizon(horizon)
	t.DueDate = strFromNull(dueDate)
	t.Folder = strFromNull(folder)
	t.ClaudeSessionID = strFromNull(sessionID)
	t.ClaudeSessionStarted = started
	t.ClaudeState = domain.ClaudeState(state)
	t.LastUserActivityAt = time.UnixMilli(lastActivity)
	t.LastClaudeEventAt = timeFromNull(lastClaude)
	t.StaleAfterMinutes = intFromNull(staleAfter)
	t.DormantUntil = timeFromNull(dormantUntil)
	t.NextDate = strFromNull(next)
	t.PlannedAt = timeFromNull(plannedAt)
	t.Status = domain.Status(status)
	t.HarvestedAt = timeFromNull(harvestedAt)
	t.LastNotifiedKey = strFromNull(notifiedKey)
	t.LastNotifiedAt = timeFromNull(notifiedAt)
	t.CreatedAt = time.UnixMilli(createdAt)
	t.UpdatedAt = time.UnixMilli(updatedAt)
	return t, nil
}

func topicArgs(t domain.Topic) []any {
	return []any{t.ID, t.Title, t.Notes, string(t.Horizon), strOrNil(t.DueDate), strOrNil(t.Folder),
		strOrNil(t.ClaudeSessionID), t.ClaudeSessionStarted, string(t.ClaudeState),
		t.LastUserActivityAt.UnixMilli(), msOrNil(t.LastClaudeEventAt), intOrNil(t.StaleAfterMinutes), msOrNil(t.DormantUntil),
		string(t.Status), msOrNil(t.HarvestedAt), strOrNil(t.LastNotifiedKey), msOrNil(t.LastNotifiedAt),
		t.CreatedAt.UnixMilli(), t.UpdatedAt.UnixMilli(), sql.NullString{String: t.GreenhouseID, Valid: t.GreenhouseID != ""},
		strOrNil(t.NextDate), msOrNil(t.PlannedAt)}
}

// CreateTopic inserts a new topic.
func (s *Store) CreateTopic(ctx context.Context, t domain.Topic) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO topics (`+topicColumns+`) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		topicArgs(t)...)
	return err
}

// UpdateTopic overwrites every column of an existing topic.
func (s *Store) UpdateTopic(ctx context.Context, t domain.Topic) error {
	args := topicArgs(t)
	// Move id to the end for the WHERE clause.
	args = append(args[1:], args[0])
	res, err := s.db.ExecContext(ctx, `UPDATE topics SET
		title = ?, notes = ?, horizon = ?, due_date = ?, folder = ?,
		claude_session_id = ?, claude_session_started = ?, claude_state = ?,
		last_user_activity_at = ?, last_claude_event_at = ?, stale_after_minutes = ?, dormant_until = ?,
		status = ?, harvested_at = ?, last_notified_key = ?, last_notified_at = ?, created_at = ?, updated_at = ?, greenhouse_id = ?, next_date = ?, planned_at = ?
		WHERE id = ?`, args...)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// GetTopic returns a topic by id.
func (s *Store) GetTopic(ctx context.Context, id string) (domain.Topic, error) {
	t, err := scanTopic(s.db.QueryRowContext(ctx, topicSelect+` WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return t, domain.ErrNotFound
	}
	return t, err
}

// ListTopics returns topics with one of the given statuses, oldest first.
func (s *Store) ListTopics(ctx context.Context, statuses ...domain.Status) ([]domain.Topic, error) {
	if len(statuses) == 0 {
		return nil, nil
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(statuses)), ",")
	args := make([]any, len(statuses))
	for i, st := range statuses {
		args[i] = string(st)
	}
	rows, err := s.db.QueryContext(ctx,
		topicSelect+` WHERE status IN (`+placeholders+`) ORDER BY created_at, id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Topic
	for rows.Next() {
		t, err := scanTopic(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}
