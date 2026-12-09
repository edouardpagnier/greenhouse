package garden

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/edouardpagnier/greenhouse/internal/domain"
)

// Settings keys.
const (
	keyCurrent = "greenhouse.current" // the one on screen, "" for all
	keyPlantIn = "greenhouse.plantIn" // the last one chosen
)

// Greenhouses lists the greenhouses in the user's order. There is always at
// least one.
func (g *Garden) Greenhouses(ctx context.Context) ([]domain.Greenhouse, error) {
	return g.store.ListGreenhouses(ctx)
}

// Choice is which greenhouses the user works with.
type Choice struct {
	// Current is the greenhouse on screen, or "" for all.
	Current string
	// PlantIn receives new topics: the last greenhouse chosen.
	PlantIn string
}

// Choice returns the user's current choice.
func (g *Garden) Choice(ctx context.Context) (Choice, error) {
	hs, err := g.store.ListGreenhouses(ctx)
	if err != nil {
		return Choice{}, err
	}
	return g.choice(ctx, hs)
}

func (g *Garden) choice(ctx context.Context, hs []domain.Greenhouse) (Choice, error) {
	var c Choice
	if _, err := g.store.GetSetting(ctx, keyCurrent, &c.Current); err != nil {
		return c, err
	}
	if _, err := g.store.GetSetting(ctx, keyPlantIn, &c.PlantIn); err != nil {
		return c, err
	}
	// Either may have been deleted since.
	if find(hs, c.Current) < 0 {
		c.Current = ""
	}
	if find(hs, c.PlantIn) < 0 {
		if len(hs) == 0 {
			return c, domain.ErrNoGreenhouse
		}
		c.PlantIn = hs[0].ID
	}
	return c, nil
}

// ChooseGreenhouse shows one greenhouse, or all with "". New topics go to
// the last one chosen.
func (g *Garden) ChooseGreenhouse(ctx context.Context, id string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if id != "" {
		hs, err := g.store.ListGreenhouses(ctx)
		if err != nil {
			return err
		}
		if find(hs, id) < 0 {
			return domain.ErrNoGreenhouse
		}
		if err := g.store.SetSetting(ctx, keyPlantIn, id); err != nil {
			return err
		}
	}
	if err := g.store.SetSetting(ctx, keyCurrent, id); err != nil {
		return err
	}
	g.pub.TopicsChanged()
	return nil
}

// AddGreenhouse creates a greenhouse, with a colour not used yet if possible.
func (g *Garden) AddGreenhouse(ctx context.Context, name string) (domain.Greenhouse, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	hs, err := g.store.ListGreenhouses(ctx)
	if err != nil {
		return domain.Greenhouse{}, err
	}
	now := g.clock.Now()
	h := domain.Greenhouse{ID: domain.NewID(), Color: domain.Colors[len(hs)%len(domain.Colors)], CreatedAt: now, UpdatedAt: now}
	for _, c := range domain.Colors {
		if !slices.ContainsFunc(hs, func(o domain.Greenhouse) bool { return o.Color == c }) {
			h.Color = c
			break
		}
	}
	if h.Name, err = freeName(hs, h.ID, name); err != nil {
		return domain.Greenhouse{}, err
	}
	if err := g.store.SaveGreenhouse(ctx, h); err != nil {
		return domain.Greenhouse{}, err
	}
	g.pub.TopicsChanged()
	return h, nil
}

// EditGreenhouse changes a greenhouse's name, colour and schedule (nil for
// the app's reminder settings).
func (g *Garden) EditGreenhouse(ctx context.Context, id, name, color string, schedule *domain.Schedule) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	hs, err := g.store.ListGreenhouses(ctx)
	if err != nil {
		return err
	}
	i := find(hs, id)
	if i < 0 {
		return domain.ErrNoGreenhouse
	}
	h := hs[i]
	if h.Name, err = freeName(hs, id, name); err != nil {
		return err
	}
	if !slices.Contains(domain.Colors, color) {
		return fmt.Errorf("unknown colour %q", color)
	}
	if schedule != nil {
		if err := schedule.Validate(); err != nil {
			return err
		}
	}
	h.Color, h.Schedule, h.UpdatedAt = color, schedule, g.clock.Now()
	if err := g.store.SaveGreenhouse(ctx, h); err != nil {
		return err
	}
	g.pub.TopicsChanged()
	return nil
}

