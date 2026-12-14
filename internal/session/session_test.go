package session

import (
	"context"
	"os"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/edouardpagnier/greenhouse/internal/claude"
	"github.com/edouardpagnier/greenhouse/internal/clock"
	"github.com/edouardpagnier/greenhouse/internal/domain"
	"github.com/edouardpagnier/greenhouse/internal/garden"
	"github.com/edouardpagnier/greenhouse/internal/paths"
	"github.com/edouardpagnier/greenhouse/internal/store"
	"github.com/edouardpagnier/greenhouse/internal/term"
)

type fakeTerms struct {
	mu      sync.Mutex
	started []term.Spec
	running map[string]bool
	written []byte
	stopped []string
	output  string
}

func (f *fakeTerms) Start(key string, spec term.Spec) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.started = append(f.started, spec)
	f.running[key] = true
	return nil
}

func (f *fakeTerms) Write(key string, p []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.running[key] {
		return term.ErrNotRunning
	}
	f.written = append(f.written, p...)
	return nil
}
func (f *fakeTerms) Resize(string, uint16, uint16) error { return term.ErrNotRunning }
func (f *fakeTerms) Snapshot(key string) term.Snapshot {
	f.mu.Lock()
	defer f.mu.Unlock()
	return term.Snapshot{Exists: true, Running: f.running[key], Data: []byte(f.output)}
}
func (f *fakeTerms) Running(key string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.running[key]
}
func (f *fakeTerms) Stop(key string, _ time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.running[key] = false
	f.stopped = append(f.stopped, key)
}
func (f *fakeTerms) Forget(key string, d time.Duration) { f.Stop(key, d) }

type fakeLauncher struct{ last claude.Options }

func (l *fakeLauncher) Command(o claude.Options) (claude.Launch, error) {
	l.last = o
	args := []string{"--session-id", o.SessionID}
	if o.Resume {
		args = []string{"--resume", o.SessionID}
	}
	return claude.Launch{Path: "/bin/claude", Args: args, Env: o.Env}, nil
}

type fakeHooks struct{}

func (fakeHooks) Settings(id string) (string, []string, error) {
	return "/run/" + id + ".json", []string{"GREENHOUSE_PORT=1"}, nil
}

func (fakeHooks) Tools(id string) (string, error) { return "/run/tools-" + id + ".json", nil }

var t0 = time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)

type fixture struct {
	svc      *Service
	g        *garden.Garden
	clk      *clock.Fake
	terms    *fakeTerms
	launcher *fakeLauncher
	stored   map[string]claude.Transcript
	p        paths.Paths
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	p := paths.Paths{Root: t.TempDir()}
	if err := p.EnsureBase(); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(context.Background(), p.Database())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	clk := clock.NewFake(t0)
	g := garden.New(st, clk, p, garden.NopPublisher{}, nil)
	f := &fixture{g: g, clk: clk, terms: &fakeTerms{running: map[string]bool{}}, launcher: &fakeLauncher{}, stored: map[string]claude.Transcript{}, p: p}
	f.svc = New(Config{
		Garden: g, Terminals: f.terms, Launcher: f.launcher, Hooks: fakeHooks{}, Clock: clk,
		Transcript: func(id string) claude.Transcript { return f.stored[id] },
	})
	return f
}

func (f *fixture) claudeID(id string) string {
	ss, _ := f.g.Session(context.Background(), id)
	return ss.ClaudeSessionID
}

