// Package prefs holds the user's preferences and their defaults.
package prefs

import (
	"time"

	"github.com/edouardpagnier/greenhouse/internal/domain"
	"github.com/edouardpagnier/greenhouse/internal/plant"
)

// Key is where preferences are stored in the settings table.
const Key = "prefs"

// Prefs are the user's preferences.
type Prefs struct {
	// Reminders turns notifications on.
	Reminders bool `json:"reminders"`
	// DoneAfterMinutes is how long Claude's finished work stays unseen
	// before a reminder.
	DoneAfterMinutes int `json:"doneAfterMinutes"`
	// WiltAfterMinutes is how long a topic can be left aside, by horizon.
	WiltAfterMinutes map[domain.Horizon]int `json:"wiltAfterMinutes"`
	// No notification is sent between QuietFrom and QuietTo (HH:MM, local
	// time, possibly across midnight).
	QuietHours bool   `json:"quietHours"`
	QuietFrom  string `json:"quietFrom"`
	QuietTo    string `json:"quietTo"`
}

// Default returns the preferences of a new user.
func Default() Prefs {
	p := Prefs{
		Reminders: true, DoneAfterMinutes: 10, WiltAfterMinutes: map[domain.Horizon]int{},
		QuietHours: true, QuietFrom: "22:00", QuietTo: "08:00",
	}
	for h, d := range plant.DefaultDelays {
		p.WiltAfterMinutes[h] = int(d / time.Minute)
	}
	return p
}

// Sanitized replaces unusable values with their defaults.
func (p Prefs) Sanitized() Prefs {
	def := Default()
	if p.DoneAfterMinutes < 0 {
		p.DoneAfterMinutes = def.DoneAfterMinutes
	}
	wilt := def.WiltAfterMinutes
	for h := range wilt {
		if m := p.WiltAfterMinutes[h]; m > 0 {
			wilt[h] = m
		}
	}
	p.WiltAfterMinutes = wilt
	_, okFrom := minuteOfDay(p.QuietFrom)
	_, okTo := minuteOfDay(p.QuietTo)
	if !okFrom || !okTo {
		p.QuietFrom, p.QuietTo = def.QuietFrom, def.QuietTo
	}
	return p
}

// Delays returns the wilting delays.
func (p Prefs) Delays() plant.Delays {
	d := plant.Delays{}
	for h, m := range p.WiltAfterMinutes {
		d[h] = time.Duration(m) * time.Minute
	}
	return d
}

// Quiet reports whether now falls in the quiet hours, in now's time zone.
func (p Prefs) Quiet(now time.Time) bool {
	from, ok1 := minuteOfDay(p.QuietFrom)
	to, ok2 := minuteOfDay(p.QuietTo)
	if !p.QuietHours || !ok1 || !ok2 {
		return false
	}
	m := now.Hour()*60 + now.Minute()
	if from <= to {
		return from <= m && m < to
	}
	return m >= from || m < to // across midnight
}

func minuteOfDay(s string) (int, bool) {
	t, err := time.Parse("15:04", s)
	return t.Hour()*60 + t.Minute(), err == nil
}
