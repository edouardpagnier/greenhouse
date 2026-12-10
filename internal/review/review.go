// Package review lists the topics worth a decision at the start of a day.
package review

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/edouardpagnier/greenhouse/internal/domain"
	"github.com/edouardpagnier/greenhouse/internal/garden"
	"github.com/edouardpagnier/greenhouse/internal/plant"
	"github.com/edouardpagnier/greenhouse/internal/remind"
	"github.com/edouardpagnier/greenhouse/internal/store"
)

// Reason is why a topic is in the review.
type Reason string

// Most pressing first: this is the order of the review.
const (
	Waiting  Reason = "waiting"   // Claude waits for an answer
	Finished Reason = "finished"  // Claude's work was not seen
	Minutes  Reason = "minutes"   // minutes to read
	Overdue  Reason = "overdue"   //
	DueToday Reason = "due_today" //
	DueSoon  Reason = "due_soon"  // within two days
	Awake    Reason = "awake"     // its rest is over
	Planned  Reason = "planned"   // for today, since another day
	Wilting  Reason = "wilting"   // left aside for too long
)

var order = []Reason{Waiting, Finished, Minutes, Overdue, DueToday, DueSoon, Awake, Planned, Wilting}

// Item is a topic to review.
type Item struct {
	TopicID string   `json:"topicId"`
	Reasons []Reason `json:"reasons"` // at least one, most pressing first
}

// nightEnds is when a new day starts: working late is still the same day.
const nightEnds = 4

// dayStart returns when the current day started, in now's time zone.
func dayStart(now time.Time) time.Time {
	y, m, d := now.Date()
	if now.Hour() < nightEnds {
		d--
	}
	return time.Date(y, m, d, nightEnds, 0, 0, 0, now.Location())
}

// reasons explains why t deserves a decision at time now. None when it rests.
func reasons(t domain.Topic, now time.Time, delays plant.Delays) []Reason {
	if t.Status != domain.StatusActive || t.IsDormant(now) {
		return nil
	}
	var out []Reason
	add := func(when bool, r Reason) {
		if when {
			out = append(out, r)
		}
	}
	add(t.ClaudeState == domain.ClaudeWaitingInput, Waiting)
	add(t.ClaudeState == domain.ClaudeDoneUnread, Finished)
	add(t.MinutesUnread, Minutes)
	due := remind.DueOn(t.DueDate, now)
	add(due == remind.DueOverdue, Overdue)
	add(due == remind.DueToday, DueToday)
	add(due == remind.DueSoon, DueSoon)
	awake := t.DormantUntil != nil && t.DormantUntil.After(t.LastUserActivityAt)
	planned := t.Horizon == domain.HorizonToday && t.LastUserActivityAt.Before(dayStart(now))
	add(awake, Awake)
	add(planned && !awake, Planned)
	add(!planned && !awake && plant.Of(t, now, delays).Wilting, Wilting)
	return out
}

// Service prepares the review.
type Service struct {
	Garden *garden.Garden
	Store  *store.Store
}

// Items returns the topics to review, most pressing first. Greenhouses with
// their own days are left out on the others.
func (s *Service) Items(ctx context.Context) ([]Item, error) {
	now := s.Garden.Clock().Now()
	hs, err := s.Garden.Greenhouses(ctx)
	if err != nil {
		return nil, err
	}
	off := map[string]bool{}
	for _, h := range hs {
		off[h.ID] = h.Schedule != nil && !slices.Contains(h.Schedule.Days, dayStart(now).Weekday())
	}
	ts, err := s.Garden.Active(ctx)
	if err != nil {
		return nil, err
	}
	delays := s.Garden.Prefs(ctx).Delays()
	out := []Item{}
	for _, t := range ts {
		if r := reasons(t, now, delays); len(r) > 0 && !off[t.GreenhouseID] {
			out = append(out, Item{TopicID: t.ID, Reasons: r})
		}
	}
	slices.SortStableFunc(out, func(a, b Item) int {
		return cmp.Compare(slices.Index(order, a.Reasons[0]), slices.Index(order, b.Reasons[0]))
	})
	return out, nil
}

const dayKey = "review.day"

// Due reports whether to show the review now: once a day, if the user wants it
// and there is something in it. A day that starts with nothing has none.
func (s *Service) Due(ctx context.Context) (bool, error) {
	if !s.Garden.Prefs(ctx).Review {
		return false, nil
	}
	var last string
	if _, err := s.Store.GetSetting(ctx, dayKey, &last); err != nil {
		return false, err
	}
	if last == s.today() {
		return false, nil
	}
	items, err := s.Items(ctx)
	if err != nil {
		return false, err
	}
	if len(items) == 0 {
		return false, s.Seen(ctx)
	}
	return true, nil
}

// Seen records that today's review was shown.
func (s *Service) Seen(ctx context.Context) error {
	return s.Store.SetSetting(ctx, dayKey, s.today())
}

func (s *Service) today() string { return dayStart(s.Garden.Clock().Now()).Format(domain.DateLayout) }
