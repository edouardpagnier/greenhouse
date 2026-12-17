package desktop

import (
	"context"

	"github.com/edouardpagnier/greenhouse/internal/domain"
	"github.com/edouardpagnier/greenhouse/internal/garden"
)

// CuttingPatch is a partial update of a cutting. Absent (null) fields are
// left untouched; "" clears Next or Due.
type CuttingPatch struct {
	Title *string `json:"title,omitempty"`
	// Next is YYYY-MM-DD, today or tomorrow.
	Next *string `json:"next,omitempty"`
	Due  *string `json:"due,omitempty"`
}

// Cuttings returns the cuttings of a topic, to do first, oldest first.
func (s *TopicService) Cuttings(ctx context.Context, topicID string) ([]CuttingView, error) {
	cs, err := s.garden.Cuttings(ctx, topicID)
	if err != nil {
		return nil, err
	}
	now := s.garden.Clock().Now()
	out := make([]CuttingView, 0, len(cs))
	for _, open := range []bool{true, false} {
		for _, c := range cs {
			if c.Open() == open {
				out = append(out, toCuttingView(c, now))
			}
		}
	}
	return out, nil
}

// AddCutting adds a cutting to a topic. next and due may be "".
func (s *TopicService) AddCutting(ctx context.Context, topicID, title, next, due string) (CuttingView, error) {
	c, err := s.garden.AddCutting(ctx, topicID, title, next, due)
	return s.cuttingView(c), err
}

// UpdateCutting changes a cutting.
func (s *TopicService) UpdateCutting(ctx context.Context, id string, p CuttingPatch) (CuttingView, error) {
	c, err := s.garden.UpdateCutting(ctx, id, garden.CuttingPatch{Title: p.Title, Next: p.Next, Due: p.Due})
	return s.cuttingView(c), err
}

// DoneCutting marks a cutting done, or to do again.
func (s *TopicService) DoneCutting(ctx context.Context, id string, done bool) (CuttingView, error) {
	c, err := s.garden.DoneCutting(ctx, id, done)
	return s.cuttingView(c), err
}

// RemoveCutting deletes a cutting.
func (s *TopicService) RemoveCutting(ctx context.Context, id string) error {
	return s.garden.RemoveCutting(ctx, id)
}

func (s *TopicService) cuttingView(c domain.Cutting) CuttingView {
	return toCuttingView(c, s.garden.Clock().Now())
}
