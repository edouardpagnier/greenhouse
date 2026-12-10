package store

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/edouardpagnier/greenhouse/internal/domain"
)

func openTemp(t *testing.T) (*Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.db")
	s, err := Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s, path
}

func ptr[T any](v T) *T { return &v }

func sampleTopic(now time.Time) domain.Topic {
	return domain.Topic{
		ID:                 domain.NewID(),
		Title:              "Rotate the TLS certificates",
		Notes:              "# notes\n- item",
		Horizon:            domain.HorizonWeek,
		ClaudeState:        domain.ClaudeNone,
		LastUserActivityAt: now,
		Status:             domain.StatusActive,
		CreatedAt:          now,
		UpdatedAt:          now,
	}
}

func TestOpenCreatesPrivateFileAndMigrates(t *testing.T) {
	s, path := openTemp(t)
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("db mode = %v, want 0600", info.Mode().Perm())
	}
	v, err := s.SchemaVersion(context.Background())
	if err != nil || v < 1 {
		t.Fatalf("schema version = %d, %v", v, err)
	}
}

func TestMigrationsAreIdempotent(t *testing.T) {
	s, path := openTemp(t)
	ctx := context.Background()
	v1, _ := s.SchemaVersion(ctx)
	s.Close()
	s2, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	v2, _ := s2.SchemaVersion(ctx)
	if v1 != v2 {
		t.Fatalf("version changed on reopen: %d -> %d", v1, v2)
	}
}

func TestTopicRoundTripAllFields(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	now := time.UnixMilli(time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC).UnixMilli())
	in := sampleTopic(now)
	in.DueDate = ptr("2026-12-24")
	in.Folder = ptr("/tmp/project")
	in.ClaudeSessionID = ptr(domain.NewID())
	in.ClaudeSessionStarted = true
	in.ClaudeState = domain.ClaudeWaitingInput
	in.LastClaudeEventAt = ptr(now.Add(time.Minute))
	in.StaleAfterMinutes = ptr(90)
	in.DormantUntil = ptr(now.Add(time.Hour))
	in.NextDate = ptr("2026-12-14")
	in.PlannedAt = ptr(now.Add(3 * time.Minute))
	in.LastNotifiedKey = ptr("waiting_input")
	in.LastNotifiedAt = ptr(now.Add(2 * time.Minute))

	if err := s.CreateTopic(ctx, in); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetTopic(ctx, in.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != in.Title || got.Notes != in.Notes || got.Horizon != in.Horizon ||
		*got.DueDate != *in.DueDate || *got.Folder != *in.Folder ||
		*got.ClaudeSessionID != *in.ClaudeSessionID || !got.ClaudeSessionStarted ||
		got.ClaudeState != in.ClaudeState || !got.LastUserActivityAt.Equal(in.LastUserActivityAt) ||
		!got.LastClaudeEventAt.Equal(*in.LastClaudeEventAt) || *got.StaleAfterMinutes != 90 ||
		!got.DormantUntil.Equal(*in.DormantUntil) || *got.NextDate != "2026-12-14" || !got.PlannedAt.Equal(*in.PlannedAt) || *got.LastNotifiedKey != "waiting_input" ||
		!got.LastNotifiedAt.Equal(*in.LastNotifiedAt) || !got.CreatedAt.Equal(in.CreatedAt) {
		t.Fatalf("round trip mismatch:\n in=%+v\ngot=%+v", in, got)
	}
	if got.HarvestedAt != nil {
		t.Error("HarvestedAt should be nil")
	}
}

func TestUpdateAndListByStatus(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	now := time.Now()
	a, b := sampleTopic(now), sampleTopic(now.Add(time.Second))
	for _, tp := range []domain.Topic{a, b} {
		if err := s.CreateTopic(ctx, tp); err != nil {
			t.Fatal(err)
		}
	}
	b.Status = domain.StatusHarvested
	b.HarvestedAt = ptr(now)
	b.Title = "Renamed"
	if err := s.UpdateTopic(ctx, b); err != nil {
		t.Fatal(err)
	}
	active, _ := s.ListTopics(ctx, domain.StatusActive)
	harvested, _ := s.ListTopics(ctx, domain.StatusHarvested)
	if len(active) != 1 || active[0].ID != a.ID {
		t.Fatalf("active = %+v", active)
	}
	if len(harvested) != 1 || harvested[0].Title != "Renamed" {
		t.Fatalf("harvested = %+v", harvested)
	}
	all, _ := s.ListTopics(ctx, domain.StatusActive, domain.StatusHarvested)
	if len(all) != 2 || all[0].ID != a.ID {
		t.Fatalf("all = %d topics, want 2 ordered by creation", len(all))
	}
}

func TestGetAndUpdateMissingTopic(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	if _, err := s.GetTopic(ctx, domain.NewID()); err != domain.ErrNotFound {
		t.Errorf("GetTopic err = %v", err)
	}
	if err := s.UpdateTopic(ctx, sampleTopic(time.Now())); err != domain.ErrNotFound {
		t.Errorf("UpdateTopic err = %v", err)
	}
}

func TestCheckConstraintsRejectBadValues(t *testing.T) {
	s, _ := openTemp(t)
	tp := sampleTopic(time.Now())
	tp.Horizon = "tomorrow"
	if err := s.CreateTopic(context.Background(), tp); err == nil {
		t.Error("invalid horizon accepted")
	}
}

func TestEventsAndSettings(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	id := domain.NewID()
	now := time.Now()
	for i, kind := range []string{"planted", "hook.Stop"} {
		e := Event{TopicID: id, At: now.Add(time.Duration(i) * time.Second), Kind: kind, FromState: "running", ToState: "done_unread"}
		if i == 1 {
			e.Meta = map[string]string{"notification_type": "permission_prompt"}
		}
		if err := s.AppendEvent(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	evs, err := s.ListEvents(ctx, id, 10)
	if err != nil || len(evs) != 2 || evs[0].Kind != "hook.Stop" || evs[0].Meta["notification_type"] != "permission_prompt" {
		t.Fatalf("events = %+v, %v", evs, err)
	}

	type cfg struct{ Minutes int }
	var got cfg
	if ok, err := s.GetSetting(ctx, "x", &got); ok || err != nil {
		t.Fatalf("missing setting: ok=%v err=%v", ok, err)
	}
	if err := s.SetSetting(ctx, "x", cfg{30}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSetting(ctx, "x", cfg{45}); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.GetSetting(ctx, "x", &got); !ok || err != nil || got.Minutes != 45 {
		t.Fatalf("setting = %+v ok=%v err=%v", got, ok, err)
	}
}