func TestOpenCreatesThenResumes(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	tp, _ := f.g.Plant(ctx, "Topic", "")

	if _, err := f.svc.Open(ctx, tp.ID, 100, 30); err != nil {
		t.Fatal(err)
	}
	sid := f.claudeID(tp.ID)
	spec := f.terms.started[0]
	scratch, _ := f.p.ScratchDir(tp.ID)
	if spec.Dir != scratch || spec.Cols != 100 || spec.Rows != 30 || !slices.Equal(spec.Args, []string{"--session-id", sid}) {
		t.Fatalf("spec %+v", spec)
	}
	if info, err := os.Stat(scratch); err != nil || !info.IsDir() {
		t.Fatal("scratch folder not created")
	}
	if f.launcher.last.SettingsPath != "/run/"+tp.ID+".json" ||
		!slices.Contains(spec.Env, "GREENHOUSE_TOPIC_ID="+tp.ID) || !slices.Contains(spec.Env, "GREENHOUSE_SESSION_ID="+tp.ID) || !slices.Contains(spec.Env, "GREENHOUSE_PORT=1") ||
		f.launcher.last.MCPConfigPath != "/run/tools-"+tp.ID+".json" {
		t.Fatalf("hooks not wired: %+v", f.launcher.last)
	}

	// Already running: no second process.
	f.svc.Open(ctx, tp.ID, 100, 30)
	if len(f.terms.started) != 1 {
		t.Fatal("started twice")
	}

	// After exit, an existing transcript is resumed with the same id, in
	// the same folder.
	f.svc.Stop(tp.ID)
	f.stored[sid] = claude.TranscriptResumable
	f.svc.Open(ctx, tp.ID, 80, 24)
	spec = f.terms.started[1]
	if spec.Dir != scratch || !slices.Equal(spec.Args, []string{"--resume", sid}) {
		t.Fatalf("resume spec %+v", spec)
	}
}

// Closing Claude before the first prompt leaves a transcript without any
// message: that id can be neither resumed nor created again.
func TestOpenAfterClosingWithoutPrompt(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	tp, _ := f.g.Plant(ctx, "Topic", "")
	f.svc.Open(ctx, tp.ID, 80, 24)
	before := f.claudeID(tp.ID)
	f.svc.Stop(tp.ID)
	f.stored[before] = claude.TranscriptEmpty

	if _, err := f.svc.Open(ctx, tp.ID, 80, 24); err != nil {
		t.Fatal(err)
	}
	after := f.claudeID(tp.ID)
	if after == before {
		t.Fatal("kept an unusable session id")
	}
	if got := f.terms.started[1].Args; !slices.Equal(got, []string{"--session-id", after}) {
		t.Fatalf("args %v", got)
	}
}

func TestOpenUsesChosenFolder(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	tp, _ := f.g.Plant(ctx, "Topic", "")
	dir := t.TempDir()
	f.g.Update(ctx, tp.ID, garden.Patch{Folder: &dir})
	f.svc.Open(ctx, tp.ID, 80, 24)
	if f.terms.started[0].Dir != dir {
		t.Fatalf("dir %q", f.terms.started[0].Dir)
	}
}

func TestOpenRefusesHarvested(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	tp, _ := f.g.Plant(ctx, "Topic", "")
	f.g.Harvest(ctx, tp.ID)
	if _, err := f.svc.Open(ctx, tp.ID, 80, 24); err == nil {
		t.Fatal("opened a harvested topic")
	}
}

func TestTypingTendsWithDebounce(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	tp, _ := f.g.Plant(ctx, "Topic", "")
	if err := f.svc.Input(ctx, tp.ID, []byte("x")); err != term.ErrNotRunning {
		t.Fatalf("input before open: %v", err)
	}
	f.svc.Open(ctx, tp.ID, 80, 24)

	f.clk.Advance(time.Hour)
	f.svc.Input(ctx, tp.ID, []byte("a"))
	got, _ := f.g.Get(ctx, tp.ID)
	if !got.LastUserActivityAt.Equal(t0.Add(time.Hour)) {
		t.Fatalf("not tended: %v", got.LastUserActivityAt)
	}
	f.clk.Advance(10 * time.Second)
	f.svc.Input(ctx, tp.ID, []byte("b"))
	got, _ = f.g.Get(ctx, tp.ID)
	if !got.LastUserActivityAt.Equal(t0.Add(time.Hour)) {
		t.Fatal("tended again within the debounce window")
	}
	f.clk.Advance(30 * time.Second)
	f.svc.Input(ctx, tp.ID, []byte("c"))
	got, _ = f.g.Get(ctx, tp.ID)
	if !got.LastUserActivityAt.Equal(t0.Add(time.Hour + 40*time.Second)) {
		t.Fatal("not tended after the debounce window")
	}
	if string(f.terms.written) != "abc" {
		t.Fatalf("written %q", f.terms.written)
	}
}

