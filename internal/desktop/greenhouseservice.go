package desktop

import (
	"context"
	"errors"
	"time"

	"github.com/edouardpagnier/greenhouse/internal/domain"
	"github.com/edouardpagnier/greenhouse/internal/garden"
	"github.com/edouardpagnier/greenhouse/internal/meeting"
	"github.com/edouardpagnier/greenhouse/internal/minutes"
	"github.com/edouardpagnier/greenhouse/internal/prefs"
	"github.com/edouardpagnier/greenhouse/internal/session"
	"github.com/edouardpagnier/greenhouse/internal/transcribe"
)

// GreenhouseInfo is what the frontend shows and sends back for a greenhouse.
type GreenhouseInfo struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color"`
	// OwnSchedule is false when the app's reminder settings apply. The fields
	// below then hold these settings, as a start for its own.
	OwnSchedule bool   `json:"ownSchedule"`
	Reminders   bool   `json:"reminders"`
	Days        []int  `json:"days"` // 0 = Sunday
	QuietHours  bool   `json:"quietHours"`
	QuietFrom   string `json:"quietFrom"` // HH:MM
	QuietTo     string `json:"quietTo"`
}

// GreenhouseList is every greenhouse, with the user's choice.
type GreenhouseList struct {
	Items []GreenhouseInfo `json:"items"`
	// Current is the greenhouse on screen, or "" for all.
	Current string `json:"current"`
	// PlantIn receives new topics.
	PlantIn string `json:"plantIn"`
}

func toGreenhouseInfo(h domain.Greenhouse, p prefs.Prefs) GreenhouseInfo {
	s := domain.Schedule{
		Reminders: true, Days: []time.Weekday{0, 1, 2, 3, 4, 5, 6},
		QuietHours: p.QuietHours, QuietFrom: p.QuietFrom, QuietTo: p.QuietTo,
	}
	if h.Schedule != nil {
		s = *h.Schedule
	}
	v := GreenhouseInfo{
		ID: h.ID, Name: h.Name, Color: h.Color, OwnSchedule: h.Schedule != nil, Reminders: s.Reminders,
		Days: make([]int, 0, len(s.Days)), QuietHours: s.QuietHours, QuietFrom: s.QuietFrom, QuietTo: s.QuietTo,
	}
	for _, d := range s.Days {
		v.Days = append(v.Days, int(d))
	}
	return v
}

func (v GreenhouseInfo) schedule() *domain.Schedule {
	if !v.OwnSchedule {
		return nil
	}
	s := &domain.Schedule{Reminders: v.Reminders, QuietHours: v.QuietHours, QuietFrom: v.QuietFrom, QuietTo: v.QuietTo}
	for _, d := range v.Days {
		s.Days = append(s.Days, time.Weekday(d))
	}
	return s
}

// GreenhouseService exposes greenhouses to the frontend. Every change is
// announced by EventTopicsChanged.
type GreenhouseService struct {
	garden      *garden.Garden
	sessions    *session.Service
	recorder    *meeting.Recorder
	transcriber *transcribe.Service
	minutes     *minutes.Service
}

// List returns the greenhouses in the user's order.
func (s *GreenhouseService) List(ctx context.Context) (GreenhouseList, error) {
	out := GreenhouseList{Items: []GreenhouseInfo{}}
	hs, err := s.garden.Greenhouses(ctx)
	if err != nil {
		return out, err
	}
	p := s.garden.Prefs(ctx)
	for _, h := range hs {
		out.Items = append(out.Items, toGreenhouseInfo(h, p))
	}
	c, err := s.garden.Choice(ctx)
	out.Current, out.PlantIn = c.Current, c.PlantIn
	return out, err
}

// Choose shows one greenhouse, or all with "".
func (s *GreenhouseService) Choose(ctx context.Context, id string) error {
	return s.garden.ChooseGreenhouse(ctx, id)
}

// Add creates a greenhouse.
func (s *GreenhouseService) Add(ctx context.Context, name string) error {
	_, err := s.garden.AddGreenhouse(ctx, name)
	return err
}

// Save changes a greenhouse.
func (s *GreenhouseService) Save(ctx context.Context, v GreenhouseInfo) error {
	return s.garden.EditGreenhouse(ctx, v.ID, v.Name, v.Color, v.schedule())
}

// Order sorts the greenhouses.
func (s *GreenhouseService) Order(ctx context.Context, ids []string) error {
	return s.garden.OrderGreenhouses(ctx, ids)
}

// Remove deletes a greenhouse. Its topics move to another one.
func (s *GreenhouseService) Remove(ctx context.Context, id, moveTo string) error {
	return s.garden.RemoveGreenhouse(ctx, id, moveTo)
}

// RemoveWithTopics deletes a greenhouse, its topics, their scratch folders
// and recordings.
// count is how many topics the user agreed to delete.
func (s *GreenhouseService) RemoveWithTopics(ctx context.Context, id string, count int) error {
	ts, err := s.garden.TopicsIn(ctx, id)
	if err != nil {
		return err
	}
	if len(ts) != count {
		return errors.New("the topics of this greenhouse have changed, check and try again")
	}
	hs, err := s.garden.Greenhouses(ctx)
	if err != nil {
		return err
	}
	if len(hs) == 1 {
		return errors.New("the last greenhouse cannot be deleted")
	}
	for _, t := range ts {
		if s.recorder.RecordingIn(t.ID) {
			return errors.New("a meeting is being recorded in this greenhouse, stop it first")
		}
	}
	for _, t := range ts {
		if err := cancelWorkIn(ctx, s.recorder, s.transcriber, s.minutes, t.ID); err != nil {
			return err
		}
		s.sessions.ForgetTopic(ctx, t.ID, nil)
	}
	return s.garden.RemoveGreenhouseAndTopics(ctx, id)
}
