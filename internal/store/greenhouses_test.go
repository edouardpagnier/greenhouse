package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/edouardpagnier/greenhouse/internal/domain"
)

// A database of the first version keeps its topics, all in one greenhouse.
func TestMigrationToGreenhouses(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "v1.db")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	ms, err := loadMigrations()
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		ms[0].sql,
		`CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY, name TEXT NOT NULL, applied_at INTEGER NOT NULL)`,
		`INSERT INTO schema_migrations VALUES (1, '0001_init.sql', 1)`,
		`INSERT INTO topics (id, title, notes, horizon, last_user_activity_at, status, created_at, updated_at) VALUES
			('a', 'Growing', 'my notes', 'week', 5, 'active', 1, 2), ('b', 'Done', '', 'today', 5, 'harvested', 1, 2)`,
	} {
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
	hs, err := s.ListGreenhouses(ctx)
	if err != nil || len(hs) != 1 || !domain.IsID(hs[0].ID) {
		t.Fatalf("%+v %v", hs, err)
	}
	ts, err := s.ListTopics(ctx, domain.StatusActive, domain.StatusHarvested)
	if err != nil || len(ts) != 2 {
		t.Fatalf("%+v %v", ts, err)
	}
	for _, tp := range ts {
		if tp.GreenhouseID != hs[0].ID {
			t.Errorf("%s is in %q", tp.Title, tp.GreenhouseID)
		}
	}
	if ts[0].Notes != "my notes" || ts[0].Horizon != domain.HorizonWeek {
		t.Errorf("%+v", ts[0])
	}
}

// Snoozed topics come back on the day they were to wake up.
func TestMigrationOfSnoozedTopics(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "v6.db")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	ms, err := loadMigrations()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY, name TEXT NOT NULL, applied_at INTEGER NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	for _, m := range ms[:6] {
		if _, err := db.Exec(m.sql); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO schema_migrations VALUES (?, ?, 1)`, m.version, m.name); err != nil {
			t.Fatal(err)
		}
	}
	wake := time.Now().AddDate(0, 0, 3)
	if _, err := db.Exec(`INSERT INTO topics (id, title, notes, horizon, last_user_activity_at, status, created_at, updated_at, dormant_until) VALUES
		('a', 'Snoozed', 'kept', 'month', 5, 'active', 1, 2, ?), ('b', 'Awake', '', 'week', 5, 'active', 2, 2, 1000), ('c', 'Never', '', 'someday', 5, 'active', 3, 2, NULL)`, wake.UnixMilli()); err != nil {
		t.Fatal(err)
	}
	db.Close()

	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	a, _ := s.GetTopic(ctx, "a")
	if a.NextDate == nil || *a.NextDate != wake.Format(domain.DateLayout) || a.Notes != "kept" || a.PlannedAt == nil || !a.Resting(time.Now()) {
		t.Errorf("%+v", a)
	}
	for id, h := range map[string]domain.Horizon{"b": domain.HorizonWeek, "c": domain.HorizonSomeday} {
		if tp, err := s.GetTopic(ctx, id); err != nil || tp.NextDate != nil || tp.Horizon != h {
			t.Errorf("%s: %+v %v", id, tp, err)
		}
	}
}

func TestGreenhouses(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	now := time.UnixMilli(1_000)
	h := domain.Greenhouse{ID: domain.NewID(), Name: "Work", Color: "frost", CreatedAt: now, UpdatedAt: now, Schedule: &domain.Schedule{
		Reminders: true, Days: []time.Weekday{1, 5}, QuietHours: true, QuietFrom: "18:00", QuietTo: "09:00",
	}}
	if err := s.SaveGreenhouse(ctx, h); err != nil {
		t.Fatal(err)
	}
	hs, _ := s.ListGreenhouses(ctx)
	if len(hs) != 2 || !reflect.DeepEqual(hs[1], h) {
		t.Fatalf("%+v", hs)
	}
	first := hs[0].ID
	if err := s.OrderGreenhouses(ctx, []string{h.ID, first}); err != nil {
		t.Fatal(err)
	}
	h.Name, h.Schedule = "Office", nil
	if err := s.SaveGreenhouse(ctx, h); err != nil { // keeps its position
		t.Fatal(err)
	}
	if hs, _ = s.ListGreenhouses(ctx); hs[0].Name != "Office" || hs[0].Schedule != nil {
		t.Fatalf("%+v", hs)
	}

	tp := sampleTopic(now)
	tp.GreenhouseID = h.ID
	if err := s.CreateTopic(ctx, tp); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteGreenhouse(ctx, h.ID, "missing"); err == nil {
		t.Fatal("topics moved nowhere")
	}
	if got, _ := s.GetTopic(ctx, tp.ID); got.GreenhouseID != h.ID {
		t.Fatal("a failed deletion must change nothing")
	}
	if err := s.DeleteGreenhouse(ctx, h.ID, first); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.GetTopic(ctx, tp.ID); got.GreenhouseID != first {
		t.Fatalf("topic in %q", got.GreenhouseID)
	}
}
