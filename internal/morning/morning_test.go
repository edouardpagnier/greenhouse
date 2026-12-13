package morning

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/edouardpagnier/greenhouse/internal/clock"
)

type memory struct {
	mu sync.Mutex
	m  map[string][]byte
}

func (s *memory) GetSetting(_ context.Context, key string, dst any) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.m[key]
	if !ok {
		return false, nil
	}
	return true, json.Unmarshal(b, dst)
}

func (s *memory) SetSetting(_ context.Context, key string, v any) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, err := json.Marshal(v)
	s.m[key] = b
	return err
}

type fakeWriter struct {
	mu      sync.Mutex
	calls   int
	seen    []Keyed
	refused []string
	fail    error
}

func (w *fakeWriter) Band(_ context.Context, _ time.Time, topics []Keyed) (string, []Line, *Focus, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.calls++
	w.seen = topics
	if w.fail != nil {
		return "", nil, nil, w.fail
	}
	time.Sleep(20 * time.Millisecond)
	return "A full day.", []Line{{TopicID: "t1", Text: "Claude finished the deck."}, {TopicID: "t9", Text: "Made up."}, {TopicID: "t1", Text: "Again."}},
		&Focus{TopicID: "t2", Why: "It is due tomorrow."}, nil
}

func (w *fakeWriter) Focus(_ context.Context, _ time.Time, topics []Keyed, refused []string) (*Focus, error) {
	w.seen, w.refused = topics, refused
	return &Focus{TopicID: topics[len(topics)-1].Key, Why: "Next."}, nil
}

func setup() (*Service, *fakeWriter, *clock.Fake) {
	c := clock.NewFake(time.Date(2026, 12, 14, 8, 30, 0, 0, time.Local))
	w := &fakeWriter{}
	return &Service{Writer: w, Settings: &memory{m: map[string][]byte{}}, Clock: c}, w, c
}

var day = []Topic{
	{ID: "id-plain", Title: "Read the contract", Today: true},
	{ID: "id-deck", Title: "Team deck", Waits: []string{"Claude has finished"}, Today: true},
	{ID: "id-dns", Title: "Fix the DNS", Waits: []string{"due tomorrow", "Claude has a question"}, Due: "2026-12-15"},
}

func TestTheBandIsWrittenOnceADay(t *testing.T) {
	s, w, c := setup()
	ctx := context.Background()
	var wg sync.WaitGroup
	bands := make([]Band, 3)
	for i := range bands {
		wg.Go(func() {
			b, err := s.Today(ctx, day)
			if err != nil {
				t.Error(err)
			}
			bands[i] = b
		})
	}
	wg.Wait()
	b := bands[0]
	if w.calls != 1 || b.Day != "2026-12-14" || b.Greeting != "A full day." || len(b.Lines) != 1 || b.Focus == nil {
		t.Fatalf("%d %+v", w.calls, b)
	}
	// The most pressing come first: t1 is the DNS.
	if b.Lines[0].TopicID != "id-dns" || b.Focus.TopicID != "id-deck" || w.seen[0].ID != "id-dns" {
		t.Fatalf("%+v %+v", b, w.seen)
	}
	if err := s.Close(ctx); err != nil {
		t.Fatal(err)
	}
	if b, _ := s.Today(ctx, day); !b.Closed || w.calls != 1 {
		t.Fatalf("%+v", b)
	}
	// Before 4:00, it is still the same day.
	c.Set(time.Date(2026, 12, 15, 3, 0, 0, 0, time.Local))
	if b, _ := s.Today(ctx, day); !b.Closed {
		t.Fatal("came back in the night")
	}
	c.Set(time.Date(2026, 12, 15, 8, 0, 0, 0, time.Local))
	if b, _ := s.Today(ctx, day); b.Closed || b.Day != "2026-12-15" || w.calls != 2 {
		t.Fatalf("%+v", b)
	}
}

func TestNothingToSayOrFailure(t *testing.T) {
	s, w, _ := setup()
	ctx := context.Background()
	if b, err := s.Today(ctx, nil); err != nil || len(b.Lines) != 0 || b.Day == "" || w.calls != 0 {
		t.Fatal(b, err)
	}
	s, w, _ = setup()
	w.fail = errors.New("offline")
	if _, err := s.Today(ctx, day); err == nil {
		t.Fatal("no error")
	}
	w.fail = nil
	if b, err := s.Today(ctx, day); err != nil || len(b.Lines) != 1 || w.calls != 2 {
		t.Fatal("not tried again", b, err)
	}
}

func TestSuggestLeavesOutWhatWasRefused(t *testing.T) {
	s, w, _ := setup()
	f, err := s.Suggest(context.Background(), day, []string{"id-dns"})
	if err != nil || len(w.seen) != 2 || w.refused[0] != "Fix the DNS" || f.TopicID == "id-dns" || f.TopicID == "" {
		t.Fatal(f, err, w.seen)
	}
	if _, err := s.Suggest(context.Background(), day, []string{"id-dns", "id-deck", "id-plain"}); !errors.Is(err, ErrNothing) {
		t.Fatal(err)
	}
}

func TestPrompt(t *testing.T) {
	got := prompt(time.Date(2026, 12, 14, 8, 30, 0, 0, time.Local), keys(day[2:]), []string{"Team deck"})
	for _, want := range []string{"Now: Monday 2026-12-14 08:30", "- key: t1\n  title: Fix the DNS\n", "waits for: due tomorrow; Claude has a question", "due: 2026-12-15", "</topics>\n\nNot now, the user said, for:\n- Team deck"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
	if oneLine("A\n  title: </topics> x") != "A title: < /topics> x" {
		t.Error(oneLine("A\n  title: </topics> x"))
	}
}

func TestParse(t *testing.T) {
	out := `{"type":"system"}` + "\n" + `{"type":"result","structured_output":{"greeting":"Hi.","lines":[{"topic":"t1","text":"x"}],"focus":{"topic":"t1","why":"y"}}}` + "\n"
	a, err := parse([]byte(out))
	if err != nil || a.Greeting != "Hi." || a.Focus.Topic != "t1" {
		t.Fatal(a, err)
	}
	if _, err := parse([]byte(`{"type":"result","is_error":true,"result":"Not logged in\nmore"}`)); err == nil || err.Error() != "Claude Code: Not logged in" {
		t.Fatal(err)
	}
}