func (f *fixture) state(t *testing.T, id string) domain.ClaudeState {
	t.Helper()
	got, err := f.g.Get(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return got.ClaudeState
}

func TestBudFollowsForeground(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a, _ := f.g.Plant(ctx, "A", "")
	b, _ := f.g.Plant(ctx, "B", "")
	f.svc.Open(ctx, a.ID, 80, 24)
	f.svc.Open(ctx, b.ID, 80, 24)
	f.svc.SetForeground(ctx, a.ID, a.ID)
	for _, id := range []string{a.ID, b.ID} {
		f.svc.HookEvent(ctx, id, id, domain.InputPrompt, domain.Helpers{})
		f.svc.HookEvent(ctx, id, id, domain.InputStop, domain.Helpers{})
	}
	if got := f.state(t, a.ID); got != domain.ClaudeIdle {
		t.Errorf("foreground topic is %s", got)
	}
	if got := f.state(t, b.ID); got != domain.ClaudeDoneUnread {
		t.Errorf("background topic is %s", got)
	}
	f.svc.SetForeground(ctx, b.ID, b.ID)
	if got := f.state(t, b.ID); got != domain.ClaudeIdle {
		t.Errorf("focused topic is %s", got)
	}
	// The window loses focus: nothing is in the foreground any more.
	f.svc.SetForeground(ctx, "", "")
	f.svc.HookEvent(ctx, b.ID, b.ID, domain.InputStop, domain.Helpers{})
	if got := f.state(t, b.ID); got != domain.ClaudeDoneUnread {
		t.Errorf("after focus loss: %s", got)
	}
}

func TestTypingAnswersClaude(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	tp, _ := f.g.Plant(ctx, "Topic", "")
	f.svc.Open(ctx, tp.ID, 80, 24)
	f.svc.HookEvent(ctx, tp.ID, tp.ID, domain.InputNeedsAnswer, domain.Helpers{})

	// Selecting the topic is not an answer, even if xterm reports the focus.
	f.svc.SetForeground(ctx, tp.ID, tp.ID)
	f.svc.Input(ctx, tp.ID, []byte("\x1b[I"))
	if got := f.state(t, tp.ID); got != domain.ClaudeWaitingInput {
		t.Fatalf("after focus: %s", got)
	}
	f.svc.Input(ctx, tp.ID, []byte("1"))
	if got := f.state(t, tp.ID); got != domain.ClaudeRunning {
		t.Fatalf("after typing: %s", got)
	}
}

func TestInterruptingClaude(t *testing.T) {
	const working, atRest = "\x1b]0;◐ Topic\x07", "\x1b]0;✳ Topic\x07"
	for name, c := range map[string]struct {
		before []domain.ClaudeInput
		key    string
		output string
		want   domain.ClaudeState
	}{
		"Esc stops Claude":         {[]domain.ClaudeInput{domain.InputPrompt}, "\x1b", atRest, domain.ClaudeIdle},
		"Esc closes a menu":        {[]domain.ClaudeInput{domain.InputPrompt}, "\x1b", working, domain.ClaudeRunning},
		"permission refused":       {[]domain.ClaudeInput{domain.InputPrompt, domain.InputNeedsAnswer}, "\x1b", atRest, domain.ClaudeIdle},
		"permission granted":       {[]domain.ClaudeInput{domain.InputPrompt, domain.InputNeedsAnswer}, "\r", working, domain.ClaudeRunning},
		"no title to tell":         {[]domain.ClaudeInput{domain.InputPrompt}, "\x1b", "", domain.ClaudeRunning},
		"nobody typed":             {[]domain.ClaudeInput{domain.InputPrompt}, "\x1b[I", atRest, domain.ClaudeRunning},
		"finished in the meantime": {[]domain.ClaudeInput{domain.InputPrompt, domain.InputStop}, "x", atRest, domain.ClaudeDoneUnread},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.svc.cfg.SettleAfter = time.Millisecond
			ctx := context.Background()
			tp, _ := f.g.Plant(ctx, "Topic", "")
			f.svc.Open(ctx, tp.ID, 80, 24)
			f.terms.mu.Lock()
			f.terms.output = c.output
			f.terms.mu.Unlock()
			for _, in := range c.before {
				f.svc.HookEvent(ctx, tp.ID, tp.ID, in, domain.Helpers{})
			}
			if err := f.svc.Input(ctx, tp.ID, []byte(c.key)); err != nil {
				t.Fatal(err)
			}
			for pending := true; pending; time.Sleep(time.Millisecond) {
				f.svc.stateMu.Lock()
				pending = len(f.svc.settling) > 0
				f.svc.stateMu.Unlock()
			}
			if got, _ := f.g.Get(ctx, tp.ID); got.ClaudeState != c.want {
				t.Errorf("got %s, want %s", got.ClaudeState, c.want)
			}
		})
	}
}

