package desktop

import (
	"reflect"
	"testing"
	"time"

	"github.com/edouardpagnier/greenhouse/internal/domain"
	"github.com/edouardpagnier/greenhouse/internal/prefs"
)

func TestGreenhouseInfo(t *testing.T) {
	own := &domain.Schedule{Reminders: true, Days: []time.Weekday{1, 2}, QuietHours: true, QuietFrom: "18:00", QuietTo: "09:00"}
	v := toGreenhouseInfo(domain.Greenhouse{ID: "a", Name: "Work", Color: "sun", Schedule: own}, prefs.Default())
	if !v.OwnSchedule || !reflect.DeepEqual(v.schedule(), own) {
		t.Errorf("%+v", v)
	}
	v = toGreenhouseInfo(domain.Greenhouse{ID: "a", Name: "Work", Color: "sun"}, prefs.Default())
	if v.OwnSchedule || v.schedule() != nil || len(v.Days) != 7 || v.QuietFrom != prefs.Default().QuietFrom {
		t.Errorf("%+v", v)
	}
}
