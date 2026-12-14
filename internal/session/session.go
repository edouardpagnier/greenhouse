// Package session connects topics to their Claude Code terminals: it starts
// or resumes a session in the topic's folder, forwards input and counts typing
// as tending the topic. A topic may have several sessions; each one is known
// by its own id, the first one by the topic's.
package session

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/edouardpagnier/greenhouse/internal/claude"
	"github.com/edouardpagnier/greenhouse/internal/clock"
	"github.com/edouardpagnier/greenhouse/internal/domain"
	"github.com/edouardpagnier/greenhouse/internal/garden"
	"github.com/edouardpagnier/greenhouse/internal/store"
	"github.com/edouardpagnier/greenhouse/internal/term"
)

// Terminals is the part of term.Manager the service uses.
type Terminals interface {
	Start(key string, spec term.Spec) error
	Write(key string, p []byte) error
	Resize(key string, cols, rows uint16) error
	Snapshot(key string) term.Snapshot
	Running(key string) bool
	Stop(key string, grace time.Duration)
	Forget(key string, grace time.Duration)
}

// Launcher builds the Claude Code command line.
type Launcher interface {
	Command(o claude.Options) (claude.Launch, error)
}

// Hooks provides what a session needs to report its state back to
// Greenhouse (see hooks.Injector). Nil means no hooks.
type Hooks interface {
	// Settings returns the path of the --settings file and the extra
	// environment variables for a topic's session.
	Settings(topicID string) (path string, env []string, err error)
	// Tools returns the path of the --mcp-config file that gives the session
	// Greenhouse's tools.
	Tools(topicID string) (path string, err error)
}

// Config wires a Service.
type Config struct {
	Garden    *garden.Garden
	Terminals Terminals
	Launcher  Launcher
	Hooks     Hooks
	// SystemPrompt returns what to add to the system prompt, or "". Optional.
	SystemPrompt func(context.Context) string
	// HelpersChanged is called when a topic has more or fewer helpers at work.
	// Optional.
	HelpersChanged func()
	// Transcript tells what Claude Code has stored for a session id (see
	// claude.FindTranscript).
	Transcript func(sessionID string) claude.Transcript
	Clock      clock.Clock
	// TendEvery debounces "typing tends the topic". Default 30s.
	TendEvery time.Duration
	// StopGrace is how long a session gets to exit after SIGHUP. Default 3s.
	StopGrace time.Duration
	// SettleAfter is how long after the last key Claude is checked for an
	// interruption. Default 2s.
	SettleAfter time.Duration
	Log         *slog.Logger
}

// Service manages the Claude Code sessions of topics.
type Service struct {
	cfg Config

	openMu sync.Mutex // serialises Open so a double click starts one process

	tendMu   sync.Mutex
	lastTend map[string]time.Time

	// stateMu makes "is it in the foreground?" and the resulting transition
	// one step: otherwise a topic focused just as Claude finishes could keep
	// an unread bud under the user's eyes.
	stateMu    sync.Mutex
	foreground string                        // session the user is looking at, or ""
	shown      string                        // its topic
	states     map[string]domain.ClaudeState // last known, so typing stays cheap
	settling   map[string]*time.Timer        // pending checks for an interruption
	helpers    map[string]map[string]bool    // ids of the subagents at work
	topics     map[string]string             // topic of each session launched
}

// New returns a Service.
func New(cfg Config) *Service {
	if cfg.TendEvery == 0 {
		cfg.TendEvery = 30 * time.Second
	}
	if cfg.StopGrace == 0 {
		cfg.StopGrace = 3 * time.Second
	}
	if cfg.SettleAfter == 0 {
		cfg.SettleAfter = 2 * time.Second
	}
	if cfg.Clock == nil {
		cfg.Clock = clock.Real{}
	}
	if cfg.Log == nil {
		cfg.Log = slog.Default()
	}
	return &Service{cfg: cfg, lastTend: map[string]time.Time{}, states: map[string]domain.ClaudeState{}, settling: map[string]*time.Timer{}, helpers: map[string]map[string]bool{}, topics: map[string]string{}}
}