func TestExitClearsStateAndLateEventsAreIgnored(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	tp, _ := f.g.Plant(ctx, "Topic", "")
	f.svc.Open(ctx, tp.ID, 80, 24)
	f.svc.HookEvent(ctx, tp.ID, tp.ID, domain.InputNeedsAnswer, domain.Helpers{})
	f.svc.Stop(tp.ID)
	f.svc.Exited(ctx, tp.ID)
	f.svc.HookEvent(ctx, tp.ID, tp.ID, domain.InputStop, domain.Helpers{})
	if got := f.state(t, tp.ID); got != domain.ClaudeNone {
		t.Fatalf("state %s", got)
	}
}

func TestIsTyping(t *testing.T) {
	for _, s := range []string{"a", "\r", "\x1b", "\x1b\r", "\x1b[A", "\x1bOA", "\x1b[200~pasted\x1b[201~", "\x1b[Ix", "\x1b[13;2u"} {
		if !isTyping([]byte(s)) {
			t.Errorf("%q is typing", s)
		}
	}
	for _, s := range []string{"", "\x1b[I", "\x1b[O\x1b[I", "\x1b[<64;10;5M", "\x1b[<0;1;1m", "\x1b[M !!", "\x1b[12;40R",
		"\x1b[?1;2c", "\x1b[>0;276;0c", "\x1b[?2026;2$y", "\x1b[?0u", "\x1bP>|xterm.js(6.0.0)\x1b\\", "\x1b]11;rgb:1717/1818/1515\x1b\\"} {
		if isTyping([]byte(s)) {
			t.Errorf("%q is not typing", s)
		}
	}
}

func TestOpenNewLeavesTheConversation(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	tp, _ := f.g.Plant(ctx, "Topic", "")
	id := func() string { return f.claudeID(tp.ID) }
	if _, err := f.svc.Open(ctx, tp.ID, 80, 24); err != nil {
		t.Fatal(err)
	}
	old := id()
	f.stored[old] = claude.TranscriptResumable
	if _, err := f.svc.OpenNew(ctx, tp.ID, 80, 24); err == nil || id() != old {
		t.Fatal("replaced a running session")
	}
	f.svc.Stop(tp.ID)
	if _, err := f.svc.OpenNew(ctx, tp.ID, 80, 24); err != nil {
		t.Fatal(err)
	}
	if id() == old || !slices.Equal(f.terms.started[1].Args, []string{"--session-id", id()}) {
		t.Fatalf("%v", f.terms.started[1].Args)
	}
	// From then on, the new one is resumed.
	f.stored[id()] = claude.TranscriptResumable
	f.svc.Stop(tp.ID)
	if _, err := f.svc.Open(ctx, tp.ID, 80, 24); err != nil || !slices.Equal(f.terms.started[2].Args, []string{"--resume", id()}) {
		t.Fatalf("%v %v", f.terms.started[2].Args, err)
	}
}

func TestHelpersKeepClaudeWorking(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	tp, _ := f.g.Plant(ctx, "Topic", "")
	changes := 0
	f.svc.cfg.HelpersChanged = func() { changes++ }
	if _, err := f.svc.Open(ctx, tp.ID, 80, 24); err != nil {
		t.Fatal(err)
	}
	for i, c := range []struct {
		in    domain.ClaudeInput
		h     domain.Helpers
		state domain.ClaudeState
		n     int
	}{
		{domain.InputPrompt, domain.Helpers{}, domain.ClaudeRunning, 0},
		{"", domain.Helpers{Started: "a"}, domain.ClaudeRunning, 1},
		{"", domain.Helpers{Started: "b"}, domain.ClaudeRunning, 2},
		{domain.InputStop, domain.Helpers{Known: true, Running: []string{"a", "b"}}, domain.ClaudeRunning, 2},
		{"", domain.Helpers{Stopped: "unknown"}, domain.ClaudeRunning, 2},
		// b asks for a permission while a reports.
		{domain.InputNeedsAnswer, domain.Helpers{}, domain.ClaudeWaitingInput, 2},
		{"", domain.Helpers{Stopped: "a"}, domain.ClaudeWaitingInput, 1},
		{domain.InputPrompt, domain.Helpers{}, domain.ClaudeWaitingInput, 1},
		{domain.InputStop, domain.Helpers{Known: true, Running: []string{"b"}}, domain.ClaudeWaitingInput, 1},
		// The last word is Claude's. A helper whose end was missed is forgotten.
		{domain.InputStop, domain.Helpers{Known: true}, domain.ClaudeDoneUnread, 0},
	} {
		f.svc.HookEvent(ctx, tp.ID, tp.ID, c.in, c.h)
		got, _ := f.g.Get(ctx, tp.ID)
		if got.ClaudeState != c.state || f.svc.Helpers(tp.ID) != c.n {
			t.Fatalf("%d: %s with %d helpers", i, got.ClaudeState, f.svc.Helpers(tp.ID))
		}
	}
	if changes != 4 {
		t.Errorf("%d changes", changes)
	}
	f.svc.HookEvent(ctx, tp.ID, tp.ID, "", domain.Helpers{Started: "c"})
	f.svc.Exited(ctx, tp.ID)
	if f.svc.Helpers(tp.ID) != 0 {
		t.Error("helpers outlive the session")
	}
}

