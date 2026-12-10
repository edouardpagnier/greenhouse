package review

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/edouardpagnier/greenhouse/internal/clock"
	"github.com/edouardpagnier/greenhouse/internal/domain"
	"github.com/edouardpagnier/greenhouse/internal/garden"
	"github.com/edouardpagnier/greenhouse/internal/paths"
	"github.com/edouardpagnier/greenhouse/internal/plant"
	"github.com/edouardpagnier/greenhouse/internal/store"
)

// Thursday morning.
var now = time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)

func TestReasons(t *testing.T) {
	at := func(d time.Duration) *time.Time { v := now.Add(d); return &v }
	day := func(s string) *string { return &s }
	evening := now.Add(-13 * time.Hour)
	for name, c := range map[string]struct {
		topic domain.Topic
		want  []Reason
	}{
		"planned yesterday":   {domain.Topic{Horizon: domain.HorizonToday, LastUserActivityAt: evening}, []Reason{Planned}},
		"tended this morning": {domain.Topic{Horizon: domain.HorizonToday, LastUserActivityAt: now.Add(-time.Hour)}, nil},
		"fresh":               {domain.Topic{Horizon: domain.HorizonWeek, LastUserActivityAt: evening}, nil},
		"wilting":             {domain.Topic{Horizon: domain.HorizonWeek, LastUserActivityAt: now.Add(-50 * time.Hour)}, []Reason{Wilting}},
		"silenced":            {domain.Topic{Horizon: domain.HorizonToday, LastUserActivityAt: evening, DormantUntil: at(time.Hour)}, nil},
		"planned for later":   {domain.Topic{Horizon: domain.HorizonToday, LastUserActivityAt: evening, NextDate: day("2026-12-11")}, nil},
		"its day has come":    {domain.Topic{Horizon: domain.HorizonToday, LastUserActivityAt: evening, NextDate: day("2026-12-10")}, []Reason{Planned}},
		"overdue and read":    {domain.Topic{Horizon: domain.HorizonWeek, LastUserActivityAt: evening, DueDate: day("2026-12-09"), MinutesUnread: true}, []Reason{Minutes, Overdue}},
		"due in two days":     {domain.Topic{Horizon: domain.HorizonMonth, LastUserActivityAt: evening, DueDate: day("2026-12-12")}, []Reason{DueSoon}},
		"due later":           {domain.Topic{Horizon: domain.HorizonMonth, LastUserActivityAt: evening, DueDate: day("2026-12-13")}, nil},
		"claude waits":        {domain.Topic{Horizon: domain.HorizonMonth, LastUserActivityAt: evening, ClaudeState: domain.ClaudeWaitingInput}, []Reason{Waiting}},
	} {
		c.topic.Status = domain.StatusActive
		if got := reasons(c.topic, now, plant.DefaultDelays); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
		c.topic.Status = domain.StatusHarvested
		if reasons(c.topic, now, plant.DefaultDelays) != nil {
			t.Errorf("%s: harvested", name)
		}
	}
}

func TestOncePerDay(t *testing.T) {
	ctx := context.Background()
	p := paths.Paths{Root: t.TempDir()}
	if err := p.EnsureBase(); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(ctx, p.Database())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	c := clock.NewFake(now)
	g := garden.New(st, c, p, garden.NopPublisher{}, nil)
	s := &Service{Garden: g, Store: st}
	due := func() bool {
		t.Helper()
		ok, err := s.Due(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}
	if due() {
		t.Error("nothing to review")
	}
	hs, _ := g.Greenhouses(ctx)
	if _, err := g.PlantIn(ctx, hs[0].ID, "Call the bank", ""); err != nil {
		t.Fatal(err)
	}
	c.Set(now.Add(9 * time.Hour))
	if due() {
		t.Error("the day started without a review")
	}
	c.Set(time.Date(2026, 12, 11, 2, 0, 0, 0, time.UTC))
	if due() {
		t.Error("in the middle of the night")
	}
	c.Set(now.AddDate(0, 0, 1)) // Friday
	if !due() || !due() {
		t.Error("not shown yet")
	}
	if err := s.Seen(ctx); err != nil || due() {
		t.Error("twice the same day", err)
	}
	// A greenhouse that only works on Fridays.
	if err := g.EditGreenhouse(ctx, hs[0].ID, "Work", hs[0].Color, &domain.Schedule{Reminders: true, Days: []time.Weekday{time.Friday}, QuietFrom: "22:00", QuietTo: "08:00"}); err != nil {
		t.Fatal(err)
	}
	c.Set(now.AddDate(0, 0, 2))
	if items, _ := s.Items(ctx); len(items) != 0 || due() {
		t.Error("day off", items)
	}
	c.Set(now.AddDate(0, 0, 8))
	if items, _ := s.Items(ctx); len(items) != 1 || !due() {
		t.Error("next Friday", items)
	}
	prefs := g.Prefs(ctx)
	prefs.Review = false
	if err := g.SavePrefs(ctx, prefs); err != nil || due() {
		t.Error("turned off", err)
	}
}
