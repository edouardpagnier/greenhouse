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
}
