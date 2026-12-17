package domain

import (
	"testing"
	"time"
)

func sp(s string) *string { return &s }

func TestUrgent(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	done := t0
	cs := []Cutting{
		{ID: "old", CreatedAt: t0},
		{ID: "due", DueDate: sp("2026-12-20"), CreatedAt: t0.Add(time.Hour)},
		{ID: "day", NextDate: sp("2026-12-17"), CreatedAt: t0.Add(2 * time.Hour)},
		{ID: "done", NextDate: sp("2026-12-01"), DoneAt: &done},
	}
	if c, ok := Urgent(cs); !ok || c.ID != "day" {
		t.Fatal(c.ID)
	}
	cs[1].DueDate = sp("2026-12-18") // needs the user from the 16th
	if c, _ := Urgent(cs); c.ID != "due" {
		t.Fatal(c.ID)
	}
	if c, _ := Urgent(cs[:1]); c.ID != "old" {
		t.Fatal(c.ID)
	}
	if _, ok := Urgent(cs[3:]); ok {
		t.Fatal("a done cutting is urgent")
	}
}

func TestWithCuttings(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.Local) // Thursday
	planned := now.AddDate(0, 0, -3)
	week := Topic{Horizon: HorizonWeek, PlannedAt: &planned, DueDate: sp("2026-12-31")}

	got := week.WithCuttings([]Cutting{{NextDate: sp("2026-12-17")}, {DueDate: sp("2026-12-22")}, {DueDate: sp("2026-12-19"), DoneAt: &now}}, now)
	if got.HorizonAt(now) != HorizonToday || *got.NextDate != "2026-12-17" || *got.DueDate != "2026-12-22" {
		t.Fatalf("%+v", got)
	}
	if week.HorizonAt(now) != HorizonWeek || *week.DueDate != "2026-12-31" {
		t.Fatal("changed the topic itself")
	}
	// Planned since the cutting's day came: the user's decision stands.
	today := now.Add(-time.Hour)
	since := week
	since.PlannedAt = &today
	if got := since.WithCuttings([]Cutting{{NextDate: sp("2026-12-17")}}, now); got.HorizonAt(now) != HorizonWeek {
		t.Fatal(got.HorizonAt(now))
	}
	// A cutting due soon brings back a topic planned before.
	if got := week.WithCuttings([]Cutting{{DueDate: sp("2026-12-18")}}, now); got.HorizonAt(now) != HorizonToday {
		t.Fatal("not back for its due date")
	}
	// Resting until the 28th, a cutting for the 21st ends the rest earlier.
	resting := week
	resting.NextDate = sp("2026-12-28")
	if got := resting.WithCuttings([]Cutting{{NextDate: sp("2026-12-21")}}, now); got.NextIn(now) != "2026-12-21" {
		t.Fatal(got.NextIn(now))
	}
	if got := resting.WithCuttings([]Cutting{{NextDate: sp("2027-01-04")}}, now); got.NextIn(now) != "2026-12-28" {
		t.Fatal("a later cutting moved the topic")
	}
	// A future cutting does not put a topic of the week to rest.
	if got := week.WithCuttings([]Cutting{{NextDate: sp("2026-12-21")}}, now); got.Resting(now) || got.HorizonAt(now) != HorizonWeek {
		t.Fatal("put to rest")
	}
}