// Open makes sure a Claude Code session runs, starting it (or resuming it) in
// its topic's folder if needed, and returns the terminal's state. id is the
// session's: the topic's for its first one.
func (s *Service) Open(ctx context.Context, id string, cols, rows uint16) (term.Snapshot, error) {
	s.openMu.Lock()
	defer s.openMu.Unlock()
	return s.open(ctx, id, cols, rows)
}

// OpenNew starts a new conversation in a session, which lets go of the
// previous one. That one must have ended. Claude Code keeps it in its own
// history.
func (s *Service) OpenNew(ctx context.Context, id string, cols, rows uint16) (term.Snapshot, error) {
	s.openMu.Lock()
	defer s.openMu.Unlock()
	if s.cfg.Terminals.Running(id) {
		return term.Snapshot{}, errors.New("end the session first")
	}
	// Nothing is lost when Claude Code cannot be started at all.
	if _, err := s.cfg.Launcher.Command(claude.Options{SessionID: domain.NewID()}); err != nil {
		return term.Snapshot{}, err
	}
	if _, err := s.cfg.Garden.Session(ctx, id); err != nil {
		return term.Snapshot{}, err
	}
	if _, err := s.cfg.Garden.RenewSession(ctx, id); err != nil {
		return term.Snapshot{}, err
	}
	s.Forget(id)
	return s.open(ctx, id, cols, rows)
}

// open does the work of Open. s.openMu must be held.
func (s *Service) open(ctx context.Context, id string, cols, rows uint16) (term.Snapshot, error) {
	if s.cfg.Terminals.Running(id) {
		return s.cfg.Terminals.Snapshot(id), nil
	}
	ss, err := s.cfg.Garden.Session(ctx, id)
	if err != nil {
		return term.Snapshot{}, err
	}
	topicID := ss.TopicID
	t, err := s.cfg.Garden.Get(ctx, topicID)
	if err != nil {
		return term.Snapshot{}, err
	}
	dir, err := s.cfg.Garden.WorkDir(t)
	if err != nil {
		return term.Snapshot{}, err
	}
	// Resume only a real conversation. A session closed before the first
	// prompt leaves nothing to resume: start again, with a new id if Claude
	// Code considers this one taken.
	transcript := s.cfg.Transcript(ss.ClaudeSessionID)
	if transcript == claude.TranscriptEmpty {
		if ss, err = s.cfg.Garden.RenewSession(ctx, id); err != nil {
			return term.Snapshot{}, err
		}
	}
	opts := claude.Options{
		SessionID: ss.ClaudeSessionID,
		Resume:    transcript == claude.TranscriptResumable,
		Env:       []string{claude.EnvTopicID + "=" + topicID, claude.EnvSessionID + "=" + id},
	}
	if s.cfg.SystemPrompt != nil {
		opts.SystemPrompt = s.cfg.SystemPrompt(ctx)
	}
	if s.cfg.Hooks != nil {
		path, env, err := s.cfg.Hooks.Settings(topicID)
		if err != nil {
			return term.Snapshot{}, err
		}
		opts.SettingsPath = path
		opts.Env = append(opts.Env, env...)
		if opts.MCPConfigPath, err = s.cfg.Hooks.Tools(topicID); err != nil {
			return term.Snapshot{}, err
		}
	}
	l, err := s.cfg.Launcher.Command(opts)
	if err != nil {
		return term.Snapshot{}, err
	}
	s.stateMu.Lock()
	s.topics[id] = topicID
	s.stateMu.Unlock()
	err = s.cfg.Terminals.Start(id, term.Spec{
		Path: l.Path, Args: l.Args, Env: l.Env, Dir: dir, Cols: cols, Rows: rows,
	})
	if err != nil {
		return term.Snapshot{}, err
	}
	s.cfg.Log.Info("claude session launched", "topic", topicID, "session", id, "resume", opts.Resume)
	s.cfg.Garden.SessionLaunched(ctx, ss, opts.Resume)
	s.tend(ctx, topicID, true)
	return s.cfg.Terminals.Snapshot(id), nil
}

// Snapshot returns the terminal's state without starting anything.
func (s *Service) Snapshot(id string) term.Snapshot {
	return s.cfg.Terminals.Snapshot(id)
}

