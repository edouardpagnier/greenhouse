// Package garden is Greenhouse's application core: it plants, tends,
// harvests and purges topics. It depends on the store and on small
// interfaces, never on the UI framework or the platform.
package garden

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/edouardpagnier/greenhouse/internal/clock"
	"github.com/edouardpagnier/greenhouse/internal/domain"
	"github.com/edouardpagnier/greenhouse/internal/paths"
	"github.com/edouardpagnier/greenhouse/internal/store"
)

// Publisher is told when topics change so the UI can refresh.
type Publisher interface {
	TopicsChanged()
}

// NopPublisher ignores changes.
type NopPublisher struct{}

// TopicsChanged does nothing.
func (NopPublisher) TopicsChanged() {}

// Garden manages topics.
type Garden struct {
	store *store.Store
	clock clock.Clock
	paths paths.Paths
	pub   Publisher
	log   *slog.Logger

	// mu serialises read-modify-write cycles on topics.
	mu sync.Mutex
}

// New returns a Garden.
func New(s *store.Store, c clock.Clock, p paths.Paths, pub Publisher, log *slog.Logger) *Garden {
	if pub == nil {
		pub = NopPublisher{}
	}
	if log == nil {
		log = slog.Default()
	}
	return &Garden{store: s, clock: c, paths: p, pub: pub, log: log}
}

// Clock returns the garden's time source.
func (g *Garden) Clock() clock.Clock { return g.clock }

