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
	return term.Snapshot{Exists: true, Running: f.running[key]}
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

var t0 = time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)

type fixture struct {
	svc      *Service
	g        *garden.Garden
	clk      *clock.Fake
	terms    *fakeTerms
	launcher *fakeLauncher
	existing map[string]bool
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
	f := &fixture{g: g, clk: clk, terms: &fakeTerms{running: map[string]bool{}}, launcher: &fakeLauncher{}, existing: map[string]bool{}, p: p}
	f.svc = New(Config{
		Garden: g, Terminals: f.terms, Launcher: f.launcher, Hooks: fakeHooks{}, Clock: clk,
		SessionExists: func(id string) bool { return f.existing[id] },
	})
	return f
}

func TestOpenCreatesThenResumes(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	tp, _ := f.g.Plant(ctx, "Topic", "")

	if _, err := f.svc.Open(ctx, tp.ID, 100, 30); err != nil {
		t.Fatal(err)
	}
	got, _ := f.g.Get(ctx, tp.ID)
	sid := *got.ClaudeSessionID
	spec := f.terms.started[0]
	scratch, _ := f.p.ScratchDir(tp.ID)
	if spec.Dir != scratch || spec.Cols != 100 || spec.Rows != 30 || !slices.Equal(spec.Args, []string{"--session-id", sid}) {
		t.Fatalf("spec %+v", spec)
	}
	if info, err := os.Stat(scratch); err != nil || !info.IsDir() {
		t.Fatal("scratch folder not created")
	}
	if f.launcher.last.SettingsPath != "/run/"+tp.ID+".json" ||
		!slices.Contains(spec.Env, "GREENHOUSE_TOPIC_ID="+tp.ID) || !slices.Contains(spec.Env, "GREENHOUSE_PORT=1") {
		t.Fatalf("hooks not wired: %+v", f.launcher.last)
	}
	if !got.ClaudeSessionStarted {
		t.Fatal("launch not recorded")
	}

	// Already running: no second process.
	f.svc.Open(ctx, tp.ID, 100, 30)
	if len(f.terms.started) != 1 {
		t.Fatal("started twice")
	}

	// After exit, an existing transcript is resumed with the same id, in
	// the same folder.
	f.svc.Stop(tp.ID)
	f.existing[sid] = true
	f.svc.Open(ctx, tp.ID, 80, 24)
	spec = f.terms.started[1]
	if spec.Dir != scratch || !slices.Equal(spec.Args, []string{"--resume", sid}) {
		t.Fatalf("resume spec %+v", spec)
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
