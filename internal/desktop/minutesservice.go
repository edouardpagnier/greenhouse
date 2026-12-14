package desktop

import (
	"context"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/edouardpagnier/greenhouse/internal/domain"
	"github.com/edouardpagnier/greenhouse/internal/garden"
	"github.com/edouardpagnier/greenhouse/internal/minutes"
	"github.com/edouardpagnier/greenhouse/internal/store"
)

// EventMinutes carries a MinutesState.
const EventMinutes = "meeting:minutes"

func init() {
	application.RegisterEvent[MinutesState](EventMinutes)
	application.RegisterEvent[string](EventMinutesEdited)
}

// MinutesState is what Claude is writing.
type MinutesState struct {
	MeetingID string `json:"meetingId"`
	// Revision changes when the lists of meetings must be read again.
	Revision int `json:"revision"`
}

// MinutesService gives the minutes of meetings to the frontend. They are in the
// answers of Open only, never in events nor logs.
type MinutesService struct {
	store  *store.Store
	writer *minutes.Service
	pub    garden.Publisher
}

// State returns what is in progress.
func (s *MinutesService) State() MinutesState { return MinutesState(s.writer.State()) }

// Write has Claude write the minutes of a transcribed meeting, again if there
// are some. The transcript is sent to Anthropic: the frontend says so.
func (s *MinutesService) Write(ctx context.Context, meetingID string) error {
	return s.writer.Queue(ctx, meetingID)
}

// Cancel stops the writing.
func (s *MinutesService) Cancel(ctx context.Context, meetingID string) error {
	return s.writer.Cancel(ctx, meetingID)
}

// Open returns the minutes of a meeting, which are then read.
func (s *MinutesService) Open(ctx context.Context, meetingID string) (domain.Minutes, error) {
	m, err := s.store.Minutes(ctx, meetingID)
	if err != nil {
		return m, err
	}
	if err := s.store.MinutesRead(ctx, meetingID); err != nil {
		return m, err
	}
	s.pub.TopicsChanged() // the bud
	return m, nil
}

// Changed reports whether Claude changed the minutes, and the change can be
// undone.
func (s *MinutesService) Changed(ctx context.Context, meetingID string) (bool, error) {
	return s.store.MinutesChanged(ctx, meetingID)
}

// Undo puts back the minutes from before Claude changed them.
func (s *MinutesService) Undo(ctx context.Context, meetingID string) error {
	return s.store.UndoMinutes(ctx, meetingID)
}

// Save replaces the minutes of a meeting. Empty entries are dropped.
func (s *MinutesService) Save(ctx context.Context, meetingID string, m domain.Minutes) error {
	return s.store.EditMinutes(ctx, meetingID, m.Clean())
}