// Plant creates a new topic (a seed).
func (g *Garden) Plant(ctx context.Context, title string, horizon domain.Horizon) (domain.Topic, error) {
	title, err := domain.NormalizeTitle(title)
	if err != nil {
		return domain.Topic{}, err
	}
	if horizon == "" {
		horizon = domain.HorizonToday
	}
	if !horizon.Valid() {
		return domain.Topic{}, fmt.Errorf("invalid horizon %q", horizon)
	}
	now := g.clock.Now()
	t := domain.Topic{
		ID:                 domain.NewID(),
		Title:              title,
		Horizon:            horizon,
		ClaudeState:        domain.ClaudeNone,
		LastUserActivityAt: now,
		Status:             domain.StatusActive,
		CreatedAt:          now,
		UpdatedAt:          now,
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if err := g.store.CreateTopic(ctx, t); err != nil {
		return domain.Topic{}, err
	}
	g.event(ctx, t.ID, "planted", "", "", nil)
	g.pub.TopicsChanged()
	return t, nil
}

// Get returns a topic.
func (g *Garden) Get(ctx context.Context, id string) (domain.Topic, error) {
	return g.store.GetTopic(ctx, id)
}

// Active lists the topics growing in the greenhouse.
func (g *Garden) Active(ctx context.Context) ([]domain.Topic, error) {
	return g.store.ListTopics(ctx, domain.StatusActive)
}

// Herbarium lists harvested topics, most recently harvested first.
func (g *Garden) Herbarium(ctx context.Context) ([]domain.Topic, error) {
	ts, err := g.store.ListTopics(ctx, domain.StatusHarvested)
	if err != nil {
		return nil, err
	}
	sort.SliceStable(ts, func(i, j int) bool { return harvestedMillis(ts[i]) > harvestedMillis(ts[j]) })
	return ts, nil
}

// Patch is a partial update of a topic. Nil fields are left untouched.
type Patch struct {
	Title   *string
	Notes   *string
	Horizon *domain.Horizon
	// DueDate: "" clears it.
	DueDate *string
	// Folder: "" switches back to the scratch folder.
	Folder *string
	// StaleAfterMinutes: 0 or less resets to the horizon default.
	StaleAfterMinutes *int
}

// Update applies a patch. Editing a topic counts as tending it.
//
// Changing the folder starts a new Claude Code session: sessions are stored
// per working directory, so the old one could not be resumed from the new
// folder.
func (g *Garden) Update(ctx context.Context, id string, p Patch) (domain.Topic, error) {
	return g.mutate(ctx, id, "edited", func(t *domain.Topic, now time.Time) error {
		if t.Status != domain.StatusActive {
			return errors.New("only growing topics can be edited")
		}
		if p.Title != nil {
			title, err := domain.NormalizeTitle(*p.Title)
			if err != nil {
				return err
			}
			t.Title = title
		}
		if p.Notes != nil {
			t.Notes = *p.Notes
		}
		if p.Horizon != nil {
			if !p.Horizon.Valid() {
				return fmt.Errorf("invalid horizon %q", *p.Horizon)
			}
			t.Horizon = *p.Horizon
		}
		if p.DueDate != nil {
			if *p.DueDate == "" {
				t.DueDate = nil
			} else {
				if err := domain.ValidateDueDate(*p.DueDate); err != nil {
					return err
				}
				d := *p.DueDate
				t.DueDate = &d
			}
		}
		if p.Folder != nil {
			var next *string
			if f := strings.TrimSpace(*p.Folder); f != "" {
				next = &f
			}
			if !sameFolder(t.Folder, next) {
				t.Folder = next
				t.ClaudeSessionID = nil
				t.ClaudeSessionStarted = false
			}
		}
		if p.StaleAfterMinutes != nil {
			if *p.StaleAfterMinutes <= 0 {
				t.StaleAfterMinutes = nil
			} else {
				m := *p.StaleAfterMinutes
				t.StaleAfterMinutes = &m
			}
		}
		t.LastUserActivityAt = now
		return nil
	})
}

// Tend records a user interaction with the topic (opening it, typing in
// its terminal): its vigor goes back up.
func (g *Garden) Tend(ctx context.Context, id string) (domain.Topic, error) {
	return g.mutate(ctx, id, "", func(t *domain.Topic, now time.Time) error {
		t.LastUserActivityAt = now
		return nil
	})
}

// Snooze puts the topic to sleep (dormant) until the given time. A zero
// time wakes it up.
func (g *Garden) Snooze(ctx context.Context, id string, until time.Time) (domain.Topic, error) {
	return g.mutate(ctx, id, "snoozed", func(t *domain.Topic, now time.Time) error {
		if until.IsZero() || !until.After(now) {
			t.DormantUntil = nil
			return nil
		}
		u := until
		t.DormantUntil = &u
		return nil
	})
}

// Harvest marks a topic as done and moves it to the herbarium.
func (g *Garden) Harvest(ctx context.Context, id string) (domain.Topic, error) {
	return g.mutate(ctx, id, "harvested", func(t *domain.Topic, now time.Time) error {
		if t.Status != domain.StatusActive {
			return errors.New("topic is not growing")
		}
		t.Status = domain.StatusHarvested
		t.HarvestedAt = &now
		t.DormantUntil = nil
		t.ClaudeState = domain.ClaudeNone
		return nil
	})
}

// Replant brings a harvested topic back into the greenhouse.
func (g *Garden) Replant(ctx context.Context, id string) (domain.Topic, error) {
	return g.mutate(ctx, id, "replanted", func(t *domain.Topic, now time.Time) error {
		if t.Status != domain.StatusHarvested {
			return errors.New("only harvested topics can be replanted")
		}
		t.Status = domain.StatusActive
		t.HarvestedAt = nil
		t.LastUserActivityAt = now
		return nil
	})
}

// Purge removes a harvested topic from the herbarium and deletes its scratch
// folder. The caller must have asked the user for confirmation. Folders
// chosen by the user are never touched.
func (g *Garden) Purge(ctx context.Context, id string) error {
	_, err := g.mutate(ctx, id, "purged", func(t *domain.Topic, now time.Time) error {
		if t.Status != domain.StatusHarvested {
			return errors.New("only harvested topics can be purged")
		}
		if err := g.paths.RemoveScratchDir(t.ID); err != nil {
			return fmt.Errorf("remove scratch folder: %w", err)
		}
		t.Status = domain.StatusPurged
		t.Notes = ""
		return nil
	})
	return err
}

// EnsureSession gives a growing topic a Claude Code session id if it has
// none yet, and returns the topic.
func (g *Garden) EnsureSession(ctx context.Context, id string) (domain.Topic, error) {
	t, err := g.Get(ctx, id)
	if err != nil {
		return t, err
	}
	if t.Status != domain.StatusActive {
		return t, errors.New("topic is not growing")
	}
	if t.ClaudeSessionID != nil {
		return t, nil
	}
	return g.mutate(ctx, id, "", func(t *domain.Topic, now time.Time) error {
		if t.ClaudeSessionID == nil {
			sid := domain.NewID()
			t.ClaudeSessionID = &sid
			t.ClaudeSessionStarted = false
		}
		return nil
	})
}

// SessionLaunched records that Claude Code was started for the topic.
func (g *Garden) SessionLaunched(ctx context.Context, id string, resumed bool) error {
	_, err := g.mutate(ctx, id, "", func(t *domain.Topic, now time.Time) error {
		t.ClaudeSessionStarted = true
		return nil
	})
	if err == nil {
		mode := "new"
		if resumed {
			mode = "resume"
		}
		g.event(ctx, id, "session_launched", "", "", map[string]string{"mode": mode})
	}
	return err
}

// WorkDir returns the topic's working directory: its chosen folder, or its
// scratch folder (created on demand).
func (g *Garden) WorkDir(t domain.Topic) (string, error) {
	if t.Folder != nil {
		return *t.Folder, nil
	}
	return g.paths.EnsureScratchDir(t.ID)
}

// mutate runs a read-modify-write cycle on one topic.
func (g *Garden) mutate(ctx context.Context, id, eventKind string, fn func(*domain.Topic, time.Time) error) (domain.Topic, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	t, err := g.store.GetTopic(ctx, id)
	if err != nil {
		return t, err
	}
	now := g.clock.Now()
	if err := fn(&t, now); err != nil {
		return t, err
	}
	t.UpdatedAt = now
	if err := g.store.UpdateTopic(ctx, t); err != nil {
		return t, err
	}
	if eventKind != "" {
		g.event(ctx, t.ID, eventKind, "", "", nil)
	}
	g.pub.TopicsChanged()
	return t, nil
}

func (g *Garden) event(ctx context.Context, topicID, kind, from, to string, meta map[string]string) {
	err := g.store.AppendEvent(ctx, store.Event{
		TopicID: topicID, At: g.clock.Now(), Kind: kind, FromState: from, ToState: to, Meta: meta,
	})
	if err != nil {
		g.log.Warn("append event", "kind", kind, "err", err)
	}
}

func sameFolder(a, b *string) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func harvestedMillis(t domain.Topic) int64 {
	if t.HarvestedAt == nil {
		return 0
	}
	return t.HarvestedAt.UnixMilli()
}
