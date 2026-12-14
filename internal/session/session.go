// Package session connects topics to their Claude Code terminals: it starts
// or resumes a topic's session in the right folder, forwards input and
// counts typing as tending the topic.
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
	foreground string                        // topic the user is looking at, or ""
	states     map[string]domain.ClaudeState // last known, so typing stays cheap
	settling   map[string]*time.Timer        // pending checks for an interruption
	helpers    map[string]map[string]bool    // ids of the subagents at work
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
	return &Service{cfg: cfg, lastTend: map[string]time.Time{}, states: map[string]domain.ClaudeState{}, settling: map[string]*time.Timer{}, helpers: map[string]map[string]bool{}}
}

// Open makes sure the topic's Claude Code session runs, starting it (or
// resuming it) in the topic's folder if needed, and returns the terminal's
// state.
func (s *Service) Open(ctx context.Context, topicID string, cols, rows uint16) (term.Snapshot, error) {
	s.openMu.Lock()
	defer s.openMu.Unlock()
	return s.open(ctx, topicID, cols, rows)
}

// OpenNew starts a new conversation. The topic lets go of the previous one,
// which must have ended. Claude Code keeps it in its own history.
func (s *Service) OpenNew(ctx context.Context, topicID string, cols, rows uint16) (term.Snapshot, error) {
	s.openMu.Lock()
	defer s.openMu.Unlock()
	if s.cfg.Terminals.Running(topicID) {
		return term.Snapshot{}, errors.New("end the session first")
	}
	// Nothing is lost when Claude Code cannot be started at all.
	if _, err := s.cfg.Launcher.Command(claude.Options{SessionID: domain.NewID()}); err != nil {
		return term.Snapshot{}, err
	}
	if _, err := s.cfg.Garden.RenewSession(ctx, topicID); err != nil {
		return term.Snapshot{}, err
	}
	s.Forget(topicID)
	return s.open(ctx, topicID, cols, rows)
}

