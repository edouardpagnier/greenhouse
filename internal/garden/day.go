package garden

import (
	"context"

	"github.com/edouardpagnier/greenhouse/internal/domain"
)

const keyDay = "review.day"

// NewDay reports whether this is the first call of the day, if the user wants
// to start the day on its topics.
func (g *Garden) NewDay(ctx context.Context) (bool, error) {
	if !g.Prefs(ctx).Review {
		return false, nil
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	var last string
	if _, err := g.store.GetSetting(ctx, keyDay, &last); err != nil {
		return false, err
	}
	today := domain.Day(g.clock.Now())
	if last == today {
		return false, nil
	}
	return true, g.store.SetSetting(ctx, keyDay, today)
}
