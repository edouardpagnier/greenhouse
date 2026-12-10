package domain

import (
	"fmt"
	"slices"
	"time"
)

// The next time the user works on a topic is either a day (NextDate) or a
// looser horizon. The due date is another matter: it only brings the topic
// back when the user planned it too late.

// nightEnds is when a new day starts: working late is still the same day.
const nightEnds = 4

// morning is when a topic planned for a day starts to expect attention.
const morning = 9

// dueNotice is how many days before its due date a topic comes back.
const dueNotice = 2

// DayStart returns when the current day started, in now's time zone.
func DayStart(now time.Time) time.Time {
	y, m, d := now.Date()
	if now.Hour() < nightEnds {
		d--
	}
	return time.Date(y, m, d, nightEnds, 0, 0, 0, now.Location())
}

// Day returns the current day, YYYY-MM-DD.
func Day(now time.Time) string { return DayStart(now).Format(DateLayout) }

func addDays(day string, n int) string {
	t, err := time.Parse(DateLayout, day)
	if err != nil {
		return day
	}
	return t.AddDate(0, 0, n).Format(DateLayout)
}

// NextIn returns the day the topic is planned for, if it is still to come.
func (t Topic) NextIn(now time.Time) string {
	if t.NextDate == nil || *t.NextDate <= Day(now) { // YYYY-MM-DD sorts like dates
		return ""
	}
	return *t.NextDate
}

// NextMorning is when the day the topic is planned for starts to count.
func (t Topic) NextMorning(loc *time.Location) (time.Time, bool) {
	if t.NextDate == nil {
		return time.Time{}, false
	}
	d, err := time.ParseInLocation(DateLayout, *t.NextDate, loc)
	if err != nil {
		return time.Time{}, false
	}
	return time.Date(d.Year(), d.Month(), d.Day(), morning, 0, 0, 0, loc), true
}

// HorizonAt is when the topic is meant to move forward, seen from now.
func (t Topic) HorizonAt(now time.Time) Horizon {
	if t.comesBack(now) {
		return HorizonToday
	}
	next, today := t.NextIn(now), Day(now)
	switch {
	case next == "":
		return t.Horizon
	case next < addDays(today, 7):
		return HorizonWeek
	case next <= addDays(today, 31):
		return HorizonMonth
	}
	return HorizonSomeday
}

// Resting reports whether the topic waits for the day it is planned for.
func (t Topic) Resting(now time.Time) bool { return t.NextIn(now) != "" && !t.comesBack(now) }

// comesBack reports whether something the user did not know, or may have
// forgotten, when planning the topic brings it back today: its due date, or
// news from Claude. What they decided since then stands.
func (t Topic) comesBack(now time.Time) bool {
	today, planned := Day(now), ""
	if t.PlannedAt != nil {
		planned = Day(t.PlannedAt.In(now.Location()))
	}
	if t.DueDate != nil {
		for _, from := range []string{addDays(*t.DueDate, -dueNotice), *t.DueDate} {
			if from <= today && planned < from {
				return true
			}
		}
	}
	if t.ClaudeState == ClaudeWaitingInput || t.ClaudeState == ClaudeDoneUnread {
		if t.PlannedAt == nil || t.LastClaudeEventAt != nil && t.LastClaudeEventAt.After(*t.PlannedAt) {
			return true
		}
	}
	return t.MinutesUnread && planned < today
}

// AfterToday is when to come back to the topic once done with it for today.
// What the user chose stands when the topic is only back for news, unless its
// due date is close; otherwise it is the day suggested, see SuggestNext.
func (t Topic) AfterToday(now time.Time, days []time.Weekday) string {
	if t.DueDate == nil || addDays(*t.DueDate, -dueNotice) > Day(now) {
		if next := t.NextIn(now); next != "" {
			return next
		}
		if t.Horizon != HorizonToday {
			return string(t.Horizon)
		}
	}
	return SuggestNext(t.DueDate, now, days, false)
}

// PlanNext sets the next time the user works on the topic: today, tomorrow,
// week, month, someday or a day as YYYY-MM-DD.
func (t *Topic) PlanNext(next string, now time.Time) error {
	day := ""
	switch {
	case next == string(HorizonToday):
		day = Day(now)
	case next == "tomorrow":
		day = addDays(Day(now), 1)
	case Horizon(next).Valid():
		t.Horizon, t.NextDate = Horizon(next), nil
	default:
		if _, err := time.Parse(DateLayout, next); err != nil {
			return fmt.Errorf("invalid day %q: want YYYY-MM-DD", next)
		}
		day = max(next, Day(now))
	}
	if day != "" {
		t.Horizon, t.NextDate = HorizonToday, &day // today, once the day has come
	}
	t.PlannedAt = &now
	t.DormantUntil = nil
	return nil
}

const (
	firstWithin = 5 // days before a first look at a topic that has a due date
	noDueAfter  = 7 // days before coming back to a topic without one
)

// Weekdays are the days suggested unless a greenhouse has its own.
var Weekdays = []time.Weekday{time.Monday, time.Tuesday, time.Wednesday, time.Thursday, time.Friday}

// SuggestNext proposes the day to come back to a topic: half of the time left
// before its due date, so more and more often. first is for a topic the user
// has not started. Other days than the given ones are avoided when possible.
func SuggestNext(due *string, now time.Time, days []time.Weekday, first bool) string {
	today := Day(now)
	from, _ := time.Parse(DateLayout, today) // in UTC: no daylight saving
	n, last := noDueAfter, time.Time{}
	if due != nil {
		if d, err := time.Parse(DateLayout, *due); err == nil {
			last = d
			n = int(d.Sub(from).Hours()/24) / 2
		}
	}
	if first {
		n = min(n, firstWithin)
	}
	day := from.AddDate(0, 0, max(n, 1))
	for i := range 7 {
		d := day.AddDate(0, 0, i)
		if !last.Before(day) && d.After(last) {
			break // better on a day off than after the due date
		}
		if slices.Contains(days, d.Weekday()) {
			return d.Format(DateLayout)
		}
	}
	return day.Format(DateLayout)
}
