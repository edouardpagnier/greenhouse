package desktop

import (
	"context"
	"fmt"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// EventMeetingState carries a MeetingState, twice a second while recording.
const EventMeetingState = "meeting:state"

func init() {
	application.RegisterEvent[MeetingState](EventMeetingState)
}

// RecordingChanged never waits: the recorder calls it.
func (s *Shell) RecordingChanged() {
	select {
	case s.recordingChanged <- struct{}{}:
	default:
	}
}

// watchRecording shows the recording in the menu bar for as long as it lasts,
// whatever window is open. Like watchBud it has its own goroutine.
func (s *Shell) watchRecording() {
	label, failed := "", ""
	for range s.recordingChanged {
		st := toMeetingState(context.Background(), s.garden, s.recorder.State())
		s.app.Event.Emit(EventMeetingState, st)
		next := ""
		if st.Recording {
			next = recordingLabel(time.Duration(st.ElapsedMs) * time.Millisecond)
		}
		if next != label {
			if (next == "") != (label == "") {
				s.stopItem.SetHidden(next == "")
			}
			s.icon.SetLabel(next)
			label = next
		}
		if st.Failed != "" && st.Failed != failed {
			s.notifier.recordingFailed(st.Failed)
		}
		failed = st.Failed
	}
}

func recordingLabel(d time.Duration) string {
	sec := int(d.Seconds())
	if sec >= 3600 {
		return fmt.Sprintf("● %d:%02d:%02d", sec/3600, sec/60%60, sec%60)
	}
	return fmt.Sprintf("● %d:%02d", sec/60, sec%60)
}
