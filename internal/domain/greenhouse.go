package domain

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Colors a greenhouse can have. The UI maps them to its theme.
var Colors = []string{"leaf", "frost", "bud", "sun", "clay", "plum"}

// MaxGreenhouseName bounds greenhouse names.
const MaxGreenhouseName = 40

// ErrNoGreenhouse is returned when a greenhouse does not exist.
var ErrNoGreenhouse = errors.New("greenhouse not found")

// Greenhouse is a place to sort topics: work, personal…
type Greenhouse struct {
	ID    string
	Name  string
	Color string
	// Schedule is when its topics may send reminders. Nil means the app's
	// settings.
	Schedule  *Schedule
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Schedule is a greenhouse's own reminder settings.
type Schedule struct {
	Reminders bool `json:"reminders"`
	// Days with reminders, 0 = Sunday.
	Days       []time.Weekday `json:"days"`
	QuietHours bool           `json:"quietHours"`
	QuietFrom  string         `json:"quietFrom"` // HH:MM, see InQuietHours
	QuietTo    string         `json:"quietTo"`
}

// Validate reports the first value that cannot be used.
func (s Schedule) Validate() error {
	for _, d := range s.Days {
		if d < time.Sunday || d > time.Saturday {
			return fmt.Errorf("invalid day %d", d)
		}
	}
	if !ValidQuietHours(s.QuietFrom, s.QuietTo) {
		return errors.New("quiet hours need a start and an end")
	}
	return nil
}

// Allows reports whether reminders may be sent at time now, in now's time
// zone.
func (s Schedule) Allows(now time.Time) bool {
	return s.Reminders && slices.Contains(s.Days, now.Weekday()) &&
		!(s.QuietHours && InQuietHours(s.QuietFrom, s.QuietTo, now))
}

// NormalizeGreenhouseName trims a name and checks it is usable.
func NormalizeGreenhouseName(s string) (string, error) {
	s = strings.Join(strings.Fields(s), " ")
	if s == "" {
		return "", errors.New("a greenhouse needs a name")
	}
	if len([]rune(s)) > MaxGreenhouseName {
		return "", fmt.Errorf("the name is longer than %d characters", MaxGreenhouseName)
	}
	return s, nil
}

// ValidQuietHours reports whether both ends are HH:MM times.
func ValidQuietHours(from, to string) bool {
	_, ok1 := minuteOfDay(from)
	_, ok2 := minuteOfDay(to)
	return ok1 && ok2
}

// InQuietHours reports whether now falls between two HH:MM times, possibly
// across midnight, in now's time zone.
func InQuietHours(from, to string, now time.Time) bool {
	f, ok1 := minuteOfDay(from)
	t, ok2 := minuteOfDay(to)
	if !ok1 || !ok2 {
		return false
	}
	m := now.Hour()*60 + now.Minute()
	if f <= t {
		return f <= m && m < t
	}
	return m >= f || m < t
}

func minuteOfDay(s string) (int, bool) {
	t, err := time.Parse("15:04", s)
	return t.Hour()*60 + t.Minute(), err == nil
}