// topic returns the topic of a session launched, or "".
func (s *Service) topic(id string) string {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	return s.topics[id]
}

// TopicOf returns the topic of a session that was launched, or "".
func (s *Service) TopicOf(id string) string { return s.topic(id) }

// Input forwards keystrokes to a session's terminal. Typing tends the topic
// and answers a waiting Claude; what the terminal emulator sends by itself
// does not count.
func (s *Service) Input(ctx context.Context, id string, data []byte) error {
	if err := s.cfg.Terminals.Write(id, data); err != nil {
		return err
	}
	if !isTyping(data) {
		return nil
	}
	if topicID := s.topic(id); topicID != "" {
		s.tend(ctx, topicID, false)
	}
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	if s.states[id] == domain.ClaudeWaitingInput {
		s.apply(ctx, id, domain.InputTyping)
	}
	if s.states[id] == domain.ClaudeRunning {
		if t := s.settling[id]; t != nil {
			t.Stop()
		}
		s.settling[id] = time.AfterFunc(s.cfg.SettleAfter, func() { s.settle(context.WithoutCancel(ctx), id) })
	}
	return nil
}

// settle notices that what the user typed stopped Claude (Esc, or a refused
// permission): no hook reports it.
func (s *Service) settle(ctx context.Context, id string) {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	delete(s.settling, id)
	if s.states[id] != domain.ClaudeRunning {
		return
	}
	if snap := s.cfg.Terminals.Snapshot(id); snap.Running && claude.AtRest(snap.Data) {
		s.apply(ctx, id, domain.InputInterrupt)
	}
}

// HookEvent applies what a session's hooks report. in may be "". The session
// must be one of the topic's.
func (s *Service) HookEvent(ctx context.Context, topicID, id string, in domain.ClaudeInput, h domain.Helpers) {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	if s.topics[id] != topicID || !s.cfg.Terminals.Running(id) {
		return // a late event of a session that ended
	}
	s.setHelpers(id, h)
	if len(s.helpers[id]) > 0 {
		if in == domain.InputStop {
			in = domain.InputDelegated
		}
		// One helper waits for the user while Claude hears from another: the
		// question is still there.
		if s.states[id] == domain.ClaudeWaitingInput && (in == domain.InputDelegated || in == domain.InputPrompt) {
			return
		}
	}
	if in != "" {
		s.apply(ctx, id, in)
	}
}

// Helpers returns how many subagents work for a session.
func (s *Service) Helpers(id string) int {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	return len(s.helpers[id])
}

// TopicHelpers returns how many subagents work for the sessions of a topic.
func (s *Service) TopicHelpers(topicID string) int {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	n := 0
	for id, t := range s.topics {
		if t == topicID {
			n += len(s.helpers[id])
		}
	}
	return n
}

// setHelpers updates the subagents at work. s.stateMu must be held.
func (s *Service) setHelpers(id string, h domain.Helpers) {
	before := len(s.helpers[id])
	if h.Known {
		delete(s.helpers, id)
	}
	for _, helper := range append(slices.Clone(h.Running), h.Started) {
		if helper == "" {
			continue
		}
		if s.helpers[id] == nil {
			s.helpers[id] = map[string]bool{}
		}
		s.helpers[id][helper] = true
	}
	delete(s.helpers[id], h.Stopped)
	if len(s.helpers[id]) != before && s.cfg.HelpersChanged != nil {
		s.cfg.HelpersChanged()
	}
}

// Exited records that a session's process ended.
func (s *Service) Exited(ctx context.Context, id string) {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	if _, ok := s.topics[id]; !ok {
		return // closed
	}
	s.setHelpers(id, domain.Helpers{Known: true})
	s.apply(ctx, id, domain.InputExit)
}

// SetForeground tells which topic, and which of its sessions, the user is
// looking at ("" for none). Looking at a session reads what Claude finished
// there.
func (s *Service) SetForeground(ctx context.Context, topicID, id string) {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	if topicID == "" {
		id = ""
	}
	s.shown = topicID
	if s.foreground == id {
		return
	}
	s.foreground = id
	if id != "" {
		s.apply(ctx, id, domain.InputFocus)
	}
}

