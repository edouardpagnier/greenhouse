package garden

import (
	"context"
	"testing"
	"time"

	"github.com/edouardpagnier/greenhouse/internal/domain"
)

func TestCuttings(t *testing.T) {
	g, c, _, _ := newGarden(t) // Wednesday 9 December
	ctx := context.Background()
	tp, _ := g.Plant(ctx, "Taxes", "")
	if _, err := g.PlanNext(ctx, tp.ID, "month"); err != nil {
		t.Fatal(err)
	}
	horizon := func() domain.Horizon {
		ts, _, err := g.Urgency(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return ts[0].HorizonAt(c.Now())
	}
	if horizon() != domain.HorizonMonth {
		t.Fatal(horizon())
	}

	a, err := g.AddCutting(ctx, tp.ID, "  Call the bank ", "tomorrow", "")
	if err != nil || a.Title != "Call the bank" || *a.NextDate != "2026-12-10" {
		t.Fatal(a, err)
	}
	if _, err := g.AddCutting(ctx, tp.ID, "x", "soon", ""); err == nil {
		t.Fatal("accepted a bad day")
	}
	if horizon() != domain.HorizonMonth {
		t.Fatal("brought back before its day")
	}
	c.Advance(24 * time.Hour)
	if horizon() != domain.HorizonToday {
		t.Fatal("not back on its day")
	}
	// Done for today: the user's decision stands.
	if _, err := g.DoneForToday(ctx, tp.ID); err != nil {
		t.Fatal(err)
	}
	if horizon() == domain.HorizonToday {
		t.Fatal("still today")
	}
	// A new due date brings it back.
	due := "2026-12-11"
	if _, err := g.UpdateCutting(ctx, a.ID, CuttingPatch{Due: &due}); err != nil {
		t.Fatal(err)
	}
	if horizon() != domain.HorizonToday {
		t.Fatal("not back for the due date")
	}
	ts, by, _ := g.Urgency(ctx)
	if *ts[0].DueDate != due || len(by[tp.ID]) != 1 {
		t.Fatalf("%+v", ts[0])
	}
	if got, _ := g.Get(ctx, tp.ID); got.DueDate != nil {
		t.Fatal("stored the cutting's due date in the topic")
	}

	before, _ := g.store.Cutting(ctx, a.ID)
	if done, err := g.DoneCutting(ctx, a.ID, true); err != nil || done.Open() {
		t.Fatal(done, err)
	}
	if _, by, _ := g.Urgency(ctx); len(by[tp.ID]) != 0 {
		t.Fatal("a done cutting is open")
	}
	if err := g.RestoreCutting(ctx, before); err != nil {
		t.Fatal(err)
	}
	if got, _ := g.store.Cutting(ctx, a.ID); !got.Open() {
		t.Fatal("not restored")
	}
	if err := g.RemoveCutting(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	g.AddCutting(ctx, tp.ID, "Left", "", "")
	g.Harvest(ctx, tp.ID)
	if _, err := g.AddCutting(ctx, tp.ID, "Late", "", ""); err == nil {
		t.Fatal("a harvested topic took a cutting")
	}
	if err := g.Purge(ctx, tp.ID); err != nil {
		t.Fatal(err)
	}
	if cs, _ := g.Cuttings(ctx, tp.ID); len(cs) != 0 {
		t.Fatal("purge kept the cuttings")
	}
}
