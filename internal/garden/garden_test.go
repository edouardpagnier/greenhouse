package garden

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/edouardpagnier/greenhouse/internal/clock"
	"github.com/edouardpagnier/greenhouse/internal/domain"
	"github.com/edouardpagnier/greenhouse/internal/paths"
	"github.com/edouardpagnier/greenhouse/internal/store"
)

type countingPub struct{ n int }

func (c *countingPub) TopicsChanged() { c.n++ }

var t0 = time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)

func newGarden(t *testing.T) (*Garden, *clock.Fake, *countingPub, paths.Paths) {
	t.Helper()
	p := paths.Paths{Root: t.TempDir()}
	if err := p.EnsureBase(); err != nil {
		t.Fatal(err)
	}
	s, err := store.Open(context.Background(), p.Database())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	c := clock.NewFake(t0)
	pub := &countingPub{}
	return New(s, c, p, pub, nil), c, pub, p
}

func ptr[T any](v T) *T { return &v }

func TestPlantDefaultsToToday(t *testing.T) {
	g, _, pub, _ := newGarden(t)
	ctx := context.Background()
	tp, err := g.Plant(ctx, "  Call the bank ", "")
	if err != nil {
		t.Fatal(err)
	}
	if tp.Title != "Call the bank" || tp.Horizon != domain.HorizonToday || tp.Status != domain.StatusActive ||
		tp.ClaudeState != domain.ClaudeNone || !tp.CreatedAt.Equal(t0) || !tp.LastUserActivityAt.Equal(t0) {
		t.Fatalf("unexpected topic %+v", tp)
	}
	if pub.n != 1 {
		t.Errorf("publisher called %d times", pub.n)
	}
	if _, err := g.Plant(ctx, " ", ""); err == nil {
		t.Error("empty title planted")
	}
	if _, err := g.Plant(ctx, "x", "tomorrow"); err == nil {
		t.Error("invalid horizon planted")
	}
}

func TestUpdateTendsAndValidates(t *testing.T) {
	g, c, _, _ := newGarden(t)
	ctx := context.Background()
	tp, _ := g.Plant(ctx, "Write the RFC", domain.HorizonWeek)
	c.Advance(3 * time.Hour)

	up, err := g.Update(ctx, tp.ID, Patch{
		Title: ptr("Write the RFC v2"), Notes: ptr("draft"),
		DueDate: ptr("2026-12-20"), StaleAfterMinutes: ptr(60),
	})
	if err != nil {
		t.Fatal(err)
	}
	if up.Title != "Write the RFC v2" || up.Notes != "draft" || up.Horizon != domain.HorizonWeek ||
		*up.DueDate != "2026-12-20" || *up.StaleAfterMinutes != 60 {
		t.Fatalf("patch not applied: %+v", up)
	}
	if !up.LastUserActivityAt.Equal(t0.Add(3 * time.Hour)) {
		t.Error("editing did not tend the topic")
	}
	if !up.CreatedAt.Equal(t0) {
		t.Error("created_at changed")
	}

	cleared, err := g.Update(ctx, tp.ID, Patch{DueDate: ptr(""), StaleAfterMinutes: ptr(0)})
	if err != nil || cleared.DueDate != nil || cleared.StaleAfterMinutes != nil {
		t.Fatalf("clear failed: %+v %v", cleared, err)
	}

	for _, bad := range []Patch{{Title: ptr("")}, {DueDate: ptr("soon")}} {
		if _, err := g.Update(ctx, tp.ID, bad); err == nil {
			t.Errorf("bad patch %+v accepted", bad)
		}
	}
	if _, err := g.Update(ctx, domain.NewID(), Patch{}); err != domain.ErrNotFound {
		t.Errorf("missing topic: err = %v", err)
	}
}

func TestChangingFolderResetsSession(t *testing.T) {
	g, _, _, _ := newGarden(t)
	ctx := context.Background()
	tp, _ := g.Plant(ctx, "Topic", "")
	if _, err := g.Session(ctx, tp.ID); err != nil {
		t.Fatal(err)
	}
	g.Update(ctx, tp.ID, Patch{Folder: ptr("")}) // nil -> nil
	if all, _ := g.Sessions(ctx, tp.ID); len(all) != 1 {
		t.Fatal("unchanged folder reset the session")
	}
	g.ClaudeInput(ctx, tp.ID, domain.InputPrompt, false)
	moved, _ := g.Update(ctx, tp.ID, Patch{Folder: ptr("/tmp/proj")})
	if all, _ := g.Sessions(ctx, tp.ID); len(all) != 0 || *moved.Folder != "/tmp/proj" || moved.ClaudeState != domain.ClaudeNone {
		t.Fatalf("folder change did not reset sessions: %+v %v", moved, all)
	}
}

