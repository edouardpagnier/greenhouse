package minutes

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/edouardpagnier/greenhouse/internal/claude"
	"github.com/edouardpagnier/greenhouse/internal/domain"
	"github.com/edouardpagnier/greenhouse/internal/store"
)

type fakeWriter struct {
	wait    bool
	err     error
	started chan struct{}
}

var written = domain.Minutes{
	Participants: []string{"Robin", "Camille"}, Summary: "The budget.", Decisions: []string{"12,000 at most."},
	Actions: []domain.Action{{Task: "Send the order", Owner: "Camille", Due: "2026-12-11"}},
}

func (f *fakeWriter) Write(ctx context.Context, _ domain.Meeting, _ []domain.Segment) (domain.Minutes, error) {
	f.started <- struct{}{}
	if f.wait {
		<-ctx.Done()
		return domain.Minutes{}, ctx.Err()
	}
	return written, f.err
}

func newService(t *testing.T) (*Service, *fakeWriter, domain.Meeting) {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "g.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	now := time.Now()
	tp := domain.Topic{ID: domain.NewID(), Title: "Budget", Horizon: domain.HorizonToday, ClaudeState: domain.ClaudeNone,
		Status: domain.StatusActive, LastUserActivityAt: now, CreatedAt: now, UpdatedAt: now}
	m := domain.Meeting{ID: domain.NewID(), TopicID: tp.ID, Mode: domain.MeetingCall, Status: domain.MeetingRecorded, StartedAt: now}
	if err := errors.Join(st.CreateTopic(ctx, tp), st.SaveMeeting(ctx, m)); err != nil {
		t.Fatal(err)
	}
	w := &fakeWriter{started: make(chan struct{}, 10)}
	s := New(st, w, slog.New(slog.NewTextHandler(io.Discard, nil)))
	s.Changed = func() { s.State() } // as the app does: no lock may be held
	if s.Queue(ctx, m.ID) == nil {
		t.Error("queued without a transcript")
	}
	if err := st.SaveTranscript(ctx, m.ID, "system", "en", []domain.Segment{{Speaker: domain.SpeakerMe, Text: "Hello."}}); err != nil {
		t.Fatal(err)
	}
	return s, w, m
}

func start(s *Service) func() {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); s.Run(ctx) }()
	return func() { cancel(); <-done }
}

