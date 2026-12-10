package domain

import (
	"testing"
	"time"
)

// Thursday morning.
var thursday = time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC)

func on(day string) time.Time {
	d, _ := time.Parse(DateLayout, day)
	return d.Add(10 * time.Hour)
}

func TestDayStartsAtFour(t *testing.T) {
	if d := Day(time.Date(2026, 12, 11, 3, 59, 0, 0, time.UTC)); d != "2026-12-10" {
		t.Error(d)
	}
	if d := Day(time.Date(2026, 12, 11, 4, 0, 0, 0, time.UTC)); d != "2026-12-11" {
		t.Error(d)
	}
}

func TestSuggestNext(t *testing.T) {
	for _, c := range []struct {
		name, today, due string
		first            bool
		want             string
	}{
		{"first look", "2026-12-10", "2027-01-10", true, "2026-12-15"},
		{"half of 26 days", "2026-12-15", "2027-01-10", false, "2026-12-28"},
		{"Sunday becomes Monday", "2026-12-28", "2027-01-10", false, "2027-01-04"},
		{"half of 6 days", "2027-01-04", "2027-01-10", false, "2027-01-07"},
		{"first look, close", "2026-12-10", "2026-12-14", true, "2026-12-14"},
		{"due tomorrow", "2026-12-10", "2026-12-11", false, "2026-12-11"},
		{"due on Sunday, from Friday", "2026-12-11", "2026-12-13", false, "2026-12-12"},
		{"due today", "2026-12-10", "2026-12-10", false, "2026-12-11"},
		{"overdue, on Friday", "2026-12-11", "2026-12-01", false, "2026-12-14"},
		{"no due date", "2026-12-10", "", false, "2026-12-17"},
	} {
		var due *string
		if c.due != "" {
			due = &c.due
		}
		if got := SuggestNext(due, on(c.today), Weekdays, c.first); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
	if got := SuggestNext(nil, thursday, []time.Weekday{time.Sunday}, false); got != "2026-12-20" {
		t.Error("the greenhouse's own days", got)
	}
	if got := SuggestNext(nil, thursday, nil, false); got != "2026-12-17" {
		t.Error("no days at all", got)
	}
}

func TestPlanNext(t *testing.T) {
	until := thursday.Add(time.Hour)
	for next, want := range map[string]struct {
		date    string
		horizon Horizon
		resting bool
	}{
		"today":      {"2026-12-10", HorizonToday, false},
		"tomorrow":   {"2026-12-11", HorizonWeek, true},
		"2026-12-16": {"2026-12-16", HorizonWeek, true},
		"2026-12-17": {"2026-12-17", HorizonMonth, true},
		"2027-03-01": {"2027-03-01", HorizonSomeday, true},
		"2026-12-01": {"2026-12-10", HorizonToday, false},
		"week":       {"", HorizonWeek, false},
		"someday":    {"", HorizonSomeday, false},
	} {
		tp := Topic{Horizon: HorizonMonth, DormantUntil: &until}
		if err := tp.PlanNext(next, thursday); err != nil {
			t.Fatal(err)
		}
		date := ""
		if tp.NextDate != nil {
			date = *tp.NextDate
		}
		if date != want.date || tp.HorizonAt(thursday) != want.horizon || tp.Resting(thursday) != want.resting || tp.DormantUntil != nil {
			t.Errorf("%s: %s %s %v", next, date, tp.HorizonAt(thursday), tp.Resting(thursday))
		}
		// Once the day has come, it is for today until the user decides.
		if date != "" && (tp.HorizonAt(on("2027-03-05")) != HorizonToday || tp.Resting(on("2027-03-05"))) {
			t.Errorf("%s: gone", next)
		}
	}
	tp := Topic{Horizon: HorizonWeek}
	for _, bad := range []string{"", "soon", "2026-13-01"} {
		if tp.PlanNext(bad, thursday) == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if tp.Horizon != HorizonWeek || tp.PlannedAt != nil {
		t.Errorf("%+v", tp)
	}
}

func TestWhatBringsATopicBack(t *testing.T) {
	due := "2026-12-18"
	tp := Topic{Horizon: HorizonToday, DueDate: &due}
	tp.PlanNext("2027-01-15", thursday)
	for day, back := range map[string]bool{"2026-12-15": false, "2026-12-16": true, "2026-12-20": true} {
		if tp.Resting(on(day)) == back || (tp.HorizonAt(on(day)) == HorizonToday) != back {
			t.Errorf("due date, on %s", day)
		}
	}
	tp.PlanNext("2027-01-15", on("2026-12-16")) // the user insists
	if !tp.Resting(on("2026-12-17")) || tp.Resting(on("2026-12-18")) {
		t.Error("back on the due date only")
	}
	tp.PlanNext("2027-01-15", on("2026-12-18"))
	if !tp.Resting(on("2026-12-19")) {
		t.Error("decided after the due date")
	}

	before, after := thursday.Add(-time.Hour), thursday.Add(time.Hour)
	tp = Topic{Horizon: HorizonToday, ClaudeState: ClaudeWaitingInput, LastClaudeEventAt: &before}
	tp.PlanNext("2026-12-14", thursday)
	if !tp.Resting(on("2026-12-11")) {
		t.Error("the user knew about the question")
	}
	tp.LastClaudeEventAt = &after
	if tp.Resting(after) || tp.HorizonAt(after) != HorizonToday {
		t.Error("new question")
	}
	tp.ClaudeState = ClaudeRunning
	if !tp.Resting(after) {
		t.Error("Claude works alone")
	}
	tp = Topic{Horizon: HorizonSomeday, MinutesUnread: true, PlannedAt: &thursday}
	if tp.HorizonAt(thursday) != HorizonSomeday || tp.HorizonAt(on("2026-12-11")) != HorizonToday {
		t.Error("minutes to read")
	}
}

func TestAfterTodayKeepsWhatTheUserChose(t *testing.T) {
	far, close := "2027-01-10", "2026-12-12"
	for _, c := range []struct {
		name, next string
		due        *string
		want       string
	}{
		{"for today", "today", nil, "2026-12-17"},
		{"for today, with a due date", "today", &far, "2026-12-25"},
		{"this week", "week", nil, "week"},
		{"this week, due much later", "week", &far, "week"},
		{"this month, due in two days", "month", &close, "2026-12-11"},
		{"a day", "2026-12-21", &far, "2026-12-21"},
		{"a day after the due date", "2026-12-21", &close, "2026-12-11"},
	} {
		tp := Topic{DueDate: c.due}
		if err := tp.PlanNext(c.next, thursday); err != nil {
			t.Fatal(err)
		}
		if got := tp.AfterToday(thursday, Weekdays); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}