func TestPlanNext(t *testing.T) {
	g, c, _, _ := newGarden(t) // a Wednesday
	ctx := context.Background()
	tp, _ := g.Plant(ctx, "Write the RFC", "")
	if tp.NextDate == nil || *tp.NextDate != "2026-12-09" {
		t.Fatalf("%+v", tp)
	}
	c.Advance(time.Hour)
	up, err := g.Update(ctx, tp.ID, Patch{DueDate: ptr("2026-12-19")})
	if err != nil || up.PlannedAt != nil {
		t.Fatalf("%+v %v", up, err)
	}
	if day, err := g.SuggestFirst(ctx, tp.ID); err != nil || day != "2026-12-14" {
		t.Error("first look", day, err)
	}
	done, err := g.DoneForToday(ctx, tp.ID)
	if err != nil || *done.NextDate != "2026-12-14" || !done.Resting(c.Now()) || !done.LastUserActivityAt.Equal(c.Now()) {
		t.Fatalf("%+v %v", done, err)
	}
	hs, _ := g.Greenhouses(ctx)
	s := domain.Schedule{Days: []time.Weekday{time.Saturday}, QuietFrom: "22:00", QuietTo: "08:00"}
	if err := g.EditGreenhouse(ctx, hs[0].ID, "Home", hs[0].Color, &s); err != nil {
		t.Fatal(err)
	}
	g.PlanNext(ctx, tp.ID, "today")
	if done, _ = g.DoneForToday(ctx, tp.ID); *done.NextDate != "2026-12-19" {
		t.Error("the greenhouse's own days", *done.NextDate)
	}
	if back, err := g.PlanNext(ctx, tp.ID, "week"); err != nil || back.NextDate != nil || back.Horizon != domain.HorizonWeek {
		t.Errorf("%+v %v", back, err)
	}
	if _, err := g.PlanNext(ctx, tp.ID, "soon"); err == nil {
		t.Error("invalid day accepted")
	}
	g.Harvest(ctx, tp.ID)
	if _, err := g.DoneForToday(ctx, tp.ID); err == nil {
		t.Error("harvested topic planned")
	}
}

func TestTendAndSnooze(t *testing.T) {
	g, c, _, _ := newGarden(t)
	ctx := context.Background()
	tp, _ := g.Plant(ctx, "Topic", "")
	c.Advance(time.Hour)
	tended, _ := g.Tend(ctx, tp.ID)
	if !tended.LastUserActivityAt.Equal(t0.Add(time.Hour)) {
		t.Error("Tend did not update activity")
	}
	until := c.Now().Add(30 * time.Minute)
	sn, _ := g.Snooze(ctx, tp.ID, until)
	if sn.DormantUntil == nil || !sn.DormantUntil.Equal(until) || !sn.IsDormant(c.Now()) {
		t.Fatal("snooze not applied")
	}
	c.Advance(10 * time.Minute)
	woke, _ := g.Snooze(ctx, tp.ID, time.Time{})
	if !woke.LastUserActivityAt.Equal(c.Now()) {
		t.Error("waking a topic did not tend it")
	}
	if woke.DormantUntil != nil {
		t.Fatal("zero time did not wake the topic")
	}
	past, _ := g.Snooze(ctx, tp.ID, c.Now().Add(-time.Minute))
	if past.DormantUntil != nil {
		t.Fatal("snooze in the past should wake")
	}
}

