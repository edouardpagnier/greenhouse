package garden

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/edouardpagnier/greenhouse/internal/domain"
)

func TestPlantingFollowsTheChoice(t *testing.T) {
	g, _, _, _ := newGarden(t)
	ctx := context.Background()
	hs, _ := g.Greenhouses(ctx)
	first := hs[0]
	work, err := g.AddGreenhouse(ctx, " Work ")
	if err != nil || work.Name != "Work" || work.Color == first.Color {
		t.Fatalf("%+v %v", work, err)
	}
	planted := func(in string) string {
		t.Helper()
		tp, err := g.PlantIn(ctx, in, "T", "")
		if err != nil {
			t.Fatal(err)
		}
		return tp.GreenhouseID
	}
	if planted("") != first.ID {
		t.Error("the first one by default")
	}
	if err := g.ChooseGreenhouse(ctx, work.ID); err != nil || planted("") != work.ID {
		t.Error("the one on screen", err)
	}
	if err := g.ChooseGreenhouse(ctx, ""); err != nil || planted("") != work.ID {
		t.Error("with all on screen, the last one chosen", err)
	}
	if planted(first.ID) != first.ID || planted("") != first.ID {
		t.Error("planting somewhere chooses it")
	}
	if c, _ := g.Choice(ctx); c.Current != "" {
		t.Error("planting does not change what is on screen")
	}
	if _, err := g.PlantIn(ctx, "missing", "T", ""); err != domain.ErrNoGreenhouse {
		t.Error(err)
	}
	if g.ChooseGreenhouse(ctx, "missing") != domain.ErrNoGreenhouse {
		t.Error("chose a missing greenhouse")
	}
}

func TestMovingATopic(t *testing.T) {
	g, _, _, _ := newGarden(t)
	ctx := context.Background()
	work, _ := g.AddGreenhouse(ctx, "Work")
	tp, _ := g.Plant(ctx, "T", "")
	if tp, err := g.Update(ctx, tp.ID, Patch{GreenhouseID: &work.ID}); err != nil || tp.GreenhouseID != work.ID {
		t.Fatal(tp, err)
	}
	missing := "missing"
	if _, err := g.Update(ctx, tp.ID, Patch{GreenhouseID: &missing}); err != domain.ErrNoGreenhouse {
		t.Fatal(err)
	}
}

func TestEditAndOrderGreenhouses(t *testing.T) {
	g, _, _, _ := newGarden(t)
	ctx := context.Background()
	hs, _ := g.Greenhouses(ctx)
	first := hs[0].ID
	work, _ := g.AddGreenhouse(ctx, "Work")
	if _, err := g.AddGreenhouse(ctx, "work"); err == nil {
		t.Error("two greenhouses with the same name")
	}
	if err := g.EditGreenhouse(ctx, work.ID, "WORK", "plum", nil); err != nil {
		t.Error("changing the case of a name:", err)
	}
	for name, err := range map[string]error{
		"empty name":  g.EditGreenhouse(ctx, work.ID, " ", "plum", nil),
		"colour":      g.EditGreenhouse(ctx, work.ID, "Work", "red", nil),
		"schedule":    g.EditGreenhouse(ctx, work.ID, "Work", "plum", &domain.Schedule{}),
		"missing":     g.EditGreenhouse(ctx, "missing", "Other", "plum", nil),
		"order":       g.OrderGreenhouses(ctx, []string{first}),
		"order twice": g.OrderGreenhouses(ctx, []string{first, first}),
	} {
		if err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	if err := g.OrderGreenhouses(ctx, []string{work.ID, first}); err != nil {
		t.Fatal(err)
	}
	if hs, _ := g.Greenhouses(ctx); hs[0].Name != "WORK" || hs[0].Color != "plum" {
		t.Errorf("%+v", hs)
	}
}

func TestRemovingAGreenhouseKeepsItsTopics(t *testing.T) {
	g, _, _, _ := newGarden(t)
	ctx := context.Background()
	hs, _ := g.Greenhouses(ctx)
	first := hs[0].ID
	if g.RemoveGreenhouse(ctx, first, first) == nil {
		t.Fatal("removed the only greenhouse")
	}
	work, _ := g.AddGreenhouse(ctx, "Work")
	g.ChooseGreenhouse(ctx, work.ID)
	growing, _ := g.Plant(ctx, "Growing", "")
	done, _ := g.Plant(ctx, "Done", "")
	g.Harvest(ctx, done.ID)
	if err := g.RemoveGreenhouse(ctx, work.ID, first); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{growing.ID, done.ID} {
		if tp, err := g.Get(ctx, id); err != nil || tp.GreenhouseID != first {
			t.Errorf("%+v %v", tp, err)
		}
	}
	if c, err := g.Choice(ctx); err != nil || c != (Choice{PlantIn: first}) {
		t.Errorf("%+v %v", c, err)
	}
}

func TestRemovingAGreenhouseWithItsTopics(t *testing.T) {
	g, _, _, _ := newGarden(t)
	ctx := context.Background()
	hs, _ := g.Greenhouses(ctx)
	first := hs[0].ID
	other, _ := g.PlantIn(ctx, first, "Other", "")
	if g.RemoveGreenhouseAndTopics(ctx, first) == nil {
		t.Fatal("removed the last greenhouse")
	}
	work, _ := g.AddGreenhouse(ctx, "Work")
	scratch, _ := g.PlantIn(ctx, work.ID, "Scratch", "")
	chosen, _ := g.PlantIn(ctx, work.ID, "Chosen folder", "")
	purged, _ := g.PlantIn(ctx, work.ID, "Already removed", "")
	g.Harvest(ctx, purged.ID)
	if err := g.Purge(ctx, purged.ID); err != nil {
		t.Fatal(err)
	}
	project := t.TempDir()
	file := filepath.Join(project, "keep.txt")
	os.WriteFile(file, nil, 0o600)
	g.Update(ctx, chosen.ID, Patch{Folder: &project})
	g.Harvest(ctx, chosen.ID)
	dir, err := g.WorkDir(scratch)
	if err != nil {
		t.Fatal(err)
	}
	otherDir, _ := g.WorkDir(other)

	if ts, _ := g.TopicsIn(ctx, work.ID); len(ts) != 2 {
		t.Fatalf("%+v", ts)
	}
	if err := g.RemoveGreenhouseAndTopics(ctx, work.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Error("scratch folder left", err)
	}
	for _, p := range []string{file, otherDir} {
		if _, err := os.Stat(p); err != nil {
			t.Error(err)
		}
	}
	active, _ := g.Active(ctx)
	herbarium, _ := g.Herbarium(ctx)
	hs, _ = g.Greenhouses(ctx)
	if len(active) != 1 || active[0].ID != other.ID || len(herbarium) != 0 || len(hs) != 1 {
		t.Errorf("%+v %+v %+v", active, herbarium, hs)
	}
}
