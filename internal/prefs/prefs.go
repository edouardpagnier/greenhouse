// Package prefs holds the user's preferences and their defaults.
package prefs

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/edouardpagnier/greenhouse/internal/domain"
	"github.com/edouardpagnier/greenhouse/internal/plant"
)

// Key is where preferences are stored in the settings table.
const Key = "prefs"

// Prefs are the user's preferences.
type Prefs struct {
	// Name is what minutes call the user. Empty means the name of their account.
	Name string `json:"name"`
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
	// Minutes has Claude write the minutes of each transcribed meeting.
	Minutes bool `json:"minutes"`
	// Briefing gives each Claude session its topic: title, due date, notes and
	// minutes.
	Briefing bool `json:"briefing"`
	// Manager lets each Claude session look after its topic, and hand long work to
	// subagents.
	Manager bool `json:"manager"`
	// Review goes back to the topics of the day, once a day.
	Review bool `json:"review"`
	// Shortcut opens the quick plant window from anywhere, e.g.
	// "Alt+Shift+Space". Empty means none.
	Shortcut string `json:"shortcut"`
	// CheckUpdates asks GitHub once a day whether a newer version is out.
	CheckUpdates bool `json:"checkUpdates"`
	// ClaudeBinary is the absolute path of the claude program. Empty means
	// the one found by the login shell.
	ClaudeBinary string `json:"claudeBinary"`
}

// DefaultShortcut avoids the combinations macOS uses with the space bar
// (Spotlight, Finder search, input sources, emoji).
const DefaultShortcut = "Alt+Shift+Space"

// Upper bounds, in minutes.
const (
	maxDone = 7 * 24 * 60
	maxWilt = 365 * 24 * 60
)

// Default returns the preferences of a new user.
func Default() Prefs {
	p := Prefs{
		Reminders: true, DoneAfterMinutes: 10, WiltAfterMinutes: map[domain.Horizon]int{},
		QuietHours: true, QuietFrom: "22:00", QuietTo: "08:00",
		Minutes: true, Briefing: true, Manager: true, Review: true, Shortcut: DefaultShortcut, CheckUpdates: true,
	}
	for h, d := range plant.DefaultDelays {
		p.WiltAfterMinutes[h] = int(d / time.Minute)
	}
	return p
}

// Unreadable is used when the user's preferences cannot be read: nothing that
// they may have turned off is sent to Anthropic.
func Unreadable() Prefs {
	p := Default()
	p.Minutes, p.Briefing = false, false
	return p
}

// Validate reports the first value that cannot be used, in words meant for
// the user.
func (p Prefs) Validate() error {
	if !validName(p.Name) {
		return errors.New("your name must be on one line, in less than 100 characters")
	}
	if p.DoneAfterMinutes < 1 || p.DoneAfterMinutes > maxDone {
		return errors.New("the delay for finished work must be between 1 minute and 7 days")
	}
	for _, h := range domain.Horizons {
		if m := p.WiltAfterMinutes[h]; m < 1 || m > maxWilt {
			return errors.New("wilting delays must be between 1 minute and 365 days")
		}
	}
	if !domain.ValidQuietHours(p.QuietFrom, p.QuietTo) {
		return errors.New("quiet hours need a start and an end")
	}
	if err := checkShortcut(p.Shortcut); err != nil {
		return err
	}
	if p.ClaudeBinary != "" && !filepath.IsAbs(p.ClaudeBinary) {
		return errors.New("the path of claude must be absolute")
	}
	return nil
}

func validName(s string) bool {
	return utf8.RuneCountInString(s) < 100 && !strings.ContainsFunc(s, unicode.IsControl)
}

var (
	plainKey    = regexp.MustCompile(`^([A-Z0-9]|Space)$`)
	functionKey = regexp.MustCompile(`^F([1-9]|1[0-9]|20)$`)
)

// checkShortcut accepts modifiers and a key joined by "+". Keys used for
// typing need a modifier other than Shift, or they could no longer be typed
// anywhere.
func checkShortcut(s string) error {
	if s == "" {
		return nil
	}
	parts := strings.Split(s, "+")
	key, safe := parts[len(parts)-1], false
	seen := map[string]bool{}
	for _, m := range parts[:len(parts)-1] {
		switch m {
		case "Ctrl", "Alt", "Cmd":
			safe = true
		case "Shift":
		default:
			return fmt.Errorf("unknown key %q in the shortcut", m)
		}
		if seen[m] {
			return fmt.Errorf("%s appears twice in the shortcut", m)
		}
		seen[m] = true
	}
	switch {
	case functionKey.MatchString(key):
		return nil
	case !plainKey.MatchString(key):
		return errors.New("a shortcut ends with a letter, a digit, Space or a function key")
	case !safe:
		return errors.New("a shortcut needs Control, Option or Command")
	}
	return nil
}

// Sanitized replaces unusable values with their defaults.
func (p Prefs) Sanitized() Prefs {
	def := Default()
	if !validName(p.Name) {
		p.Name = ""
	}
	if p.DoneAfterMinutes < 1 || p.DoneAfterMinutes > maxDone {
		p.DoneAfterMinutes = def.DoneAfterMinutes
	}
	wilt := def.WiltAfterMinutes
	for h := range wilt {
		if m := p.WiltAfterMinutes[h]; m > 0 && m <= maxWilt {
			wilt[h] = m
		}
	}
	p.WiltAfterMinutes = wilt
	if !domain.ValidQuietHours(p.QuietFrom, p.QuietTo) {
		p.QuietFrom, p.QuietTo = def.QuietFrom, def.QuietTo
	}
	if checkShortcut(p.Shortcut) != nil {
		p.Shortcut = def.Shortcut
	}
	if !filepath.IsAbs(p.ClaudeBinary) {
		p.ClaudeBinary = ""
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
	return p.QuietHours && domain.InQuietHours(p.QuietFrom, p.QuietTo, now)
}
