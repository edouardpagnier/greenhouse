// Package garden is Greenhouse's application core: it plants, tends,
// harvests and purges topics. It depends on the store and on small
// interfaces, never on the UI framework or the platform.
package garden

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/edouardpagnier/greenhouse/internal/clock"
	"github.com/edouardpagnier/greenhouse/internal/domain"
	"github.com/edouardpagnier/greenhouse/internal/paths"
	"github.com/edouardpagnier/greenhouse/internal/prefs"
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

// Plant creates a new topic (a seed) in the last greenhouse chosen.
func (g *Garden) Plant(ctx context.Context, title string, horizon domain.Horizon) (domain.Topic, error) {
	return g.PlantIn(ctx, "", title, horizon)
}

// PlantIn creates a new topic in a greenhouse, which becomes the last one
// chosen. "" means the current one.
func (g *Garden) PlantIn(ctx context.Context, greenhouseID, title string, horizon domain.Horizon) (domain.Topic, error) {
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
	if err := t.PlanNext(string(horizon), now); err != nil {
		return domain.Topic{}, err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	hs, err := g.store.ListGreenhouses(ctx)
	if err != nil {
		return domain.Topic{}, err
	}
	if greenhouseID == "" {
		c, err := g.choice(ctx, hs)
		if err != nil {
			return domain.Topic{}, err
		}
		greenhouseID = c.PlantIn
	} else if find(hs, greenhouseID) < 0 {
		return domain.Topic{}, domain.ErrNoGreenhouse
	}
	t.GreenhouseID = greenhouseID
	if err := g.store.CreateTopic(ctx, t); err != nil {
		return domain.Topic{}, err
	}
	if err := g.store.SetSetting(ctx, keyPlantIn, greenhouseID); err != nil {
		g.log.Warn("remember greenhouse", "err", err)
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
	Title *string
	Notes *string
	// DueDate: "" clears it.
	DueDate *string
	// Folder: "" switches back to the scratch folder.
	Folder *string
	// StaleAfterMinutes: 0 or less resets to the horizon default.
	StaleAfterMinutes *int
	// GreenhouseID moves the topic.
	GreenhouseID *string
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
		if p.DueDate != nil {
			if *p.DueDate == "" {
				t.DueDate = nil
			} else {
				if err := domain.ValidateDueDate(*p.DueDate); err != nil {
					return err
				}
				d := *p.DueDate
				if t.DueDate == nil || *t.DueDate != d {
					t.PlannedAt = nil // decided without knowing this date
				}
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
				// The sessions belong to the old folder.
				if err := g.store.DeleteSessions(ctx, t.ID); err != nil {
					return err
				}
				t.ClaudeState = domain.ClaudeNone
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
		if p.GreenhouseID != nil {
			hs, err := g.store.ListGreenhouses(ctx)
			if err != nil {
				return err
			}
			if find(hs, *p.GreenhouseID) < 0 {
				return domain.ErrNoGreenhouse
			}
			t.GreenhouseID = *p.GreenhouseID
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

// PlanNext sets the next time the user works on the topic, see
// domain.Topic.PlanNext. Deciding it counts as tending the topic.
func (g *Garden) PlanNext(ctx context.Context, id, next string) (domain.Topic, error) {
	return g.planNext(ctx, id, func(*domain.Topic, time.Time) (string, error) { return next, nil })
}

// DoneForToday leaves the topic until the next time, see
// domain.Topic.AfterToday.
func (g *Garden) DoneForToday(ctx context.Context, id string) (domain.Topic, error) {
	return g.planNext(ctx, id, func(t *domain.Topic, now time.Time) (string, error) {
		days, err := g.workDays(ctx, t.GreenhouseID)
		return t.AfterToday(now, days), err
	})
}

func (g *Garden) planNext(ctx context.Context, id string, next func(*domain.Topic, time.Time) (string, error)) (domain.Topic, error) {
	return g.mutate(ctx, id, "planned", func(t *domain.Topic, now time.Time) error {
		if t.Status != domain.StatusActive {
			return errors.New("only growing topics can be planned")
		}
		day, err := next(t, now)
		if err != nil {
			return err
		}
		t.LastUserActivityAt = now
		return t.PlanNext(day, now)
	})
}

// SuggestFirst proposes a day to start a topic that has a due date.
func (g *Garden) SuggestFirst(ctx context.Context, id string) (string, error) {
	t, err := g.store.GetTopic(ctx, id)
	if err != nil {
		return "", err
	}
	days, err := g.workDays(ctx, t.GreenhouseID)
	return domain.SuggestNext(t.DueDate, g.clock.Now(), days, true), err
}

// workDays are the days of a greenhouse's own schedule, or weekdays.
func (g *Garden) workDays(ctx context.Context, greenhouseID string) ([]time.Weekday, error) {
	hs, err := g.store.ListGreenhouses(ctx)
	if err != nil {
		return nil, err
	}
	if i := find(hs, greenhouseID); i >= 0 && hs[i].Schedule != nil && len(hs[i].Schedule.Days) > 0 {
		return hs[i].Schedule.Days, nil
	}
	return domain.Weekdays, nil
}

// Snooze silences the topic's reminders until the given time; a zero time
// ends it. Either way the user took care of the topic.
func (g *Garden) Snooze(ctx context.Context, id string, until time.Time) (domain.Topic, error) {
	return g.mutate(ctx, id, "snoozed", func(t *domain.Topic, now time.Time) error {
		t.LastUserActivityAt = now
		if until.IsZero() || !until.After(now) {
			t.DormantUntil = nil
			return nil
		}
		u := until
		t.DormantUntil = &u
		return nil
	})
}

// Restore puts back what the user decides about a growing topic, as it was in
// before: title, notes, greenhouse, due date and planning. It undoes a change.
func (g *Garden) Restore(ctx context.Context, before domain.Topic) (domain.Topic, error) {
	return g.mutate(ctx, before.ID, "restored", func(t *domain.Topic, now time.Time) error {
		if t.Status != domain.StatusActive {
			return errors.New("topic is not growing")
		}
		t.Title, t.Notes, t.GreenhouseID, t.DueDate = before.Title, before.Notes, before.GreenhouseID, before.DueDate
		t.Horizon, t.NextDate, t.PlannedAt, t.DormantUntil = before.Horizon, before.NextDate, before.PlannedAt, before.DormantUntil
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
		return g.quietSessions(ctx, t.ID)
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
// folder, recordings and kept files. The caller must have asked the user for confirmation. Folders
// chosen by the user are never touched.
func (g *Garden) Purge(ctx context.Context, id string) error {
	_, err := g.mutate(ctx, id, "purged", func(t *domain.Topic, now time.Time) error {
		if t.Status != domain.StatusHarvested {
			return errors.New("only harvested topics can be purged")
		}
		return g.purge(ctx, t)
	})
	return err
}

// purge deletes what Greenhouse holds about a topic, except its row.
func (g *Garden) purge(ctx context.Context, t *domain.Topic) error {
	if err := g.paths.RemoveScratchDir(t.ID); err != nil {
		return fmt.Errorf("remove scratch folder: %w", err)
	}
	if err := g.paths.RemoveMeetings(t.ID); err != nil {
		return fmt.Errorf("remove recordings: %w", err)
	}
	if err := g.store.DeleteMeetingsOf(ctx, t.ID); err != nil {
		return err
	}
	if err := g.paths.RemoveFiles(t.ID); err != nil {
		return fmt.Errorf("remove kept files: %w", err)
	}
	if err := g.store.DeleteTopicFiles(ctx, t.ID); err != nil {
		return err
	}
	if err := g.store.DeleteCuttingsOf(ctx, t.ID); err != nil {
		return err
	}
	if err := g.store.DeleteSessions(ctx, t.ID); err != nil {
		return err
	}
	t.Status = domain.StatusPurged
	t.ClaudeState = domain.ClaudeNone
	t.Notes = ""
	return nil
}

// MaxSessions bounds the sessions of a topic.
const MaxSessions = 6

// ErrTooManySessions means that the topic has MaxSessions already.
var ErrTooManySessions = errors.New("a topic has 6 sessions at most: close one first")

// Session returns a session of a growing topic. The first session of a topic,
// whose id is the topic's, is created when it does not exist.
func (g *Garden) Session(ctx context.Context, id string) (domain.Session, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	ss, err := g.store.Session(ctx, id)
	if errors.Is(err, store.ErrNoSession) {
		ss = domain.Session{ID: id, TopicID: id, ClaudeSessionID: domain.NewID(), ClaudeState: domain.ClaudeNone, CreatedAt: g.clock.Now()}
		if t, terr := g.store.GetTopic(ctx, id); terr != nil || t.Status != domain.StatusActive {
			return ss, store.ErrNoSession
		}
		err = g.store.SaveSession(ctx, ss)
		return ss, err
	}
	if err != nil {
		return ss, err
	}
	if t, err := g.store.GetTopic(ctx, ss.TopicID); err != nil || t.Status != domain.StatusActive {
		return ss, errors.New("topic is not growing")
	}
	return ss, nil
}

// Sessions returns the sessions of a topic, oldest first.
func (g *Garden) Sessions(ctx context.Context, topicID string) ([]domain.Session, error) {
	return g.store.Sessions(ctx, topicID)
}

// AllSessions returns the sessions of every topic.
func (g *Garden) AllSessions(ctx context.Context) ([]domain.Session, error) {
	return g.store.AllSessions(ctx)
}

// AddSession gives a growing topic one more session, not started yet.
func (g *Garden) AddSession(ctx context.Context, topicID string) (domain.Session, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	t, err := g.store.GetTopic(ctx, topicID)
	if err != nil {
		return domain.Session{}, err
	}
	if t.Status != domain.StatusActive {
		return domain.Session{}, errors.New("topic is not growing")
	}
	all, err := g.store.Sessions(ctx, topicID)
	if err != nil {
		return domain.Session{}, err
	}
	if len(all) >= MaxSessions {
		return domain.Session{}, ErrTooManySessions
	}
	now := g.clock.Now()
	// The first session always comes first, even when it was never started.
	if len(all) == 0 {
		first := domain.Session{ID: topicID, TopicID: topicID, ClaudeSessionID: domain.NewID(), ClaudeState: domain.ClaudeNone, CreatedAt: now.Add(-time.Millisecond)}
		if err := g.store.SaveSession(ctx, first); err != nil {
			return domain.Session{}, err
		}
	}
	ss := domain.Session{ID: domain.NewID(), TopicID: topicID, ClaudeSessionID: domain.NewID(), ClaudeState: domain.ClaudeNone, CreatedAt: now}
	if err := g.store.SaveSession(ctx, ss); err != nil {
		return domain.Session{}, err
	}
	g.event(ctx, topicID, "session_added", "", "", map[string]string{"session": ss.ID})
	g.pub.TopicsChanged()
	return ss, nil
}

// CloseSession removes a session from its topic. Claude Code keeps the
// conversation in its own history.
func (g *Garden) CloseSession(ctx context.Context, id string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	ss, err := g.store.Session(ctx, id)
	if err != nil {
		return err
	}
	if err := g.store.DeleteSession(ctx, id); err != nil {
		return err
	}
	g.event(ctx, ss.TopicID, "session_closed", "", "", map[string]string{"session": id})
	return g.settleTopic(ctx, ss.TopicID, domain.InputExit)
}

// RenewSession gives a session a new Claude Code session id, for when the
// current one can be neither resumed nor created, or the user starts again.
func (g *Garden) RenewSession(ctx context.Context, id string) (domain.Session, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	ss, err := g.store.Session(ctx, id)
	if err != nil {
		return ss, err
	}
	ss.ClaudeSessionID = domain.NewID()
	if err := g.store.SaveSession(ctx, ss); err != nil {
		return ss, err
	}
	g.event(ctx, ss.TopicID, "session_renewed", "", "", map[string]string{"session": id})
	return ss, nil
}

// SessionLaunched records that Claude Code was started for a session.
func (g *Garden) SessionLaunched(ctx context.Context, ss domain.Session, resumed bool) {
	mode := "new"
	if resumed {
		mode = "resume"
	}
	g.event(ctx, ss.TopicID, "session_launched", "", "", map[string]string{"mode": mode, "session": ss.ID})
}

// ClaudeInput feeds the state machine of a Claude Code session and returns the
// resulting state. Transitions are written to the journal, never with prompt
// contents. Topics that are not growing have no session: late events are
// ignored.
func (g *Garden) ClaudeInput(ctx context.Context, id string, in domain.ClaudeInput, foreground bool) (domain.ClaudeState, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	ss, err := g.store.Session(ctx, id)
	if err != nil {
		return domain.ClaudeNone, err
	}
	t, err := g.store.GetTopic(ctx, ss.TopicID)
	if err != nil {
		return domain.ClaudeNone, err
	}
	if t.Status != domain.StatusActive {
		return ss.ClaudeState, nil
	}
	from, to := ss.ClaudeState, domain.NextClaudeState(ss.ClaudeState, in, foreground)
	if from == to {
		return from, nil
	}
	ss.ClaudeState = to
	if err := g.store.SaveSession(ctx, ss); err != nil {
		return from, err
	}
	g.event(ctx, t.ID, "claude_state", string(from), string(to), map[string]string{"input": string(in), "session": id})
	return to, g.settleTopic(ctx, t.ID, in)
}

// settleTopic gives the topic the most pressing state of its sessions. g.mu
// must be held.
func (g *Garden) settleTopic(ctx context.Context, topicID string, in domain.ClaudeInput) error {
	t, err := g.store.GetTopic(ctx, topicID)
	if err != nil {
		return err
	}
	all, err := g.store.Sessions(ctx, topicID)
	if err != nil {
		return err
	}
	state := domain.TopicState(all)
	if t.Status != domain.StatusActive {
		state = domain.ClaudeNone
	}
	now := g.clock.Now()
	if in != domain.InputTyping && in != domain.InputFocus { // those come from the user
		t.LastClaudeEventAt = &now
	}
	t.ClaudeState = state
	t.UpdatedAt = now
	if err := g.store.UpdateTopic(ctx, t); err != nil {
		return err
	}
	g.pub.TopicsChanged()
	return nil
}

// quietSessions sets the state of a topic's sessions to none: their processes
// end.
func (g *Garden) quietSessions(ctx context.Context, topicID string) error {
	all, err := g.store.Sessions(ctx, topicID)
	if err != nil {
		return err
	}
	for _, ss := range all {
		ss.ClaudeState = domain.ClaudeNone
		if err := g.store.SaveSession(ctx, ss); err != nil {
			return err
		}
	}
	return nil
}

// ResetClaudeStates clears the states left by a previous run (after a crash,
// say): sessions never outlive the app.
func (g *Garden) ResetClaudeStates(ctx context.Context) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	all, err := g.store.AllSessions(ctx)
	if err != nil {
		return err
	}
	for _, ss := range all {
		if ss.ClaudeState != domain.ClaudeNone {
			ss.ClaudeState = domain.ClaudeNone
			if err := g.store.SaveSession(ctx, ss); err != nil {
				return err
			}
		}
	}
	ts, err := g.store.ListTopics(ctx, domain.StatusActive)
	if err != nil {
		return err
	}
	for _, t := range ts {
		if t.ClaudeState != domain.ClaudeNone {
			if err := g.settleTopic(ctx, t.ID, domain.InputExit); err != nil {
				return err
			}
		}
	}
	return nil
}

// HasBud reports whether Claude has something for the user in any growing
// topic.
func (g *Garden) HasBud(ctx context.Context) (bool, error) {
	ts, err := g.Active(ctx)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(ts, domain.Topic.HasBud), nil
}

// Prefs returns the user's preferences, or the defaults.
func (g *Garden) Prefs(ctx context.Context) prefs.Prefs {
	p := prefs.Default() // values absent from the stored JSON keep these
	if _, err := g.store.GetSetting(ctx, prefs.Key, &p); err != nil {
		g.log.Warn("read preferences", "err", err)
		return prefs.Unreadable()
	}
	return p.Sanitized()
}

// SavePrefs stores the user's preferences if they are valid.
func (g *Garden) SavePrefs(ctx context.Context, p prefs.Prefs) error {
	if err := p.Validate(); err != nil {
		return err
	}
	if err := g.store.SetSetting(ctx, prefs.Key, p); err != nil {
		return err
	}
	g.pub.TopicsChanged() // delays change how plants look
	return nil
}

// MarkNotified records that the user was told about the state identified by
// key, so that they are not told again.
func (g *Garden) MarkNotified(ctx context.Context, id, key, reason string) error {
	_, err := g.mutate(ctx, id, "", func(t *domain.Topic, now time.Time) error {
		t.LastNotifiedKey = &key
		t.LastNotifiedAt = &now
		return nil
	})
	if err == nil {
		g.event(ctx, id, "notified", "", "", map[string]string{"reason": reason})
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
