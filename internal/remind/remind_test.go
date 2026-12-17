package remind

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/edouardpagnier/greenhouse/internal/clock"
	"github.com/edouardpagnier/greenhouse/internal/domain"
	"github.com/edouardpagnier/greenhouse/internal/garden"
	"github.com/edouardpagnier/greenhouse/internal/paths"
	"github.com/edouardpagnier/greenhouse/internal/store"
)

var t0 = time.Date(2026, 12, 9, 9, 0, 0, 0, time.Local)

type fakeNotifier struct {
	sent []Message
	err  error
}

func (f *fakeNotifier) Send(m Message) error {
	if f.err == nil {
		f.sent = append(f.sent, m)
	}
	return f.err
}

type fixture struct {
	t          *testing.T
	g          *garden.Garden
	clk        *clock.Fake
	n          *fakeNotifier
	s          *Scheduler
	foreground string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	p := paths.Paths{Root: t.TempDir()}
	if err := p.EnsureBase(); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(context.Background(), p.Database())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	f := &fixture{t: t, clk: clock.NewFake(t0), n: &fakeNotifier{}}
	f.g = garden.New(st, f.clk, p, nil, nil)
	f.s = &Scheduler{Garden: f.g, Notifier: f.n, Foreground: func() string { return f.foreground }}
	return f
}

func (f *fixture) plant(title string, h domain.Horizon, due string) string {
	f.t.Helper()
	tp, err := f.g.Plant(context.Background(), title, h)
	if err == nil && due != "" {
		_, err = f.g.Update(context.Background(), tp.ID, garden.Patch{DueDate: &due})
	}
	if err != nil {
		f.t.Fatal(err)
	}
	return tp.ID
}

func (f *fixture) claude(id string, in domain.ClaudeInput) {
	f.g.Session(context.Background(), id) // the topic's first session
	f.g.ClaudeInput(context.Background(), id, in, false)
}

// after moves the clock, ticks, and returns what was sent.
func (f *fixture) after(d time.Duration) []Message {
	f.t.Helper()
	f.clk.Advance(d)
	f.n.sent = nil
	if err := f.s.Tick(context.Background()); err != nil && err != f.n.err {
		f.t.Fatal(err)
	}
	return f.n.sent
}

func (f *fixture) expect(d time.Duration, want int, what string) []Message {
	f.t.Helper()
	got := f.after(d)
	if len(got) != want {
		f.t.Fatalf("%s: sent %+v, want %d", what, got, want)
	}
	return got
}

func TestWaitingIsToldOnce(t *testing.T) {
	f := newFixture(t)
	id := f.plant("DNS", domain.HorizonWeek, "")
	f.claude(id, domain.InputNeedsAnswer)
	m := f.expect(time.Minute, 1, "waiting")[0]
	if m.ID != "topic-"+id || m.Title != "DNS" || !strings.Contains(m.Body, "waiting") || m.TopicIDs[0] != id {
		t.Errorf("%+v", m)
	}
	f.expect(time.Minute, 0, "same state")
	f.claude(id, domain.InputTyping)
	f.expect(time.Minute, 0, "running")
	f.claude(id, domain.InputNeedsAnswer)
	f.expect(time.Minute, 1, "another question")
}

func TestDoneOnlyWhenUnseenForAWhile(t *testing.T) {
	f := newFixture(t)
	id := f.plant("DNS", domain.HorizonWeek, "")
	f.claude(id, domain.InputStop)
	f.expect(9*time.Minute, 0, "just finished")
	f.expect(time.Minute, 1, "unseen for 10 minutes")
	f.expect(time.Hour, 0, "already told")
}

func TestWiltingOnlyWhenUrgent(t *testing.T) {
	for _, c := range []struct {
		name    string
		horizon domain.Horizon
		due     string
		aside   time.Duration
		want    string // part of the body, "" for no reminder
	}{
		{"today, fresh", domain.HorizonToday, "", time.Hour, ""},
		{"today", domain.HorizonToday, "", 2 * time.Hour, "attention"},
		{"week", domain.HorizonWeek, "", 50 * time.Hour, ""},
		{"week, due later", domain.HorizonWeek, "2026-12-20", 50 * time.Hour, ""},
		{"week, due soon", domain.HorizonWeek, "2026-12-13", 50 * time.Hour, "due 13 Dec"},
		{"week, due today", domain.HorizonWeek, "2026-12-11", 50 * time.Hour, "due today"},
		{"week, overdue", domain.HorizonWeek, "2026-12-10", 50 * time.Hour, "was due 10 Dec"},
		{"overdue but tended", domain.HorizonWeek, "2026-12-08", time.Hour, ""},
	} {
		f := newFixture(t)
		f.plant("T", c.horizon, c.due)
		got := f.after(c.aside)
		if (c.want == "") != (len(got) == 0) || len(got) == 1 && !strings.Contains(got[0].Body, c.want) {
			t.Errorf("%s: %+v", c.name, got)
		}
	}
}