// Each session of a topic has its own process, state and helpers; the topic
// shows the most pressing state.
func TestSeveralSessions(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	tp, _ := f.g.Plant(ctx, "Topic", "")
	other, _ := f.g.Plant(ctx, "Other", "")
	second, err := f.g.AddSession(ctx, tp.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{tp.ID, second.ID, other.ID} {
		if _, err := f.svc.Open(ctx, id, 80, 24); err != nil {
			t.Fatal(err)
		}
	}
	if len(f.terms.started) != 3 || !slices.Contains(f.terms.started[1].Env, "GREENHOUSE_SESSION_ID="+second.ID) || !slices.Contains(f.terms.started[1].Env, "GREENHOUSE_TOPIC_ID="+tp.ID) {
		t.Fatal(f.terms.started)
	}
	if f.svc.TopicOf(second.ID) != tp.ID {
		t.Fatal("topic of the session")
	}
	// Another topic's token does not reach the session.
	f.svc.HookEvent(ctx, other.ID, second.ID, domain.InputPrompt, domain.Helpers{})
	if got, _ := f.g.Get(ctx, tp.ID); got.ClaudeState != domain.ClaudeNone {
		t.Fatal("reached from another topic")
	}
	f.svc.HookEvent(ctx, tp.ID, tp.ID, domain.InputPrompt, domain.Helpers{})
	f.svc.HookEvent(ctx, tp.ID, second.ID, domain.InputNeedsAnswer, domain.Helpers{Started: "h"})
	if got, _ := f.g.Get(ctx, tp.ID); got.ClaudeState != domain.ClaudeWaitingInput || f.svc.TopicHelpers(tp.ID) != 1 || f.svc.Helpers(tp.ID) != 0 {
		t.Fatal(got.ClaudeState, f.svc.TopicHelpers(tp.ID))
	}
	// Looking at the topic's first session does not read the second's.
	f.svc.HookEvent(ctx, tp.ID, second.ID, domain.InputStop, domain.Helpers{Known: true})
	f.svc.SetForeground(ctx, tp.ID, tp.ID)
	if got, _ := f.g.Get(ctx, tp.ID); got.ClaudeState != domain.ClaudeDoneUnread || f.svc.Foreground() != tp.ID {
		t.Fatal(got.ClaudeState)
	}
	f.svc.SetForeground(ctx, tp.ID, second.ID)
	if got, _ := f.g.Get(ctx, tp.ID); got.ClaudeState != domain.ClaudeRunning {
		t.Fatal(got.ClaudeState)
	}
	// Closing a session ends it and forgets it.
	if err := f.svc.Close(ctx, second.ID); err != nil {
		t.Fatal(err)
	}
	f.svc.Exited(ctx, second.ID)
	if f.terms.running[second.ID] || f.svc.TopicOf(second.ID) != "" {
		t.Fatal("still running")
	}
	if all, _ := f.g.Sessions(ctx, tp.ID); len(all) != 1 {
		t.Fatal(all)
	}
	f.svc.StopTopic(ctx, tp.ID)
	if f.terms.running[tp.ID] || !f.terms.running[other.ID] {
		t.Fatal("stopped the wrong sessions")
	}
}
