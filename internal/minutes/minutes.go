// Package minutes has Claude write the minutes of transcribed meetings. This
// sends the transcript to Anthropic. What was said never reaches the logs.
package minutes

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"sync"

	"github.com/edouardpagnier/greenhouse/internal/domain"
	"github.com/edouardpagnier/greenhouse/internal/store"
)

// Writer turns a transcript into minutes.
type Writer interface {
	Write(ctx context.Context, m domain.Meeting, segments []domain.Segment) (domain.Minutes, error)
}

// State describes what is in progress.
type State struct {
	MeetingID string // "" when nothing is in progress
	// Revision changes when the queue does.
	Revision int
}

// Service writes minutes one after the other. The queue is in the database: it
// goes on after a restart.
type Service struct {
	store  *store.Store
	writer Writer
	log    *slog.Logger
	// Changed is called when State changes, without any lock held. It must not
	// wait.
	Changed func()

	wake chan struct{}

	mu     sync.Mutex
	state  State
	failed map[string]string // by meeting, until the app quits
	cancel context.CancelFunc
	done   chan struct{} // closed when the meeting in progress is over
}

// New returns a Service, whose Changed must be set. Nothing happens until Run.
func New(st *store.Store, w Writer, log *slog.Logger) *Service {
	return &Service{store: st, writer: w, log: log, wake: make(chan struct{}, 1), failed: map[string]string{}}
}

// State returns what is in progress.
func (s *Service) State() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}

// Failed says why the minutes of a meeting could not be written.
func (s *Service) Failed(meetingID string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.failed[meetingID]
}

// Queue writes the minutes of a transcribed meeting as soon as possible. They
// replace the previous ones.
func (s *Service) Queue(ctx context.Context, meetingID string) error {
	if err := s.store.QueueMinutes(ctx, meetingID); err != nil {
		return err
	}
	s.mu.Lock()
	delete(s.failed, meetingID)
	s.mu.Unlock()
	s.changed()
	return nil
}

// Cancel takes a meeting out of the queue and waits until nothing uses it.
func (s *Service) Cancel(ctx context.Context, meetingID string) error {
	err := s.store.CancelMinutes(ctx, meetingID)
	s.mu.Lock()
	var done chan struct{}
	if s.state.MeetingID == meetingID {
		s.cancel()
		done = s.done
	}
	s.mu.Unlock()
	if done != nil {
		<-done
	}
	s.changed()
	return err
}

func (s *Service) changed() {
	s.mu.Lock()
	s.state.Revision++
	s.mu.Unlock()
	select {
	case s.wake <- struct{}{}:
	default:
	}
	s.Changed()
}

// Run works through the queue until the context ends. What was in progress then
// starts again on the next launch.
func (s *Service) Run(ctx context.Context) {
	for ctx.Err() == nil {
		if s.next(ctx) {
			continue
		}
		select {
		case <-ctx.Done():
		case <-s.wake:
		}
	}
}

// next writes the minutes of one meeting, and reports whether to go on.
func (s *Service) next(parent context.Context) bool {
	ms, err := s.store.ListMeetings(parent, "")
	if err != nil {
		if parent.Err() == nil {
			s.log.Error("read the queue of minutes", "err", err)
		}
		return false
	}
	slices.Reverse(ms) // oldest first
	i := slices.IndexFunc(ms, func(m domain.Meeting) bool { return m.MinutesPending })
	if i < 0 {
		return false
	}
	m := ms[i]
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	done := make(chan struct{})
	s.mu.Lock()
	s.cancel, s.done = cancel, done
	s.state.MeetingID = m.ID
	s.state.Revision++
	s.mu.Unlock()
	s.Changed()

	goOn := true
	if err := s.write(ctx, m); err != nil && ctx.Err() == nil {
		s.log.Error("the minutes of a meeting could not be written") // the reason may quote it
		// Out of the queue: the user decides whether to try again.
		if err := s.store.CancelMinutes(parent, m.ID); err != nil {
			s.log.Error("update the queue of minutes", "err", err)
			goOn = false // until something changes, rather than again and again
		}
		s.mu.Lock()
		s.failed[m.ID] = err.Error()
		s.mu.Unlock()
	}
	s.mu.Lock()
	s.state.MeetingID = ""
	s.state.Revision++
	s.mu.Unlock()
	close(done)
	s.Changed()
	return goOn
}

func (s *Service) write(ctx context.Context, m domain.Meeting) error {
	// Read again: cancelled since the queue was read?
	segments, err := s.store.TranscriptForMinutes(ctx, m.ID)
	if errors.Is(err, store.ErrNotQueued) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(segments) == 0 {
		return errors.New("the transcript is empty")
	}
	out, err := s.writer.Write(ctx, m, segments)
	if err != nil {
		return err
	}
	err = s.store.SaveMinutes(context.WithoutCancel(ctx), m.ID, out)
	if errors.Is(err, store.ErrNotQueued) {
		return nil // cancelled at the last moment
	}
	if err == nil {
		s.log.Info("minutes written", "decisions", len(out.Decisions), "actions", len(out.Actions))
	}
	return err
}
