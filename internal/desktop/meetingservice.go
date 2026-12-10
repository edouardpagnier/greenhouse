package desktop

import (
	"context"
	"errors"

	"github.com/edouardpagnier/greenhouse/internal/capture"
	"github.com/edouardpagnier/greenhouse/internal/domain"
	"github.com/edouardpagnier/greenhouse/internal/garden"
	"github.com/edouardpagnier/greenhouse/internal/meeting"
	"github.com/edouardpagnier/greenhouse/internal/minutes"
	"github.com/edouardpagnier/greenhouse/internal/transcribe"
)

var errRecording = errors.New("a meeting is being recorded in this topic, stop it first")

// MeetingInfo is a meeting in the list of a topic.
type MeetingInfo struct {
	ID         string `json:"id"`
	Mode       string `json:"mode"`
	Recording  bool   `json:"recording"`
	StartedAt  int64  `json:"startedAt"`
	DurationMs int64  `json:"durationMs"`
	// HasAudio until it is transcribed.
	HasAudio bool `json:"hasAudio"`
	// Pending while it waits for its transcription, or is being transcribed.
	Pending bool `json:"pending"`
	// NeedsDownload: it waits for the user to accept the download of Whisper.
	NeedsDownload bool `json:"needsDownload"`
	// Failed says why it could not be transcribed.
	Failed        string `json:"failed"`
	HasTranscript bool   `json:"hasTranscript"`
	Engine        string `json:"engine"`
	Language      string `json:"language"`

	HasMinutes     bool `json:"hasMinutes"`
	MinutesPending bool `json:"minutesPending"`
	MinutesUnread  bool `json:"minutesUnread"`
	// MinutesFailed says why they could not be written.
	MinutesFailed string `json:"minutesFailed"`
}

// MeetingState is the recording in progress, if any.
type MeetingState struct {
	Recording  bool   `json:"recording"`
	ID         string `json:"id"`
	TopicID    string `json:"topicId"`
	TopicTitle string `json:"topicTitle"`
	Mode       string `json:"mode"`
	ElapsedMs  int64  `json:"elapsedMs"`
	// Levels go from 0 to 1.
	MicLevel     float32 `json:"micLevel"`
	SystemLevel  float32 `json:"systemLevel"`
	MicSilent    bool    `json:"micSilent"`
	SystemSilent bool    `json:"systemSilent"`
	// Failed says why the last recording stopped by itself.
	Failed string `json:"failed"`
	// CallSupported is false when this macOS can only record the microphone.
	CallSupported bool `json:"callSupported"`
}

func toMeetingState(ctx context.Context, g *garden.Garden, s meeting.State) MeetingState {
	v := MeetingState{Failed: s.Failed, CallSupported: capture.SystemSupported()}
	if !s.Recording {
		return v
	}
	v.Recording, v.ID, v.TopicID, v.Mode = true, s.Meeting.ID, s.Meeting.TopicID, string(s.Meeting.Mode)
	v.ElapsedMs = s.Meeting.Duration.Milliseconds()
	v.MicLevel, v.SystemLevel, v.MicSilent, v.SystemSilent = s.MicLevel, s.SystemLevel, s.MicSilent, s.SystemSilent
	if t, err := g.Get(ctx, v.TopicID); err == nil {
		v.TopicTitle = t.Title
	}
	return v
}

// MeetingService records meetings for the frontend. EventMeetingState follows
// the recording.
type MeetingService struct {
	garden      *garden.Garden
	recorder    *meeting.Recorder
	transcriber *transcribe.Service
	minutes     *minutes.Service
	pub         garden.Publisher
}

// State returns the recording in progress.
func (s *MeetingService) State(ctx context.Context) MeetingState {
	return toMeetingState(ctx, s.garden, s.recorder.State())
}

// List returns the meetings of a topic, latest first.
func (s *MeetingService) List(ctx context.Context, topicID string) ([]MeetingInfo, error) {
	out := []MeetingInfo{}
	if topicID == "" {
		return out, nil
	}
	ms, err := s.recorder.List(ctx, topicID)
	for _, m := range ms {
		out = append(out, MeetingInfo{
			ID: m.ID, Mode: string(m.Mode), Recording: m.Status == domain.MeetingRecording,
			StartedAt: m.StartedAt.UnixMilli(), DurationMs: m.Duration.Milliseconds(),
			Pending: m.Pending != "", NeedsDownload: s.transcriber.NeedsDownload(ctx, m), Failed: s.transcriber.Failed(m.ID),
			HasAudio: m.HasAudio, HasTranscript: m.HasTranscript, Engine: m.Engine, Language: m.Language,
			HasMinutes: m.HasMinutes, MinutesPending: m.MinutesPending, MinutesUnread: m.MinutesUnread,
			MinutesFailed: s.minutes.Failed(m.ID),
		})
	}
	return out, err
}

// Start records a meeting in a topic, or in a new one with "". It returns the
// topic. The frontend reminds the user to get everyone's agreement first. It
// does not depend on the calling window: macOS may ask for permissions, which
// closes the menu bar one.
func (s *MeetingService) Start(topicID, mode string) (string, error) {
	m, err := s.recorder.Start(context.Background(), topicID, domain.MeetingMode(mode))
	return m.TopicID, err
}

// Stop ends the recording and saves it. Its transcription follows, in the given
// language or with "" in the default one.
func (s *MeetingService) Stop(language string) { s.recorder.Stop(language) }

// Delete deletes a meeting, its audio, transcript and minutes. The frontend asks
// for confirmation first.
func (s *MeetingService) Delete(ctx context.Context, id string) error {
	if err := cancelWork(ctx, s.transcriber, s.minutes, id); err != nil {
		return err
	}
	if err := s.recorder.Delete(ctx, id); err != nil {
		return err
	}
	s.pub.TopicsChanged() // unread minutes made a bud
	return nil
}
