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
