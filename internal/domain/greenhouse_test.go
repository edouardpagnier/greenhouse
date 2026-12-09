package domain

import (
	"strings"
	"testing"
	"time"
)

func TestScheduleAllows(t *testing.T) {
	work := Schedule{
		Reminders: true, Days: []time.Weekday{1, 2, 3, 4, 5},
		QuietHours: true, QuietFrom: "18:00", QuietTo: "09:00",
	}
	at := func(day, hour int) time.Time { return time.Date(2026, 12, day, hour, 0, 0, 0, time.UTC) }
	for _, c := range []struct {
		now  time.Time
		want bool
	}{
		{at(9, 10), true},   // Wednesday
		{at(9, 8), false},   // too early
		{at(9, 18), false},  // too late
		{at(12, 10), false}, // Saturday
	} {
		if got := work.Allows(c.now); got != c.want {
			t.Errorf("%s: %v", c.now.Format("Mon 15:04"), got)
		}
	}
	work.QuietHours = false
	if !work.Allows(at(9, 3)) {
		t.Error("quiet hours are off")
	}
	work.Reminders = false
	if work.Allows(at(9, 10)) {
		t.Error("reminders are off")
	}
}

func TestScheduleValidate(t *testing.T) {
	ok := Schedule{QuietFrom: "22:00", QuietTo: "08:00"}
	if err := ok.Validate(); err != nil {
		t.Error(err)
	}
	if (Schedule{QuietFrom: "22:00"}).Validate() == nil || (Schedule{Days: []time.Weekday{7}, QuietFrom: "22:00", QuietTo: "08:00"}).Validate() == nil {
		t.Error("invalid schedule accepted")
	}
}

func TestNormalizeGreenhouseName(t *testing.T) {
	if n, err := NormalizeGreenhouseName("  Side   projects "); err != nil || n != "Side projects" {
		t.Error(n, err)
	}
	for _, s := range []string{"", "  ", strings.Repeat("é", MaxGreenhouseName+1)} {
		if _, err := NormalizeGreenhouseName(s); err == nil {
			t.Errorf("%q accepted", s)
		}
	}
}