func TestHarvestReplantPurge(t *testing.T) {
	g, c, _, p := newGarden(t)
	ctx := context.Background()
	a, _ := g.Plant(ctx, "A", "")
	b, _ := g.Plant(ctx, "B", "")

	dir, err := g.WorkDir(a)
	if err != nil {
		t.Fatal(err)
	}
	want, _ := p.ScratchDir(a.ID)
	if dir != want {
		t.Fatalf("WorkDir = %q, want scratch %q", dir, want)
	}
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := g.Purge(ctx, a.ID); err == nil {
		t.Fatal("purged an active topic")
	}
	c.Advance(time.Minute)
	if _, err := g.Harvest(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	c.Advance(time.Minute)
	if _, err := g.Harvest(ctx, b.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := g.Harvest(ctx, a.ID); err == nil {
		t.Error("harvested twice")
	}
	if _, err := g.Update(ctx, a.ID, Patch{Notes: ptr("x")}); err == nil {
		t.Error("edited a harvested topic")
	}

	herb, _ := g.Herbarium(ctx)
	if len(herb) != 2 || herb[0].ID != b.ID {
		t.Fatalf("herbarium order wrong: %v", herb)
	}
	active, _ := g.Active(ctx)
	if len(active) != 0 {
		t.Fatalf("active = %d", len(active))
	}

	re, err := g.Replant(ctx, b.ID)
	if err != nil || re.Status != domain.StatusActive || re.HarvestedAt != nil {
		t.Fatalf("replant: %+v %v", re, err)
	}

	if err := g.Purge(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Error("scratch folder not deleted on purge")
	}
	got, _ := g.Get(ctx, a.ID)
	if got.Status != domain.StatusPurged {
		t.Errorf("status = %s", got.Status)
	}
	herb, _ = g.Herbarium(ctx)
	if len(herb) != 0 {
		t.Errorf("purged topic still in herbarium")
	}
}

func TestPurgeNeverTouchesChosenFolder(t *testing.T) {
	g, _, _, _ := newGarden(t)
	ctx := context.Background()
	project := t.TempDir()
	marker := filepath.Join(project, "keep.txt")
	if err := os.WriteFile(marker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	tp, _ := g.Plant(ctx, "Project topic", "")
	if _, err := g.Update(ctx, tp.ID, Patch{Folder: &project}); err != nil {
		t.Fatal(err)
	}
	g.Harvest(ctx, tp.ID)
	if err := g.Purge(ctx, tp.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatal("user folder was touched by purge")
	}
}

func TestSessions(t *testing.T) {
	g, c, _, _ := newGarden(t)
	ctx := context.Background()
	tp, _ := g.Plant(ctx, "Topic", "")
	if _, err := g.Session(ctx, domain.NewID()); err == nil {
		t.Fatal("session of nothing")
	}
	// A second session comes after the first, even one never started.
	second, err := g.AddSession(ctx, tp.ID)
	if err != nil || second.TopicID != tp.ID || second.ID == tp.ID {
		t.Fatal(second, err)
	}
	first, err := g.Session(ctx, tp.ID)
	if err != nil || !domain.IsID(first.ClaudeSessionID) {
		t.Fatal(first, err)
	}
	if again, _ := g.Session(ctx, tp.ID); again.ClaudeSessionID != first.ClaudeSessionID {
		t.Fatal("session id changed")
	}
	if all, _ := g.Sessions(ctx, tp.ID); len(all) != 2 || all[0].ID != tp.ID || all[1].ID != second.ID {
		t.Fatal(all)
	}
	renewed, _ := g.RenewSession(ctx, second.ID)
	if renewed.ClaudeSessionID == second.ClaudeSessionID {
		t.Fatal("not renewed")
	}
	// The topic shows the most pressing state of its sessions.
	c.Advance(time.Minute)
	g.ClaudeInput(ctx, tp.ID, domain.InputPrompt, false)
	g.ClaudeInput(ctx, second.ID, domain.InputNeedsAnswer, false)
	if got, _ := g.Get(ctx, tp.ID); got.ClaudeState != domain.ClaudeWaitingInput {
		t.Fatal(got.ClaudeState)
	}
	if err := g.CloseSession(ctx, second.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := g.Get(ctx, tp.ID); got.ClaudeState != domain.ClaudeRunning {
		t.Fatal(got.ClaudeState)
	}
	for i := 1; i < MaxSessions; i++ {
		if _, err := g.AddSession(ctx, tp.ID); err != nil {
			t.Fatal(i, err)
		}
	}
	if _, err := g.AddSession(ctx, tp.ID); err != ErrTooManySessions {
		t.Fatal(err)
	}
	if _, err := g.Harvest(ctx, tp.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := g.Session(ctx, tp.ID); err == nil {
		t.Fatal("session for a harvested topic")
	}
	if all, _ := g.Sessions(ctx, tp.ID); all[0].ClaudeState != domain.ClaudeNone {
		t.Fatal("harvested topic still running")
	}
}

func TestClaudeInputRecordsTransitions(t *testing.T) {
	g, c, pub, _ := newGarden(t)
	ctx := context.Background()
	tp, _ := g.Plant(ctx, "Topic", "")
	g.Session(ctx, tp.ID)
	c.Advance(time.Minute)
	if st, err := g.ClaudeInput(ctx, tp.ID, domain.InputPrompt, false); err != nil || st != domain.ClaudeRunning {
		t.Fatalf("%s %v", st, err)
	}
	if bud, _ := g.HasBud(ctx); bud {
		t.Error("bud while running")
	}
	c.Advance(time.Minute)
	g.ClaudeInput(ctx, tp.ID, domain.InputStop, false)
	got, _ := g.Get(ctx, tp.ID)
	if got.ClaudeState != domain.ClaudeDoneUnread || !got.LastClaudeEventAt.Equal(t0.Add(2*time.Minute)) {
		t.Fatalf("%+v", got)
	}
	if !got.LastUserActivityAt.Equal(t0) {
		t.Error("Claude's activity tended the topic")
	}
	if bud, _ := g.HasBud(ctx); !bud {
		t.Error("no bud after Claude finished")
	}

	// No transition: nothing written, nobody told.
	n := pub.n
	g.ClaudeInput(ctx, tp.ID, domain.InputTyping, false)
	if pub.n != n {
		t.Error("published without a transition")
	}

	c.Advance(time.Minute)
	g.ClaudeInput(ctx, tp.ID, domain.InputFocus, true)
	got, _ = g.Get(ctx, tp.ID)
	if got.ClaudeState != domain.ClaudeIdle || !got.LastClaudeEventAt.Equal(t0.Add(2*time.Minute)) {
		t.Fatalf("after focus: %+v", got)
	}

	evs, _ := g.store.ListEvents(ctx, tp.ID, 10)
	if len(evs) != 4 { // planted + 3 transitions
		t.Fatalf("%d events", len(evs))
	}
	if e := evs[1]; e.Kind != "claude_state" || e.FromState != "running" || e.ToState != "done_unread" ||
		len(e.Meta) != 2 || e.Meta["input"] != "stop" || e.Meta["session"] != tp.ID || !e.At.Equal(t0.Add(2*time.Minute)) {
		t.Errorf("event %+v", e)
	}
}

func TestClaudeStateOfEndedSessions(t *testing.T) {
	g, _, _, _ := newGarden(t)
	ctx := context.Background()
	a, _ := g.Plant(ctx, "A", "")
	b, _ := g.Plant(ctx, "B", "")
	g.Session(ctx, a.ID)
	g.Session(ctx, b.ID)
	g.ClaudeInput(ctx, a.ID, domain.InputNeedsAnswer, false)
	g.ClaudeInput(ctx, b.ID, domain.InputPrompt, false)

	// A late event must not give a harvested topic a bud.
	g.Harvest(ctx, b.ID)
	g.ClaudeInput(ctx, b.ID, domain.InputStop, false)
	if got, _ := g.Get(ctx, b.ID); got.ClaudeState != domain.ClaudeNone {
		t.Errorf("harvested topic is %s", got.ClaudeState)
	}

	if err := g.ResetClaudeStates(ctx); err != nil {
		t.Fatal(err)
	}
	if got, _ := g.Get(ctx, a.ID); got.ClaudeState != domain.ClaudeNone {
		t.Errorf("after reset: %s", got.ClaudeState)
	}
}

func TestPrefs(t *testing.T) {
	g, _, pub, _ := newGarden(t)
	ctx := context.Background()
	p := g.Prefs(ctx)
	if !p.Reminders || p.Shortcut == "" {
		t.Fatalf("defaults: %+v", p)
	}
	p.Reminders = false
	p.Shortcut = "" // turned off, not "use the default"
	p.WiltAfterMinutes[domain.HorizonToday] = 30
	n := pub.n
	if err := g.SavePrefs(ctx, p); err != nil || pub.n != n+1 {
		t.Fatalf("%v, published %d times", err, pub.n-n)
	}
	got := g.Prefs(ctx)
	if got.Reminders || got.Shortcut != "" || got.Delays()[domain.HorizonToday] != 30*time.Minute {
		t.Fatalf("%+v", got)
	}
	p.DoneAfterMinutes = 0
	if err := g.SavePrefs(ctx, p); err == nil {
		t.Fatal("invalid preferences saved")
	}
	// Unreadable ones do not turn on what sends something.
	g.store.SetSetting(ctx, "prefs", "damaged")
	if got := g.Prefs(ctx); got.Minutes || got.Briefing || !got.Reminders {
		t.Fatalf("%+v", got)
	}
	// Preferences saved by an older version lack the newer ones.
	g.store.SetSetting(ctx, "prefs", map[string]any{"doneAfterMinutes": 25})
	if got := g.Prefs(ctx); got.DoneAfterMinutes != 25 || !got.Reminders || got.Shortcut == "" {
		t.Fatalf("%+v", got)
	}
}
