package garden

import (
	"context"
	"testing"
	"time"
)

func TestNewDay(t *testing.T) {
	g, c, _, _ := newGarden(t)
	ctx := context.Background()
	for _, s := range []struct {
		after time.Duration // since 9:00
		want  bool
	}{{0, true}, {time.Minute, false}, {17 * time.Hour, false}, {20 * time.Hour, true}, {21 * time.Hour, false}} {
		c.Set(t0.Add(s.after))
		if got, err := g.NewDay(ctx); err != nil || got != s.want {
			t.Errorf("after %v: %v %v", s.after, got, err)
		}
	}
	p := g.Prefs(ctx)
	p.Review = false
	if err := g.SavePrefs(ctx, p); err != nil {
		t.Fatal(err)
	}
	c.Advance(48 * time.Hour)
	if got, _ := g.NewDay(ctx); got {
		t.Error("turned off")
	}
}
