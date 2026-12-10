package desktop

import (
	"context"
	"errors"

	"github.com/edouardpagnier/greenhouse/internal/meeting"
	"github.com/edouardpagnier/greenhouse/internal/transcribe"
)

// DictationService turns what the user says, while holding a key, into text
// for Claude. Audio stays in memory and in a private file deleted at once;
// neither it nor the text is logged.
type DictationService struct {
	dictation   *meeting.Dictation
	transcriber *transcribe.Service
}

// Start listens to the microphone.
func (s *DictationService) Start() error { return s.dictation.Start() }

// Stop returns what was said, "" for nothing.
func (s *DictationService) Stop(ctx context.Context) (string, error) {
	samples, err := s.dictation.Stop()
	if errors.Is(err, meeting.ErrNotListening) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return s.transcriber.Dictate(ctx, samples)
}

// Cancel forgets what is being said.
func (s *DictationService) Cancel() { s.dictation.Cancel() }