func TestWiltingIsToldAgainOnlyWhenThingsChange(t *testing.T) {
	f := newFixture(t)
	id := f.plant("T", domain.HorizonWeek, "2026-12-12")
	f.expect(25*time.Hour, 1, "due in two days")
	f.expect(time.Hour, 0, "unchanged")
	f.expect(48*time.Hour, 1, "due today")
	f.expect(24*time.Hour, 1, "overdue")
	f.expect(24*time.Hour, 0, "still overdue")
	f.g.Tend(context.Background(), id)
	f.expect(time.Hour, 0, "tended")
	f.expect(24*time.Hour, 1, "left aside again")
}

func TestClaudeWorkingIsNotWilting(t *testing.T) {
	f := newFixture(t)
	f.claude(f.plant("T", domain.HorizonToday, ""), domain.InputPrompt)
	f.expect(3*time.Hour, 0, "running")
}

func TestGrouping(t *testing.T) {
	f := newFixture(t)
	f.plant("Wilting", domain.HorizonToday, "")
	f.plant("Other", domain.HorizonToday, "")
	f.plant("Third", domain.HorizonToday, "")
	f.clk.Advance(2 * time.Hour)
	waiting := f.plant("Waiting", domain.HorizonWeek, "")
	f.claude(waiting, domain.InputNeedsAnswer)
	m := f.expect(0, 1, "four at once")[0]
	if m.Title != "4 plants need you" || len(m.TopicIDs) != 4 || m.TopicIDs[0] != waiting ||
		!strings.HasPrefix(m.Body, "Waiting, ") || !strings.HasSuffix(m.Body, ", 1 more") {
		t.Errorf("%+v", m)
	}
	f.expect(time.Minute, 0, "already told")
}

func TestFocusMode(t *testing.T) {
	f := newFixture(t)
	busy := f.plant("Busy", domain.HorizonToday, "")
	f.plant("Wilting", domain.HorizonToday, "")
	asks := f.plant("Asks", domain.HorizonWeek, "")
	f.foreground = busy
	f.expect(3*time.Hour, 0, "wilting while busy")
	f.claude(asks, domain.InputNeedsAnswer)
	f.claude(busy, domain.InputNeedsAnswer)
	if m := f.expect(time.Minute, 1, "Claude waiting elsewhere")[0]; m.TopicIDs[0] != asks {
		t.Errorf("%+v", m)
	}
	f.foreground = ""
	f.expect(time.Minute, 1, "no longer busy")
}

func TestSnoozeSilencesThenTellsAgain(t *testing.T) {
	f := newFixture(t)
	id := f.plant("T", domain.HorizonToday, "")
	f.claude(id, domain.InputNeedsAnswer)
	f.expect(time.Minute, 1, "waiting")
	until, ok := SnoozeUntil(SnoozeHour, f.clk.Now())
	if !ok {
		t.Fatal("unknown choice")
	}
	f.g.Snooze(context.Background(), id, until)
	f.expect(59*time.Minute, 0, "snoozed")
	f.expect(time.Minute, 1, "woke up, still waiting")
	f.expect(time.Minute, 0, "told again once")
}

func TestPlannedTopicsAreSilentUntilTheirDay(t *testing.T) {
	f := newFixture(t) // 9:00
	ctx := context.Background()
	id := f.plant("T", domain.HorizonToday, "")
	f.claude(id, domain.InputNeedsAnswer)
	f.expect(time.Minute, 1, "waiting")
	f.g.PlanNext(ctx, id, "tomorrow")
	f.expect(12*time.Hour, 0, "the user knows")
	f.expect(11*time.Hour+58*time.Minute, 0, "8:59 the next day")
	f.expect(time.Minute, 1, "9:00, still waiting")

	f.g.PlanNext(ctx, id, "2026-12-20")
	f.claude(id, domain.InputTyping)
	f.expect(time.Minute, 0, "Claude works")
	f.claude(id, domain.InputNeedsAnswer)
	f.expect(time.Minute, 1, "a new question")

	late := f.plant("Late", domain.HorizonToday, "2026-12-16")
	f.g.PlanNext(ctx, late, "2026-12-30")
	f.g.PlanNext(ctx, id, "2026-12-30")
	f.clk.Set(time.Date(2026, 12, 13, 12, 0, 0, 0, time.Local))
	f.expect(0, 0, "three days before")
	if m := f.expect(24*time.Hour, 1, "two days before")[0]; !strings.Contains(m.Body, "due 16 Dec") {
		t.Errorf("%+v", m)
	}
}

