// Package morning starts the user's day: a short band, written by Claude, on
// what waits for them, and the topic to tackle now. Claude gets the titles of
// the topics and what each waits for, never their notes or minutes.
package morning

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/edouardpagnier/greenhouse/internal/clock"
	"github.com/edouardpagnier/greenhouse/internal/domain"
)

// Topic is what Claude is told about a topic.
type Topic struct {
	ID         string
	Title      string
	Greenhouse string
	// Waits says what the topic waits for: Claude has a question, minutes
	// to read…
	Waits []string
	// Today when it is planned for today.
	Today bool
	// Next is the day it is planned for, or "".
	Next string
	// Due is YYYY-MM-DD, or "".
	Due string
	// Tended is when the user last worked on it.
	Tended time.Time
}

// Line is a line of the band, about one topic.
type Line struct {
	TopicID string `json:"topicId"`
	Text    string `json:"text"`
}

// Focus is the topic to tackle now.
type Focus struct {
	TopicID string `json:"topicId"`
	Why     string `json:"why"`
}

// Band is the start of the day.
type Band struct {
	Day      string `json:"day"`
	Greeting string `json:"greeting"`
	Lines    []Line `json:"lines"`
	Focus    *Focus `json:"focus"`
	// Closed once the user dismissed it: it stays away until tomorrow.
	Closed bool `json:"closed"`
}

// Writer asks Claude. Topics are named by their key (t1, t2…) in what it gets
// and returns.
type Writer interface {
	Band(ctx context.Context, now time.Time, topics []Keyed) (greeting string, lines []Line, focus *Focus, err error)
	Focus(ctx context.Context, now time.Time, topics []Keyed, refused []string) (*Focus, error)
}

// Keyed is a topic as Claude sees it.
type Keyed struct {
	Key string
	Topic
}

// Settings keeps the band of the day.
type Settings interface {
	GetSetting(ctx context.Context, key string, dst any) (bool, error)
	SetSetting(ctx context.Context, key string, v any) error
}

const keyBand = "morning.band"

// Service prepares the start of the day.
type Service struct {
	Writer   Writer
	Settings Settings
	Clock    clock.Clock

	mu      sync.Mutex
	writing chan struct{} // closed when the band being written is ready
}

// maxTopics bounds what Claude is told.
const maxTopics = 40

// ErrNothing means that there is nothing for Claude to look at.
var ErrNothing = errors.New("nothing to look at today")

// Today returns the band of the day, writing it the first time. It is empty
// when there was nothing to say. A failure is not kept: the next call tries
// again.
func (s *Service) Today(ctx context.Context, topics []Topic) (Band, error) {
	for {
		s.mu.Lock()
		b, err := s.saved(ctx)
		if err != nil || b.Day == domain.Day(s.Clock.Now()) {
			s.mu.Unlock()
			return b, err
		}
		if s.writing != nil { // another call writes it
			w := s.writing
			s.mu.Unlock()
			select {
			case <-w:
				continue
			case <-ctx.Done():
				return Band{}, ctx.Err()
			}
		}
		done := make(chan struct{})
		s.writing = done
		s.mu.Unlock()
		b, err = s.write(ctx, topics)
		s.mu.Lock()
		s.writing = nil
		close(done)
		if err == nil || errors.Is(err, ErrNothing) {
			err = s.Settings.SetSetting(ctx, keyBand, b)
		}
		s.mu.Unlock()
		return b, err
	}
}

func (s *Service) write(ctx context.Context, topics []Topic) (Band, error) {
	now := s.Clock.Now()
	b := Band{Day: domain.Day(now), Lines: []Line{}}
	keyed := keys(topics)
	if len(keyed) == 0 {
		return b, ErrNothing
	}
	greeting, lines, focus, err := s.Writer.Band(ctx, now, keyed)
	if err != nil {
		return Band{}, err
	}
	b.Greeting = cut(greeting, 200)
	for _, l := range lines {
		if id := idOf(keyed, l.TopicID); id != "" && len(b.Lines) < 6 && !slices.ContainsFunc(b.Lines, func(x Line) bool { return x.TopicID == id }) {
			b.Lines = append(b.Lines, Line{TopicID: id, Text: cut(l.Text, 300)})
		}
	}
	b.Focus = checked(keyed, focus)
	return b, nil
}

// Close dismisses the band until tomorrow.
func (s *Service) Close(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, err := s.saved(ctx)
	if err != nil {
		return err
	}
	b.Day, b.Closed = domain.Day(s.Clock.Now()), true
	return s.Settings.SetSetting(ctx, keyBand, b)
}

// Suggest asks Claude for the topic to tackle now, other than those refused.
func (s *Service) Suggest(ctx context.Context, topics []Topic, refused []string) (Focus, error) {
	var left []Topic
	for _, t := range topics {
		if !slices.Contains(refused, t.ID) {
			left = append(left, t)
		}
	}
	keyed := keys(left)
	if len(keyed) == 0 {
		return Focus{}, ErrNothing
	}
	var refusedTitles []string
	for _, t := range topics {
		if slices.Contains(refused, t.ID) {
			refusedTitles = append(refusedTitles, t.Title)
		}
	}
	f, err := s.Writer.Focus(ctx, s.Clock.Now(), keyed, refusedTitles)
	if err != nil {
		return Focus{}, err
	}
	if c := checked(keyed, f); c != nil {
		return *c, nil
	}
	return Focus{}, errors.New("Claude suggested no topic")
}

func (s *Service) saved(ctx context.Context) (Band, error) {
	var b Band
	if _, err := s.Settings.GetSetting(ctx, keyBand, &b); err != nil {
		return Band{}, err
	}
	if b.Day != domain.Day(s.Clock.Now()) {
		return Band{}, nil
	}
	if b.Lines == nil {
		b.Lines = []Line{}
	}
	return b, nil
}

// keys names the topics for Claude, the most pressing first.
func keys(topics []Topic) []Keyed {
	topics = slices.Clone(topics)
	slices.SortStableFunc(topics, func(a, b Topic) int { return len(b.Waits) - len(a.Waits) })
	var out []Keyed
	for i, t := range topics {
		if i == maxTopics {
			break
		}
		out = append(out, Keyed{Key: fmt.Sprintf("t%d", i+1), Topic: t})
	}
	return out
}

func idOf(keyed []Keyed, key string) string {
	for _, k := range keyed {
		if k.Key == strings.TrimSpace(key) {
			return k.ID
		}
	}
	return ""
}

// checked keeps a suggestion of one of the topics.
func checked(keyed []Keyed, f *Focus) *Focus {
	if f == nil {
		return nil
	}
	id := idOf(keyed, f.TopicID)
	if id == "" {
		return nil
	}
	return &Focus{TopicID: id, Why: cut(f.Why, 300)}
}

func cut(s string, n int) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}