// open does the work of Open. s.openMu must be held.
func (s *Service) open(ctx context.Context, topicID string, cols, rows uint16) (term.Snapshot, error) {
	if s.cfg.Terminals.Running(topicID) {
		return s.cfg.Terminals.Snapshot(topicID), nil
	}
	t, err := s.cfg.Garden.EnsureSession(ctx, topicID)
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
	transcript := s.cfg.Transcript(*t.ClaudeSessionID)
	if transcript == claude.TranscriptEmpty {
		if t, err = s.cfg.Garden.RenewSession(ctx, topicID); err != nil {
			return term.Snapshot{}, err
		}
	}
	opts := claude.Options{
		SessionID: *t.ClaudeSessionID,
		Resume:    transcript == claude.TranscriptResumable,
		Env:       []string{claude.EnvTopicID + "=" + topicID},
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
	err = s.cfg.Terminals.Start(topicID, term.Spec{
		Path: l.Path, Args: l.Args, Env: l.Env, Dir: dir, Cols: cols, Rows: rows,
	})
	if err != nil {
		return term.Snapshot{}, err
	}
	s.cfg.Log.Info("claude session launched", "topic", topicID, "resume", opts.Resume)
	if err := s.cfg.Garden.SessionLaunched(ctx, topicID, opts.Resume); err != nil {
		s.cfg.Log.Warn("record session launch", "topic", topicID, "err", err)
	}
	s.tend(ctx, topicID, true)
	return s.cfg.Terminals.Snapshot(topicID), nil
}

// Snapshot returns the terminal's state without starting anything.
func (s *Service) Snapshot(topicID string) term.Snapshot {
	return s.cfg.Terminals.Snapshot(topicID)
}

// Input forwards keystrokes to the topic's terminal. Typing tends the topic
// and answers a waiting Claude; what the terminal emulator sends by itself
// does not count.
func (s *Service) Input(ctx context.Context, topicID string, data []byte) error {
	if err := s.cfg.Terminals.Write(topicID, data); err != nil {
		return err
	}
	if !isTyping(data) {
		return nil
	}
	s.tend(ctx, topicID, false)
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	if s.states[topicID] == domain.ClaudeWaitingInput {
		s.apply(ctx, topicID, domain.InputTyping)
	}
	if s.states[topicID] == domain.ClaudeRunning {
		if t := s.settling[topicID]; t != nil {
			t.Stop()
		}
		s.settling[topicID] = time.AfterFunc(s.cfg.SettleAfter, func() { s.settle(context.WithoutCancel(ctx), topicID) })
	}
	return nil
}

// settle notices that what the user typed stopped Claude (Esc, or a refused
// permission): no hook reports it.
func (s *Service) settle(ctx context.Context, topicID string) {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	delete(s.settling, topicID)
	if s.states[topicID] != domain.ClaudeRunning {
		return
	}
	if snap := s.cfg.Terminals.Snapshot(topicID); snap.Running && claude.AtRest(snap.Data) {
		s.apply(ctx, topicID, domain.InputInterrupt)
	}
}

// HookEvent applies what a session's hooks report. in may be "".
func (s *Service) HookEvent(ctx context.Context, topicID string, in domain.ClaudeInput, h domain.Helpers) {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	if !s.cfg.Terminals.Running(topicID) {
		return // a late event of a session that ended
	}
	s.setHelpers(topicID, h)
	if len(s.helpers[topicID]) > 0 {
		if in == domain.InputStop {
			in = domain.InputDelegated
		}
		// One helper waits for the user while Claude hears from another: the
		// question is still there.
		if s.states[topicID] == domain.ClaudeWaitingInput && (in == domain.InputDelegated || in == domain.InputPrompt) {
			return
		}
	}
	if in != "" {
		s.apply(ctx, topicID, in)
	}
}

// Helpers returns how many subagents work for the topic's session.
func (s *Service) Helpers(topicID string) int {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	return len(s.helpers[topicID])
}

// setHelpers updates the subagents at work. s.stateMu must be held.
func (s *Service) setHelpers(topicID string, h domain.Helpers) {
	before := len(s.helpers[topicID])
	if h.Known {
		delete(s.helpers, topicID)
	}
	for _, id := range append(slices.Clone(h.Running), h.Started) {
		if id == "" {
			continue
		}
		if s.helpers[topicID] == nil {
			s.helpers[topicID] = map[string]bool{}
		}
		s.helpers[topicID][id] = true
	}
	delete(s.helpers[topicID], h.Stopped)
	if len(s.helpers[topicID]) != before && s.cfg.HelpersChanged != nil {
		s.cfg.HelpersChanged()
	}
}

// Exited records that the topic's process ended.
func (s *Service) Exited(ctx context.Context, topicID string) {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	s.setHelpers(topicID, domain.Helpers{Known: true})
	s.apply(ctx, topicID, domain.InputExit)
}

// SetForeground tells which topic the user is looking at ("" for none).
// Looking at a topic reads what Claude finished there.
func (s *Service) SetForeground(ctx context.Context, topicID string) {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	if s.foreground == topicID {
		return
	}
	s.foreground = topicID
	if topicID != "" {
		s.apply(ctx, topicID, domain.InputFocus)
	}
}

// Foreground returns the topic the user is looking at, or "".
func (s *Service) Foreground() string {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	return s.foreground
}

// apply feeds the topic's state machine. s.stateMu must be held.
func (s *Service) apply(ctx context.Context, topicID string, in domain.ClaudeInput) {
	state, err := s.cfg.Garden.ClaudeInput(context.WithoutCancel(ctx), topicID, in, s.foreground == topicID)
	if err != nil {
		s.cfg.Log.Warn("update claude state", "topic", topicID, "input", string(in), "err", err)
		return
	}
	if state == domain.ClaudeNone {
		delete(s.states, topicID)
	} else {
		s.states[topicID] = state
	}
}

// Resize sets the terminal size.
func (s *Service) Resize(topicID string, cols, rows uint16) error {
	err := s.cfg.Terminals.Resize(topicID, cols, rows)
	if errors.Is(err, term.ErrNotRunning) {
		return nil // nothing to resize; the next Open passes the size
	}
	return err
}

// Running reports whether the topic's session is alive.
func (s *Service) Running(topicID string) bool { return s.cfg.Terminals.Running(topicID) }

// Stop ends the topic's Claude Code process. Its output stays visible.
func (s *Service) Stop(topicID string) {
	s.cfg.Terminals.Stop(topicID, s.cfg.StopGrace)
}

// Forget ends the process and drops the terminal's output (purge).
func (s *Service) Forget(topicID string) {
	s.cfg.Terminals.Forget(topicID, s.cfg.StopGrace)
	s.tendMu.Lock()
	delete(s.lastTend, topicID)
	s.tendMu.Unlock()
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
