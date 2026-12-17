package garden

import (
	"context"
	"errors"
	"time"

	"github.com/edouardpagnier/greenhouse/internal/domain"
)

// CuttingPatch changes a cutting. Absent fields stay; "" clears Next or Due.
// Next is a day (YYYY-MM-DD), today or tomorrow.
type CuttingPatch struct {
	Title *string
	Next  *string
	Due   *string
}

// ErrTooManyCuttings means that the topic has domain.MaxCuttings already.
var ErrTooManyCuttings = errors.New("a topic has 100 cuttings at most")

// Cuttings returns the cuttings of a topic, oldest first.
func (g *Garden) Cuttings(ctx context.Context, topicID string) ([]domain.Cutting, error) {
	return g.store.Cuttings(ctx, topicID)
}

// Urgency returns the growing topics as urgent as their open cuttings make
// them (see domain.Topic.WithCuttings), and those cuttings by topic.
func (g *Garden) Urgency(ctx context.Context) ([]domain.Topic, map[string][]domain.Cutting, error) {
	ts, err := g.Active(ctx)
	if err != nil {
		return nil, nil, err
	}
	by, err := g.OpenCuttings(ctx)
	if err != nil {
		return nil, nil, err
	}
	now := g.clock.Now()
	for i, t := range ts {
		ts[i] = t.WithCuttings(by[t.ID], now)
	}
	return ts, by, nil
}

// OpenCuttings returns the cuttings still to do, by topic.
func (g *Garden) OpenCuttings(ctx context.Context) (map[string][]domain.Cutting, error) {
	cs, err := g.store.OpenCuttings(ctx)
	if err != nil {
		return nil, err
	}
	by := map[string][]domain.Cutting{}
	for _, c := range cs {
		by[c.TopicID] = append(by[c.TopicID], c)
	}
	return by, nil
}

// AddCutting adds a cutting to a growing topic. next and due may be "".
func (g *Garden) AddCutting(ctx context.Context, topicID, title, next, due string) (domain.Cutting, error) {
	var c domain.Cutting
	_, err := g.mutate(ctx, topicID, "", func(t *domain.Topic, now time.Time) error {
		if t.Status != domain.StatusActive {
			return errors.New("only growing topics take cuttings")
		}
		cs, err := g.store.Cuttings(ctx, topicID)
		if err != nil {
			return err
		}
		if len(cs) >= domain.MaxCuttings {
			return ErrTooManyCuttings
		}
		c = domain.Cutting{ID: domain.NewID(), TopicID: topicID, CreatedAt: now}
		if err := c.Apply(&title, &next, &due, now); err != nil {
			return err
		}
		g.cuttingChanged(t, c, now)
		return g.store.SaveCutting(ctx, c)
	})
	return c, err
}

// UpdateCutting changes a cutting of a growing topic.
func (g *Garden) UpdateCutting(ctx context.Context, id string, p CuttingPatch) (domain.Cutting, error) {
	return g.changeCutting(ctx, id, func(c *domain.Cutting, now time.Time) error {
		return c.Apply(p.Title, p.Next, p.Due, now)
	})
}

// DoneCutting marks a cutting done, or to do again.
func (g *Garden) DoneCutting(ctx context.Context, id string, done bool) (domain.Cutting, error) {
	return g.changeCutting(ctx, id, func(c *domain.Cutting, now time.Time) error {
		switch {
		case done && c.DoneAt == nil:
			c.DoneAt = &now
		case !done:
			c.DoneAt = nil
		}
		return nil
	})
}

// RestoreCutting puts back a cutting as it was, to undo a change.
func (g *Garden) RestoreCutting(ctx context.Context, before domain.Cutting) error {
	_, err := g.changeCutting(ctx, before.ID, func(c *domain.Cutting, _ time.Time) error {
		*c = before
		return nil
	})
	return err
}

// RemoveCutting deletes a cutting of a growing topic.
func (g *Garden) RemoveCutting(ctx context.Context, id string) error {
	c, err := g.store.Cutting(ctx, id)
	if err != nil {
		return err
	}
	_, err = g.mutate(ctx, c.TopicID, "", func(t *domain.Topic, now time.Time) error {
		if t.Status != domain.StatusActive {
			return errors.New("only growing topics can be edited")
		}
		t.LastUserActivityAt = now
		return g.store.DeleteCutting(ctx, id)
	})
	return err
}

func (g *Garden) changeCutting(ctx context.Context, id string, fn func(*domain.Cutting, time.Time) error) (domain.Cutting, error) {
	c, err := g.store.Cutting(ctx, id)
	if err != nil {
		return c, err
	}
	_, err = g.mutate(ctx, c.TopicID, "", func(t *domain.Topic, now time.Time) error {
		if t.Status != domain.StatusActive {
			return errors.New("only growing topics can be edited")
		}
		if c, err = g.store.Cutting(ctx, id); err != nil { // under the lock
			return err
		}
		before := c
		if err := fn(&c, now); err != nil {
			return err
		}
		if !sameDay(before.NextDate, c.NextDate) || !sameDay(before.DueDate, c.DueDate) || before.Open() != c.Open() {
			g.cuttingChanged(t, c, now)
		} else {
			t.LastUserActivityAt = now
		}
		return g.store.SaveCutting(ctx, c)
	})
	return c, err
}

// cuttingChanged tends the topic. A new day or due date of a cutting was not
// known when the topic was planned: the topic may come back for it.
func (g *Garden) cuttingChanged(t *domain.Topic, c domain.Cutting, now time.Time) {
	t.LastUserActivityAt = now
	if c.Open() && (c.NextDate != nil || c.DueDate != nil) {
		t.PlannedAt = nil
	}
}

func sameDay(a, b *string) bool {
	return a == nil && b == nil || a != nil && b != nil && *a == *b
}
