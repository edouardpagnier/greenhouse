package domain

import "time"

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
