package domain

import (
	"strings"
	"time"
)

// MeetingMode says what is recorded.
type MeetingMode string

const (
	// MeetingCall records the microphone and the sound of the computer.
	MeetingCall MeetingMode = "call"
	// MeetingRoom records the microphone only.
	MeetingRoom MeetingMode = "room"
)

// Valid reports whether m is a known mode.
func (m MeetingMode) Valid() bool { return m == MeetingCall || m == MeetingRoom }

// MeetingStatus is where a meeting stands.
type MeetingStatus string

const (
	MeetingRecording MeetingStatus = "recording"
	MeetingRecorded  MeetingStatus = "recorded"
)

// Meeting is a recorded meeting. It always belongs to a topic.
type Meeting struct {
	ID        string
	TopicID   string
	Mode      MeetingMode
	Status    MeetingStatus
	StartedAt time.Time
	Duration  time.Duration
	// HasAudio until it is transcribed.
	HasAudio bool
	// Pending is the language to transcribe it in, while it waits for that.
	Pending string
	// HasTranscript, with the engine and language it was made with.
	HasTranscript    bool
	Engine, Language string
	// MinutesPending while Claude writes the minutes, or has yet to.
	MinutesPending bool
	HasMinutes     bool
	// MinutesUnread until the user opens them.
	MinutesUnread bool
}

// Speaker tells the tracks of a meeting apart.
type Speaker string

const (
	SpeakerMe     Speaker = "me"
	SpeakerOthers Speaker = "others"
	// SpeakerRoom is everyone, when only the microphone was recorded.
	SpeakerRoom Speaker = "room"
)

// Segment is a paragraph of a transcript.
type Segment struct {
	Speaker Speaker `json:"speaker"`
	StartMs int64   `json:"startMs"`
	Text    string  `json:"text"`
}

// Minutes is what to remember from a meeting.
type Minutes struct {
	// Participants are the people who were there, as far as their names are known.
	Participants []string `json:"participants"`
	Summary      string   `json:"summary"`
	Decisions    []string `json:"decisions"`
	Actions      []Action `json:"actions"`
}

// Action is something to do after a meeting.
type Action struct {
	Task  string `json:"task"`
	Owner string `json:"owner"`
	// Due is YYYY-MM-DD, or "".
	Due string `json:"due"`
	// Planted once it became a topic.
	Planted bool `json:"planted"`
}

func texts(list []string) []string {
	out := []string{}
	for _, s := range list {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// Clean trims every text, and drops empty entries and unusable dates.
func (m Minutes) Clean() Minutes {
	out := Minutes{Participants: texts(m.Participants), Summary: strings.TrimSpace(m.Summary), Decisions: texts(m.Decisions), Actions: []Action{}}
	for _, a := range m.Actions {
		a.Task, a.Owner = strings.TrimSpace(a.Task), strings.TrimSpace(a.Owner)
		if ValidateDueDate(a.Due) != nil {
			a.Due = ""
		}
		if a.Task != "" {
			out.Actions = append(out.Actions, a)
		}
	}
	return out
}