func TestQuietHoursPostpone(t *testing.T) {
	f := newFixture(t)
	f.clk.Set(time.Date(2026, 12, 9, 21, 30, 0, 0, time.Local))
	f.claude(f.plant("T", domain.HorizonToday, ""), domain.InputNeedsAnswer)
	f.expect(time.Hour, 0, "22:30")
	f.expect(9*time.Hour, 0, "07:30")
	f.expect(30*time.Minute, 1, "08:00")
}

func TestNotShownIsNotMarked(t *testing.T) {
	f := newFixture(t)
	f.claude(f.plant("T", domain.HorizonWeek, ""), domain.InputNeedsAnswer)
	f.n.err = ErrUnavailable
	f.expect(time.Minute, 0, "notifications off")
	f.n.err = nil
	f.expect(time.Minute, 1, "notifications back on")
}

func TestSnoozeUntil(t *testing.T) {
	late := time.Date(2026, 12, 31, 23, 50, 0, 0, time.Local)
	if u, _ := SnoozeUntil(SnoozeHalfHour, late); !u.Equal(time.Date(2027, 1, 1, 0, 20, 0, 0, time.Local)) {
		t.Errorf("half an hour: %v", u)
	}
	if _, ok := SnoozeUntil("DEFAULT_ACTION", late); ok {
		t.Error("unknown choice accepted")
	}
}

func TestGreenhouseSchedule(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	work, _ := f.g.AddGreenhouse(ctx, "Work")
	weekdays := &domain.Schedule{
		Reminders: true, Days: []time.Weekday{1, 2, 3, 4, 5}, QuietHours: true, QuietFrom: "18:00", QuietTo: "09:00",
	}
	if err := f.g.EditGreenhouse(ctx, work.ID, "Work", work.Color, weekdays); err != nil {
		t.Fatal(err)
	}
	f.clk.Set(time.Date(2026, 12, 12, 10, 0, 0, 0, time.Local)) // Saturday
	home := f.plant("Home", domain.HorizonWeek, "")
	office, _ := f.g.PlantIn(ctx, work.ID, "Office", domain.HorizonWeek)
	f.claude(home, domain.InputNeedsAnswer)
	f.claude(office.ID, domain.InputNeedsAnswer)
	if got := f.expect(time.Minute, 1, "Saturday"); got[0].Title != "Home" {
		t.Errorf("%+v", got)
	}
	f.expect(24*time.Hour, 0, "Sunday")
	if got := f.expect(24*time.Hour, 1, "Monday"); got[0].Title != "Office" {
		t.Errorf("%+v", got)
	}

	// The switch of the app settings turns everything off.
	p := f.g.Prefs(ctx)
	p.Reminders = false
	f.g.SavePrefs(ctx, p)
	f.claude(office.ID, domain.InputPrompt)
	f.claude(office.ID, domain.InputNeedsAnswer)
	f.expect(time.Minute, 0, "reminders off")
}

func TestCuttingsMakeTheirTopicUrgent(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	id := f.plant("Taxes", domain.HorizonMonth, "")
	f.expect(50*time.Hour, 0, "a topic of the month") // Friday 11
	due := "2026-12-13"
	if _, err := f.g.AddCutting(ctx, id, "Call the bank", "", due); err != nil {
		t.Fatal(err)
	}
	got := f.expect(4*time.Hour, 1, "a cutting due soon")
	if got[0].Title != "Taxes" || got[0].Body != "“Call the bank” is due 13 Dec. This plant would enjoy a little attention." {
		t.Fatalf("%+v", got[0])
	}
	// A cutting for today, without due date.
	g := newFixture(t)
	other := g.plant("Report", domain.HorizonMonth, "")
	g.g.AddCutting(ctx, other, "Send the draft", "tomorrow", "")
	g.expect(2*time.Hour, 0, "before its day")
	got = g.expect(26*time.Hour, 1, "its day")
	if got[0].Body != "“Send the draft” is waiting to be done. This plant would enjoy a little attention." {
		t.Fatalf("%+v", got[0])
	}
}
