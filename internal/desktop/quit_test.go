package desktop

import (
	"strings"
	"testing"
	"time"
)

func TestQuitWarning(t *testing.T) {
	if quitWarning(0, false) != "" || !strings.HasPrefix(quitWarning(1, false), "A Claude session") || !strings.HasPrefix(quitWarning(3, false), "3 Claude sessions") {
		t.Error(quitWarning(0, false), quitWarning(1, false), quitWarning(3, false))
	}
	if s := quitWarning(0, true); !strings.HasPrefix(s, "A meeting") || strings.Contains(s, "Claude") {
		t.Error(s)
	}
	if s := quitWarning(2, true); !strings.HasPrefix(s, "A meeting") || !strings.Contains(s, "2 Claude sessions") {
		t.Error(s)
	}
}

func TestRecordingLabel(t *testing.T) {
	for d, want := range map[time.Duration]string{
		0: "● 0:00", 65 * time.Second: "● 1:05", time.Hour + 2*time.Minute + 3*time.Second: "● 1:02:03",
	} {
		if got := recordingLabel(d); got != want {
			t.Errorf("%v: %q", d, got)
		}
	}
}
