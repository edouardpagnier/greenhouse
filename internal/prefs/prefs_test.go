package prefs

import (
	"reflect"
	"testing"
	"time"

	"github.com/edouardpagnier/greenhouse/internal/domain"
)

func at(h, m int) time.Time { return time.Date(2026, 12, 9, h, m, 0, 0, time.Local) }

func TestQuiet(t *testing.T) {
	night := Prefs{QuietHours: true, QuietFrom: "22:00", QuietTo: "08:00"}
	lunch := Prefs{QuietHours: true, QuietFrom: "12:00", QuietTo: "13:30"}
	off := night
	off.QuietHours = false
	for _, c := range []struct {
		p    Prefs
		at   time.Time
		want bool
	}{
		{night, at(21, 59), false}, {night, at(22, 0), true}, {night, at(3, 0), true},
		{night, at(7, 59), true}, {night, at(8, 0), false},
		{lunch, at(11, 59), false}, {lunch, at(12, 0), true}, {lunch, at(13, 30), false},
		{off, at(3, 0), false},
		{Prefs{QuietHours: true, QuietFrom: "09:00", QuietTo: "09:00"}, at(9, 0), false},
	} {
		if got := c.p.Quiet(c.at); got != c.want {
			t.Errorf("%s-%s at %s: %v", c.p.QuietFrom, c.p.QuietTo, c.at.Format("15:04"), got)
		}
	}
}

func TestSanitized(t *testing.T) {
	if d := Default(); !reflect.DeepEqual(d.Sanitized(), d) {
		t.Error("defaults are not valid")
	}
	p := Prefs{DoneAfterMinutes: -1, QuietFrom: "25:00", QuietTo: "x",
		WiltAfterMinutes: map[domain.Horizon]int{domain.HorizonToday: 30, domain.HorizonWeek: -5, "x": 3}}.Sanitized()
	if p.DoneAfterMinutes != 10 || p.QuietFrom != "22:00" || p.QuietTo != "08:00" || len(p.WiltAfterMinutes) != 4 {
		t.Errorf("%+v", p)
	}
	if d := p.Delays(); d[domain.HorizonToday] != 30*time.Minute || d[domain.HorizonWeek] != 24*time.Hour {
		t.Errorf("delays %v", d)
	}
}

func TestValidate(t *testing.T) {
	if err := Default().Validate(); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*Prefs){
		"no done delay":   func(p *Prefs) { p.DoneAfterMinutes = 0 },
		"no wilt delay":   func(p *Prefs) { p.WiltAfterMinutes[domain.HorizonWeek] = 0 },
		"endless wilting": func(p *Prefs) { p.WiltAfterMinutes[domain.HorizonWeek] = maxWilt + 1 },
		"missing horizon": func(p *Prefs) { delete(p.WiltAfterMinutes, domain.HorizonToday) },
		"quiet hours":     func(p *Prefs) { p.QuietTo = "" },
		"relative path":   func(p *Prefs) { p.ClaudeBinary = "claude" },
		"shortcut":        func(p *Prefs) { p.Shortcut = "P" },
	} {
		p := Default()
		change(&p)
		if p.Validate() == nil {
			t.Errorf("%s accepted", name)
		}
		if err := p.Sanitized().Validate(); err != nil {
			t.Errorf("%s: still invalid once sanitized: %v", name, err)
		}
	}
}

func TestCheckShortcut(t *testing.T) {
	for _, s := range []string{"", DefaultShortcut, "Cmd+P", "Ctrl+Alt+Shift+Cmd+9", "F5", "Shift+F20"} {
		if err := checkShortcut(s); err != nil {
			t.Errorf("%q: %v", s, err)
		}
	}
	for _, s := range []string{"P", "Shift+P", "Space", "Cmd", "Cmd+", "Cmd+Cmd+P", "Hyper+P", "Cmd+F21", "Cmd+Escape", "Cmd+p"} {
		if checkShortcut(s) == nil {
			t.Errorf("%q accepted", s)
		}
	}
}
