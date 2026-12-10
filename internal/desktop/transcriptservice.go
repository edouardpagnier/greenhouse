package desktop

import (
	"context"
	"errors"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/edouardpagnier/greenhouse/internal/domain"
	"github.com/edouardpagnier/greenhouse/internal/meeting"
	"github.com/edouardpagnier/greenhouse/internal/minutes"
	"github.com/edouardpagnier/greenhouse/internal/transcribe"
)

// EventTranscription carries a TranscriptionState.
const EventTranscription = "meeting:transcription"

func init() {
	application.RegisterEvent[TranscriptionState](EventTranscription)
}

// TranscriptionState is what is in progress.
type TranscriptionState struct {
	// MeetingID is "" when only a model is being downloaded.
	MeetingID string `json:"meetingId"`
	// Step is "downloading", "transcribing", or "" when nothing is in progress.
	Step     string  `json:"step"`
	Progress float64 `json:"progress"` // from 0 to 1
	// Revision changes when the lists of meetings must be read again.
	Revision       int    `json:"revision"`
	DownloadFailed string `json:"downloadFailed"`
}

// TranscribeOptions is what the user can choose, and their choice.
type TranscribeOptions struct {
	// Engines gives the languages of each engine: "whisper", "system".
	Engines map[string][]string `json:"engines"`
	Choice  transcribe.Choice   `json:"choice"`
	// DownloadMB is what Whisper still has to download.
	DownloadMB int64 `json:"downloadMB"`
}

// TranscriptService turns meetings into text. What was said is in the answers
// of Transcript only, never in events nor logs.
type TranscriptService struct {
	recorder    *meeting.Recorder
	transcriber *transcribe.Service
}

func toTranscriptionState(s transcribe.State) TranscriptionState {
	return TranscriptionState{
		MeetingID: s.MeetingID, Step: s.Step, Progress: s.Progress, Revision: s.Revision, DownloadFailed: s.DownloadFailed,
	}
}

// State returns the transcription in progress.
func (s *TranscriptService) State() TranscriptionState {
	return toTranscriptionState(s.transcriber.State())
}

// Options returns the engines that work on this computer.
func (s *TranscriptService) Options(ctx context.Context) TranscribeOptions {
	return TranscribeOptions{
		Engines: s.transcriber.Available(), Choice: s.transcriber.Choice(ctx),
		DownloadMB: (s.transcriber.Models.Missing() + 999_999) / 1_000_000,
	}
}

// SaveChoice stores the default language, and the engine of each language.
func (s *TranscriptService) SaveChoice(ctx context.Context, c transcribe.Choice) error {
	return s.transcriber.SaveChoice(ctx, c)
}

// Download gets Whisper's model. The frontend says first from where, and its
// size.
func (s *TranscriptService) Download(ctx context.Context) error { return s.transcriber.Download(ctx) }

// Transcribe tries again a meeting that has no transcript. Others are queued
// when their recording stops.
func (s *TranscriptService) Transcribe(ctx context.Context, meetingID, language string) error {
	m, err := s.recorder.Find(ctx, meetingID)
	if err != nil {
		return err
	}
	return s.transcriber.Queue(ctx, m, language)
}

// Cancel stops the transcription of a meeting and keeps its audio.
func (s *TranscriptService) Cancel(ctx context.Context, meetingID string) error {
	return s.transcriber.Cancel(ctx, meetingID)
}

// Transcript returns the paragraphs of a meeting.
func (s *TranscriptService) Transcript(ctx context.Context, meetingID string) ([]domain.Segment, error) {
	segments, err := s.transcriber.Store.Transcript(ctx, meetingID)
	if segments == nil {
		segments = []domain.Segment{}
	}
	return segments, err
}

// Save replaces the paragraphs of a meeting. Empty ones are dropped.
func (s *TranscriptService) Save(ctx context.Context, meetingID string, segments []domain.Segment) error {
	kept := []domain.Segment{}
	for _, seg := range segments {
		switch seg.Speaker {
		case domain.SpeakerMe, domain.SpeakerOthers, domain.SpeakerRoom:
		default:
			return errors.New("unknown speaker")
		}
		if seg.Text = strings.TrimSpace(seg.Text); seg.Text != "" {
			kept = append(kept, seg)
		}
	}
	return s.transcriber.Store.EditTranscript(ctx, meetingID, kept)
}

// cancelWork comes before deleting a meeting. Minutes come second: the end of a
// transcription asks for them.
func cancelWork(ctx context.Context, t *transcribe.Service, w *minutes.Service, meetingID string) error {
	if err := t.Cancel(ctx, meetingID); err != nil {
		return err
	}
	return w.Cancel(ctx, meetingID)
}

// cancelWorkIn comes before deleting the meetings of a topic.
func cancelWorkIn(ctx context.Context, r *meeting.Recorder, t *transcribe.Service, w *minutes.Service, topicID string) error {
	ms, err := r.List(ctx, topicID)
	for _, m := range ms {
		err = errors.Join(err, cancelWork(ctx, t, w, m.ID))
	}
	return err
}