func (s *Service) get(t *testing.T) domain.Meeting {
	t.Helper()
	ms, err := s.store.ListMeetings(context.Background(), "")
	if err != nil || len(ms) != 1 {
		t.Fatal(ms, err)
	}
	return ms[0]
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for range 500 {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("never happened: " + what)
}

func TestMinutesMakeABud(t *testing.T) {
	s, _, m := newService(t)
	ctx := context.Background()
	defer start(s)()
	if err := s.Queue(ctx, m.ID); err != nil {
		t.Fatal(err)
	}
	eventually(t, "minutes", func() bool { return s.get(t).HasMinutes })
	if got := s.get(t); got.MinutesPending || !got.MinutesUnread {
		t.Errorf("%+v", got)
	}
	if tp, _ := s.store.GetTopic(ctx, m.TopicID); !tp.MinutesUnread || !tp.HasBud() {
		t.Error("no bud")
	}
	got, err := s.store.Minutes(ctx, m.ID)
	if err != nil || !reflect.DeepEqual(got, written) {
		t.Errorf("%+v %v", got, err)
	}
	if err := s.store.MinutesRead(ctx, m.ID); err != nil {
		t.Fatal(err)
	}
	if tp, _ := s.store.GetTopic(ctx, m.TopicID); tp.HasBud() {
		t.Error("bud left")
	}
}

func TestCancelFailAndRestart(t *testing.T) {
	s, w, m := newService(t)
	ctx := context.Background()
	w.wait = true
	quit := start(s)
	s.Queue(ctx, m.ID)
	<-w.started
	quit()
	if got := s.get(t); !got.MinutesPending || s.Failed(m.ID) != "" {
		t.Fatalf("quitting lost it: %+v", got)
	}
	quit = start(s)
	<-w.started
	if err := s.Cancel(ctx, m.ID); err != nil {
		t.Fatal(err)
	}
	if got := s.get(t); got.MinutesPending || got.HasMinutes || s.Failed(m.ID) != "" || s.State().MeetingID != "" {
		t.Errorf("%+v", got)
	}
	quit()
	w.wait, w.err = false, errors.New("not logged in")
	defer start(s)()
	s.Queue(ctx, m.ID)
	eventually(t, "failure", func() bool { return s.Failed(m.ID) == "not logged in" })
	if s.get(t).MinutesPending {
		t.Error("would try again and again")
	}
}

// fakeClaude is a program that keeps what it was given and prints an answer.
func fakeClaude(t *testing.T, answer string) (*Claude, string) {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, "claude")
	script := "#!/bin/sh\ncat > '" + dir + "/stdin'\nprintf '%s\\n' \"$@\" > '" + dir + "/args'\nls -A > '" + dir + "/files'\n" + answer
	if err := os.WriteFile(bin, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	l := &claude.Launcher{Shell: "/nonexistent", Binary: func() string { return bin }, BaseEnv: []string{"PATH=/usr/bin:/bin"}}
	return &Claude{Launcher: l, Dir: t.TempDir(), Name: func(context.Context) string { return "Robin" }}, dir
}

func TestClaude(t *testing.T) {
	c, dir := fakeClaude(t, `echo '{"type":"system"}'
echo '{"type":"result","is_error":false,"structured_output":{"participants":["Robin"," Camille ",""],"summary":" The budget. ","decisions":["12,000 at most.",""],"actions":[{"task":"Send the order","owner":"Camille","due":"2026-12-11"},{"task":"Call","owner":"","due":"Friday"}]}}'`)
	m := domain.Meeting{StartedAt: time.Date(2026, 12, 10, 9, 0, 0, 0, time.Local)}
	got, err := c.Write(context.Background(), m, []domain.Segment{
		{Speaker: domain.SpeakerMe, Text: "Hello."}, {Speaker: domain.SpeakerOthers, StartMs: 65_000, Text: "Secret words."},
	})
	want := written
	want.Actions = append([]domain.Action{}, written.Actions...)
	want.Actions = append(want.Actions, domain.Action{Task: "Call"})
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("%+v %v", got, err)
	}
	read := func(name string) string { b, _ := os.ReadFile(filepath.Join(dir, name)); return string(b) }
	if in := read("stdin"); !strings.Contains(in, "Thursday 2026-12-10") || !strings.Contains(in, "Recorded by: Robin\n") ||
		!strings.Contains(in, "[0:00] Robin: Hello.") || !strings.Contains(in, "[1:05] Others: Secret words.") {
		t.Error(in)
	}
	args := read("args")
	if strings.Contains(args, "Secret") {
		t.Error("the transcript is visible to other processes")
	}
	for _, want := range []string{"--safe-mode\n", "--tools\n\n", "--strict-mcp-config\n", "--no-session-persistence\n"} {
		if !strings.Contains(args, want) {
			t.Errorf("no %q", want)
		}
	}
	if files := read("files"); files != "" {
		t.Error("not an empty folder:", files)
	}
	if left, _ := os.ReadDir(c.Dir); len(left) != 0 {
		t.Error("folder left")
	}
}

func TestClaudeErrors(t *testing.T) {
	for answer, want := range map[string]string{
		`echo '{"type":"result","is_error":true,"result":"Not logged in"}'; exit 1`: "Not logged in",
		`echo "error: unknown option '--safe-mode'" >&2; exit 1`:                    "unknown option",
		`exit 1`: "no answer",
		`echo '{"type":"result","is_error":false,"structured_output":{"summary":"","decisions":[],"actions":[]}}'`: "nothing to write",
	} {
		c, _ := fakeClaude(t, answer)
		if _, err := c.Write(context.Background(), domain.Meeting{}, nil); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%v, want %s", err, want)
		}
	}
}
