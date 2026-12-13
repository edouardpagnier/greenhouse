package desktop

import (
	"context"
	"slices"
	"time"

	"github.com/edouardpagnier/greenhouse/internal/domain"
	"github.com/edouardpagnier/greenhouse/internal/morning"
)

// MorningService starts the user's day: the band of the morning and the topic
// to tackle now.
type MorningService struct {
	topics  *TopicService
	morning *morning.Service
}

// Today returns the band of the day, which Claude writes the first time, from
// the topics given: those of the day, and those that wait for the user.
func (s *MorningService) Today(ctx context.Context, ids []string) (morning.Band, error) {
	topics, err := s.facts(ctx, ids)
	if err != nil {
		return morning.Band{}, err
	}
	return s.morning.Today(ctx, topics)
}

// Close dismisses the band until tomorrow.
func (s *MorningService) Close(ctx context.Context) error { return s.morning.Close(ctx) }

// Focus asks Claude for the topic to tackle now among those given, other than
// those refused.
func (s *MorningService) Focus(ctx context.Context, ids, refused []string) (morning.Focus, error) {
	topics, err := s.facts(ctx, ids)
	if err != nil {
		return morning.Focus{}, err
	}
	return s.morning.Suggest(ctx, topics, refused)
}

// facts tells Claude what each topic waits for. Notes are left out.
func (s *MorningService) facts(ctx context.Context, ids []string) ([]morning.Topic, error) {
	views, err := s.topics.Active(ctx)
	if err != nil {
		return nil, err
	}
	houses, err := s.topics.garden.Greenhouses(ctx)
	if err != nil {
		return nil, err
	}
	names := map[string]string{}
	for _, h := range houses {
		names[h.ID] = h.Name
	}
	today := domain.Day(s.topics.garden.Clock().Now())
	var out []morning.Topic
	for _, v := range views {
		if !slices.Contains(ids, v.ID) {
			continue
		}
		t := morning.Topic{ID: v.ID, Title: v.Title, Greenhouse: names[v.GreenhouseID], Today: v.Horizon == string(domain.HorizonToday) && v.Next == "",
			Next: v.Next, Due: v.DueDate, Tended: time.UnixMilli(v.LastUserActivityAt)}
		switch v.ClaudeState {
		case string(domain.ClaudeWaitingInput):
			t.Waits = append(t.Waits, "Claude has a question")
		case string(domain.ClaudeDoneUnread):
			t.Waits = append(t.Waits, "Claude has finished, not read yet")
		case string(domain.ClaudeRunning):
			t.Waits = append(t.Waits, "Claude is working on it")
		}
		if v.MinutesReady {
			t.Waits = append(t.Waits, "minutes of a meeting to read")
		}
		switch {
		case v.DueDate != "" && v.DueDate < today:
			t.Waits = append(t.Waits, "late: it was due "+v.DueDate)
		case v.DueDate == today:
			t.Waits = append(t.Waits, "due today")
		}
		if v.Late {
			t.Waits = append(t.Waits, "planned for an earlier day")
		}
		if v.Wilting {
			t.Waits = append(t.Waits, "left aside for a while")
		}
		out = append(out, t)
	}
	return out, nil
}
