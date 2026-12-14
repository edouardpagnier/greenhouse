package store

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/edouardpagnier/greenhouse/internal/domain"
)

// The session of each topic becomes its first session, with the topic's id.
func TestMigrationToSessions(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "v10.db")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	ms, err := loadMigrations()
	if err != nil {
		t.Fatal(err)
	}
	qs := []string{`CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY, name TEXT NOT NULL, applied_at INTEGER NOT NULL)`}
	for i, m := range ms[:10] {
		qs = append(qs, m.sql, fmt.Sprintf(`INSERT INTO schema_migrations VALUES (%d, 'm', 1)`, i+1))
	}
	qs = append(qs, `INSERT INTO topics (id, title, notes, horizon, last_user_activity_at, status, created_at, updated_at, claude_session_id, claude_state) VALUES
		('a', 'With', '', 'week', 5, 'active', 3, 4, 'sa', 'idle'), ('b', 'Without', '', 'today', 5, 'active', 1, 2, NULL, 'none')`)
	for _, q := range qs {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()
	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	all, err := s.AllSessions(ctx)
	if err != nil || len(all) != 1 || all[0].ID != "a" || all[0].TopicID != "a" || all[0].ClaudeSessionID != "sa" || all[0].ClaudeState != domain.ClaudeIdle || all[0].CreatedAt.UnixMilli() != 3 {
		t.Fatalf("%+v %v", all, err)
	}
	if tp, err := s.GetTopic(ctx, "a"); err != nil || tp.ClaudeState != domain.ClaudeIdle {
		t.Fatal(tp, err)
	}
	if _, err := s.Session(ctx, "b"); err != ErrNoSession {
		t.Fatal(err)
	}
}