// OrderGreenhouses sorts the greenhouses. ids must name each of them once.
func (g *Garden) OrderGreenhouses(ctx context.Context, ids []string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	hs, err := g.store.ListGreenhouses(ctx)
	if err != nil {
		return err
	}
	if len(ids) != len(hs) || slices.ContainsFunc(hs, func(h domain.Greenhouse) bool { return !slices.Contains(ids, h.ID) }) {
		return errors.New("the list of greenhouses has changed, try again")
	}
	if err := g.store.OrderGreenhouses(ctx, ids); err != nil {
		return err
	}
	g.pub.TopicsChanged()
	return nil
}

// RemoveGreenhouse deletes a greenhouse after moving all its topics to
// another one. One greenhouse always remains.
func (g *Garden) RemoveGreenhouse(ctx context.Context, id, moveTo string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	hs, err := g.store.ListGreenhouses(ctx)
	if err != nil {
		return err
	}
	if find(hs, id) < 0 || find(hs, moveTo) < 0 {
		return domain.ErrNoGreenhouse
	}
	if id == moveTo {
		return errors.New("choose another greenhouse for its topics")
	}
	if err := g.store.DeleteGreenhouse(ctx, id, moveTo); err != nil {
		return err
	}
	g.pub.TopicsChanged()
	return nil
}

// TopicsIn lists the growing and harvested topics of a greenhouse.
func (g *Garden) TopicsIn(ctx context.Context, id string) ([]domain.Topic, error) {
	ts, err := g.store.ListTopics(ctx, domain.StatusActive, domain.StatusHarvested)
	return slices.DeleteFunc(ts, func(t domain.Topic) bool { return t.GreenhouseID != id }), err
}

// RemoveGreenhouseAndTopics deletes a greenhouse with its topics, harvested
// ones included, with their scratch folders and recordings. The caller must have asked the
// user for confirmation and ended the topics' sessions. Folders chosen by the
// user are never touched. One greenhouse always remains.
func (g *Garden) RemoveGreenhouseAndTopics(ctx context.Context, id string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	hs, err := g.store.ListGreenhouses(ctx)
	if err != nil {
		return err
	}
	if find(hs, id) < 0 {
		return domain.ErrNoGreenhouse
	}
	if len(hs) == 1 {
		return errors.New("the last greenhouse cannot be deleted")
	}
	ts, err := g.TopicsIn(ctx, id)
	if err != nil {
		return err
	}
	defer g.pub.TopicsChanged() // even if it stops halfway
	for _, t := range ts {
		if err := g.purge(ctx, &t); err != nil {
			return err
		}
		t.UpdatedAt = g.clock.Now()
		if err := g.store.UpdateTopic(ctx, t); err != nil {
			return err
		}
		g.event(ctx, t.ID, "purged", "", "", nil)
	}
	return g.store.DeleteGreenhouse(ctx, id, "")
}

func find(hs []domain.Greenhouse, id string) int {
	return slices.IndexFunc(hs, func(h domain.Greenhouse) bool { return h.ID == id })
}

// freeName normalises a name and checks that no other greenhouse has it.
func freeName(hs []domain.Greenhouse, id, name string) (string, error) {
	name, err := domain.NormalizeGreenhouseName(name)
	if err != nil {
		return "", err
	}
	for _, h := range hs {
		if h.ID != id && strings.EqualFold(h.Name, name) {
			return "", fmt.Errorf("there is already a greenhouse named %s", h.Name)
		}
	}
	return name, nil
}
