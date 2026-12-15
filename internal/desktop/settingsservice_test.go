package desktop

import (
	"reflect"
	"testing"

	"github.com/edouardpagnier/greenhouse/internal/domain"
	"github.com/edouardpagnier/greenhouse/internal/prefs"
)

func TestSettingsViewKeepsEveryPreference(t *testing.T) {
	p := prefs.Prefs{
		Name: "Robin", Reminders: true, DoneAfterMinutes: 1,
		WiltAfterMinutes: map[domain.Horizon]int{
			domain.HorizonToday: 2, domain.HorizonWeek: 3, domain.HorizonMonth: 4, domain.HorizonSomeday: 5,
		},
		QuietHours: true, QuietFrom: "21:00", QuietTo: "07:00", Minutes: true, Briefing: true, Manager: true, Review: true, Shortcut: "Cmd+P", ClaudeBinary: "/bin/claude", CheckUpdates: true,
	}
	v := reflect.ValueOf(p)
	for i := range v.NumField() {
		if v.Field(i).IsZero() {
			t.Fatalf("%s is not covered by this test", v.Type().Field(i).Name)
		}
	}
	if got := toSettingsView(p).prefs(); !reflect.DeepEqual(got, p) {
		t.Errorf("got %+v, want %+v", got, p)
	}
}
