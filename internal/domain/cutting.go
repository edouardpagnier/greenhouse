package domain

import (
	"slices"
	"time"
)

// Cutting is a small task inside a topic. It has no session nor notes of its
// own: its topic takes the urgency of its most urgent open cutting.
type Cutting struct {
	ID      string
	TopicID string
	Title   string
	// NextDate is the day to do it, YYYY-MM-DD, or nil.
	NextDate *string
	// DueDate is its deadline, YYYY-MM-DD, or nil.
	DueDate   *string
	DoneAt    *time.Time
	CreatedAt time.Time
}

// MaxCuttings bounds the cuttings of a topic.
const MaxCuttings = 100

// Open reports whether it is still to do.
func (c Cutting) Open() bool { return c.DoneAt == nil }

// attention is the first day the cutting needs the user: its day, or a few
// days before it is due, or "" for neither.
func (c Cutting) attention() string {
	day := ""
	if c.NextDate != nil {
		day = *c.NextDate
	}
	if c.DueDate != nil {
		if d := addDays(*c.DueDate, -dueNotice); day == "" || d < day {
			day = d
		}
	}
	return day
}

// Urgent returns the most urgent open cutting: the one that needs the user
// first, then the one due first, then the oldest.
func Urgent(cs []Cutting) (Cutting, bool) {
	open := slices.DeleteFunc(slices.Clone(cs), func(c Cutting) bool { return !c.Open() })
	if len(open) == 0 {
		return Cutting{}, false
	}
	later := func(a, b string) int { // "" last
		switch {
		case a == b:
			return 0
		case a == "":
			return 1
		case b == "":
			return -1
		case a < b:
			return -1
		}
		return 1
	}
	day := func(d *string) string {
		if d == nil {
			return ""
		}
		return *d
	}
	return slices.MinFunc(open, func(a, b Cutting) int {
		if c := later(a.attention(), b.attention()); c != 0 {
			return c
		}
		if c := later(day(a.DueDate), day(b.DueDate)); c != 0 {
			return c
		}
		return a.CreatedAt.Compare(b.CreatedAt)
	}), true
}

// WithCuttings returns the topic as urgent as its open cuttings make it, to
// grow its plant, place it and remind of it; it is never stored. Its due date
// becomes the earliest one. A cutting's day, or the notice before its due
// date, makes the topic one for today, unless the user planned the topic
// since: as with a due date, what they decided then stands.
func (t Topic) WithCuttings(cs []Cutting, now time.Time) Topic {
	today, planned := Day(now), ""
	if t.PlannedAt != nil {
		planned = Day(t.PlannedAt.In(now.Location()))
	}
	for _, c := range cs {
		if !c.Open() {
			continue
		}
		if c.DueDate != nil && (t.DueDate == nil || *c.DueDate < *t.DueDate) {
			due := *c.DueDate
			t.DueDate = &due
		}
		switch a := c.attention(); {
		case a != "" && a <= today && planned < a: // its day, or its due date, has come
			t.Horizon = HorizonToday
			if t.NextDate == nil || *t.NextDate > a {
				t.NextDate = &a
			}
		case c.NextDate != nil && t.NextIn(now) != "" && *c.NextDate < *t.NextDate:
			next := *c.NextDate
			t.NextDate = &next // the topic rests until then, no longer
		}
	}
	return t
}

// Apply changes the title, day and due date of a cutting; nil leaves one as it
// is, "" clears a day or a due date. The day is YYYY-MM-DD, today or
// tomorrow.
func (c *Cutting) Apply(title, next, due *string, now time.Time) error {
	if title != nil {
		t, err := NormalizeTitle(*title)
		if err != nil {
			return err
		}
		c.Title = t
	}
	if next != nil {
		switch n := *next; n {
		case "":
			c.NextDate = nil
		case string(HorizonToday), "tomorrow":
			d := Day(now)
			if n == "tomorrow" {
				d = addDays(d, 1)
			}
			c.NextDate = &d
		default:
			if err := ValidateDueDate(n); err != nil {
				return err
			}
			c.NextDate = &n
		}
	}
	if due != nil {
		if d := *due; d == "" {
			c.DueDate = nil
		} else {
			if err := ValidateDueDate(d); err != nil {
				return err
			}
			c.DueDate = &d
		}
	}
	return nil
}

// NeedsAttention reports whether the cutting's day, or the notice before its
// due date, has come.
func (c Cutting) NeedsAttention(now time.Time) bool {
	a := c.attention()
	return c.Open() && a != "" && a <= Day(now)
}