// Foreground returns the topic the user is looking at, or "".
func (s *Service) Foreground() string {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	return s.shown
}

// apply feeds a session's state machine. s.stateMu must be held.
func (s *Service) apply(ctx context.Context, id string, in domain.ClaudeInput) {
	state, err := s.cfg.Garden.ClaudeInput(context.WithoutCancel(ctx), id, in, s.foreground == id)
	if errors.Is(err, store.ErrNoSession) {
		return // not started, or closed
	}
	if err != nil {
		s.cfg.Log.Warn("update claude state", "session", id, "input", string(in), "err", err)
		return
	}
	if state == domain.ClaudeNone {
		delete(s.states, id)
	} else {
		s.states[id] = state
	}
}

// Resize sets the terminal size.
func (s *Service) Resize(id string, cols, rows uint16) error {
	err := s.cfg.Terminals.Resize(id, cols, rows)
	if errors.Is(err, term.ErrNotRunning) {
		return nil // nothing to resize; the next Open passes the size
	}
	return err
}

// Running reports whether a session is alive.
func (s *Service) Running(id string) bool { return s.cfg.Terminals.Running(id) }

// Stop ends a session's Claude Code process. Its output stays visible.
func (s *Service) Stop(id string) {
	s.cfg.Terminals.Stop(id, s.cfg.StopGrace)
}

// Forget ends the process and drops the terminal's output.
func (s *Service) Forget(id string) {
	s.cfg.Terminals.Forget(id, s.cfg.StopGrace)
}

// Close ends a session and removes it from its topic. Claude Code keeps the
// conversation in its own history.
func (s *Service) Close(ctx context.Context, id string) error {
	s.openMu.Lock()
	defer s.openMu.Unlock()
	if err := s.cfg.Garden.CloseSession(ctx, id); err != nil {
		return err
	}
	s.stateMu.Lock()
	if t := s.settling[id]; t != nil {
		t.Stop()
	}
	delete(s.settling, id)
	delete(s.states, id)
	delete(s.topics, id) // its exit is no news
	if s.foreground == id {
		s.foreground = ""
	}
	s.setHelpers(id, domain.Helpers{Known: true})
	s.stateMu.Unlock()
	s.Forget(id)
	return nil
}

// StopTopic ends the processes of a topic's sessions.
func (s *Service) StopTopic(ctx context.Context, topicID string) {
	for _, id := range s.ids(ctx, topicID) {
		s.Stop(id)
	}
}

// ForgetTopic ends the processes of a topic's sessions and drops their output.
func (s *Service) ForgetTopic(ctx context.Context, topicID string, ids []string) {
	for _, id := range append(ids, s.ids(ctx, topicID)...) {
		s.Forget(id)
	}
	s.tendMu.Lock()
	delete(s.lastTend, topicID)
	s.tendMu.Unlock()
}

// ids returns the sessions of a topic: those launched and those stored.
func (s *Service) ids(ctx context.Context, topicID string) []string {
	var out []string
	s.stateMu.Lock()
	for id, t := range s.topics {
		if t == topicID {
			out = append(out, id)
		}
	}
	s.stateMu.Unlock()
	all, _ := s.cfg.Garden.Sessions(ctx, topicID)
	for _, ss := range all {
		if !slices.Contains(out, ss.ID) {
			out = append(out, ss.ID)
		}
	}
	return out
}

// tend records an interaction, at most once per TendEvery unless forced.
func (s *Service) tend(ctx context.Context, topicID string, force bool) {
	now := s.cfg.Clock.Now()
	s.tendMu.Lock()
	last, seen := s.lastTend[topicID]
	due := force || !seen || now.Sub(last) >= s.cfg.TendEvery
	if due {
		s.lastTend[topicID] = now
	}
	s.tendMu.Unlock()
	if !due {
		return
	}
	if _, err := s.cfg.Garden.Tend(context.WithoutCancel(ctx), topicID); err != nil {
		s.cfg.Log.Warn("tend topic", "topic", topicID, "err", err)
	}
}
