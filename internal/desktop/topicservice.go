package desktop

import (
	"context"
	"errors"
	"os"

	"github.com/edouardpagnier/greenhouse/internal/domain"
	"github.com/edouardpagnier/greenhouse/internal/garden"
	"github.com/edouardpagnier/greenhouse/internal/meeting"
	"github.com/edouardpagnier/greenhouse/internal/minutes"
	"github.com/edouardpagnier/greenhouse/internal/session"
	"github.com/edouardpagnier/greenhouse/internal/transcribe"
)

// TopicService exposes topic operations to the frontend.
type TopicService struct {
	garden      *garden.Garden
	sessions    *session.Service
	recorder    *meeting.Recorder
	transcriber *transcribe.Service
	minutes     *minutes.Service
	shell       *Shell
}

func (s *TopicService) view(ctx context.Context, t domain.Topic) TopicView {
	v := toView(t, s.garden.Clock().Now(), s.garden.Prefs(ctx).Delays())
	v.Helpers = s.sessions.Helpers(t.ID)
	return v
}

func (s *TopicService) views(ctx context.Context, ts []domain.Topic) []TopicView {
	out := toViews(ts, s.garden.Clock().Now(), s.garden.Prefs(ctx).Delays())
	for i := range out {
		out[i].Helpers = s.sessions.Helpers(out[i].ID)
	}
	return out
}

// Active lists growing topics.
func (s *TopicService) Active(ctx context.Context) ([]TopicView, error) {
	ts, err := s.garden.Active(ctx)
	return s.views(ctx, ts), err
}

// Herbarium lists harvested topics, most recent first.
func (s *TopicService) Herbarium(ctx context.Context) ([]TopicView, error) {
	ts, err := s.garden.Herbarium(ctx)
	return s.views(ctx, ts), err
}

// Get returns one topic.
func (s *TopicService) Get(ctx context.Context, id string) (TopicView, error) {
	t, err := s.garden.Get(ctx, id)
	return s.view(ctx, t), err
}

// Plant creates a topic. An empty greenhouse means the last one chosen, an
// empty horizon "today".
func (s *TopicService) Plant(ctx context.Context, greenhouseID, title, horizon string) (TopicView, error) {
	t, err := s.garden.PlantIn(ctx, greenhouseID, title, domain.Horizon(horizon))
	return s.view(ctx, t), err
}

// NewDay reports, once a day, that the main window should go back to the topics
// of the day.
func (s *TopicService) NewDay(ctx context.Context) (bool, error) { return s.garden.NewDay(ctx) }

// Update applies a partial update.
func (s *TopicService) Update(ctx context.Context, id string, p TopicPatch) (TopicView, error) {
	gp := garden.Patch{
		Title: p.Title, Notes: p.Notes, DueDate: p.DueDate, Folder: p.Folder, StaleAfterMinutes: p.StaleAfterMinutes, GreenhouseID: p.GreenhouseID,
	}
	if p.Folder != nil && *p.Folder != "" {
		info, err := os.Stat(*p.Folder)
		if err != nil || !info.IsDir() {
			return TopicView{}, errors.New("folder does not exist")
		}
	}
	before, err := s.garden.Get(ctx, id)
	if err != nil {
		return TopicView{}, err
	}
	t, err := s.garden.Update(ctx, id, gp)
	if err == nil && before.ClaudeSessionID != nil && t.ClaudeSessionID == nil {
		// The folder changed: the session and its output belong to the old
		// folder. The frontend starts the new one.
		s.sessions.Forget(id)
	}
	return s.view(ctx, t), err
}

// Tend records an interaction with the topic (e.g. opening it).
func (s *TopicService) Tend(ctx context.Context, id string) error {
	_, err := s.garden.Tend(ctx, id)
	return err
}

// PlanNext sets the next time to work on the topic: today, tomorrow, week,
// month, someday or YYYY-MM-DD.
func (s *TopicService) PlanNext(ctx context.Context, id, next string) (TopicView, error) {
	t, err := s.garden.PlanNext(ctx, id, next)
	return s.view(ctx, t), err
}

// DoneForToday leaves the topic until the next time.
func (s *TopicService) DoneForToday(ctx context.Context, id string) (TopicView, error) {
	t, err := s.garden.DoneForToday(ctx, id)
	return s.view(ctx, t), err
}

// SuggestFirst proposes a day to start a topic that has a due date.
func (s *TopicService) SuggestFirst(ctx context.Context, id string) (string, error) {
	return s.garden.SuggestFirst(ctx, id)
}

// Harvest marks the topic as done.
func (s *TopicService) Harvest(ctx context.Context, id string) (TopicView, error) {
	if s.recorder.RecordingIn(id) {
		return TopicView{}, errRecording
	}
	t, err := s.garden.Harvest(ctx, id)
	if err == nil {
		s.sessions.Stop(id)
	}
	return s.view(ctx, t), err
}

// Replant brings a harvested topic back.
func (s *TopicService) Replant(ctx context.Context, id string) (TopicView, error) {
	t, err := s.garden.Replant(ctx, id)
	return s.view(ctx, t), err
}

// Purge removes a harvested topic, its scratch folder and its recordings. The frontend asks
// for confirmation first.
func (s *TopicService) Purge(ctx context.Context, id string) error {
	if err := cancelWorkIn(ctx, s.recorder, s.transcriber, s.minutes, id); err != nil {
		return err
	}
	if err := s.garden.Purge(ctx, id); err != nil {
		return err
	}
	s.sessions.Forget(id)
	return nil
}

// PickFolder opens the native folder picker. It returns "" if cancelled.
func (s *TopicService) PickFolder() (string, error) {
	return s.shell.pickFolder()
}
