// Package meeting records meetings on two tracks: the microphone and the
// sound of the computer. Audio stays in private files on this computer, and
// nothing about its content is logged.
package meeting

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/edouardpagnier/greenhouse/internal/clock"
	"github.com/edouardpagnier/greenhouse/internal/domain"
	"github.com/edouardpagnier/greenhouse/internal/garden"
	"github.com/edouardpagnier/greenhouse/internal/paths"
	"github.com/edouardpagnier/greenhouse/internal/store"
)

// Audio is the sound system of the platform.
type Audio interface {
	// Allowed asks the user for the microphone if they never answered, and
	// waits. The error says what to do about a refusal.
	Allowed() error
	Open(Source) (Stream, error)
	// KeepAwake prevents the computer from going to sleep by itself until the
	// returned function is called.
	KeepAwake() func()
}

// ErrBusy means that a meeting is already being recorded.
var ErrBusy = errors.New("a meeting is already being recorded")

const (
	pollEvery   = 100 * time.Millisecond
	reportEvery = 500 * time.Millisecond
	syncEvery   = 5 * time.Second

	micSilence    = 5 * time.Second
	systemSilence = 20 * time.Second
)

// State describes the recording in progress, if any.
type State struct {
	Recording bool
	Meeting   domain.Meeting // its Duration is the time elapsed
	// Peak levels since the last report, from 0 to 1.
	MicLevel, SystemLevel float32
	// MicSilent: the microphone gives no signal at all. Even a quiet room
	// makes some noise, so it is off or refused.
	MicSilent bool
	// SystemSilent: nothing heard from the computer since the start. Nobody
	// may have talked yet, or macOS refuses without saying so.
	SystemSilent bool
	// Failed says why the last recording stopped by itself.
	Failed string
}

// Recorder records one meeting at a time.
type Recorder struct {
	Garden *garden.Garden
	Store  *store.Store
	Paths  paths.Paths
	Clock  clock.Clock
	Audio  Audio
	// Changed is called when State changes. It must not wait.
	Changed func()
	// Recorded is called once a meeting is saved, with the language given to
	// Stop.
	Recorded func(m domain.Meeting, language string)
	Log      *slog.Logger

	mu       sync.Mutex
	starting bool
	closed   bool
	state    State
	language string        // to transcribe the recording in progress in
	stop     chan struct{} // closed to stop the recording in progress
	done     chan struct{} // closed once it is saved
}

// State returns the recording in progress.
func (r *Recorder) State() State {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.state
}

// RecordingIn reports whether a meeting of the topic is being recorded.
func (r *Recorder) RecordingIn(topicID string) bool {
	s := r.State()
	return s.Recording && s.Meeting.TopicID == topicID
}

// Start records a meeting in a topic. With "" it plants one. It returns once
// macOS has its answers about permissions and audio is being recorded.
func (r *Recorder) Start(ctx context.Context, topicID string, mode domain.MeetingMode) (domain.Meeting, error) {
	var m domain.Meeting
	if !mode.Valid() {
		return m, errors.New("invalid meeting mode")
	}
	r.mu.Lock()
	if r.starting || r.state.Recording || r.closed {
		r.mu.Unlock()
		return m, ErrBusy
	}
	r.starting = true
	r.mu.Unlock()
	defer func() {
		r.mu.Lock()
		r.starting = false
		r.mu.Unlock()
	}()

	if topicID != "" {
		if err := r.growing(ctx, topicID); err != nil {
			return m, err
		}
	}
	if err := r.Audio.Allowed(); err != nil {
		return m, err
	}
	tracks, err := r.openTracks(mode)
	if err != nil {
		return m, err
	}
	fail := func(err error) (domain.Meeting, error) {
		for _, t := range tracks {
			t.closeStream()
			if t.file != nil {
				t.file.f.Close()
			}
		}
		return domain.Meeting{}, err
	}

	// Permissions may have taken a while.
	now := r.Clock.Now()
	if topicID == "" {
		t, err := r.Garden.Plant(ctx, "Meeting of "+now.Format("2 January, 15:04"), "")
		if err != nil {
			return fail(err)
		}
		topicID = t.ID
	} else if err := r.growing(ctx, topicID); err != nil {
		return fail(err)
	}
	m = domain.Meeting{ID: domain.NewID(), TopicID: topicID, Mode: mode, Status: domain.MeetingRecording, StartedAt: now, HasAudio: true}
	dir, err := r.Paths.MeetingDir(topicID, m.ID)
	if err != nil {
		return fail(err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fail(err)
	}
	for _, t := range tracks {
		if t.file, err = createWAV(filepath.Join(dir, string(t.source)+".wav")); err != nil {
			os.RemoveAll(dir)
			return fail(err)
		}
	}
	if err := r.Store.SaveMeeting(ctx, m); err != nil {
		os.RemoveAll(dir)
		return fail(err)
	}

	r.mu.Lock()
	if r.closed { // the app is quitting
		r.mu.Unlock()
		r.Store.DeleteMeeting(ctx, m.ID)
		os.RemoveAll(dir)
		return fail(ErrBusy)
	}
	r.state = State{Recording: true, Meeting: m}
	r.language = ""
	r.stop, r.done = make(chan struct{}), make(chan struct{})
	stop, done := r.stop, r.done
	r.mu.Unlock()
	start := r.Clock.Now()
	for _, t := range tracks {
		t.start()
	}
	go func() {
		defer close(done)
		defer r.Audio.KeepAwake()()
		r.run(m, start, tracks, stop)
	}()
	r.tend(m.TopicID)
	r.Log.Info("meeting recording started", "mode", mode)
	r.Changed()
	return m, nil
}

// Stop ends the recording in progress and waits until it is saved. The language
// is the one to transcribe it in, "" for the default.
func (r *Recorder) Stop(language string) {
	r.mu.Lock()
	if !r.state.Recording {
		r.mu.Unlock()
		return
	}
	stop, done := r.stop, r.done
	select {
	case <-stop:
	default:
		r.language = language
		close(stop)
	}
	r.mu.Unlock()
	<-done
}

// Close stops for good, when the app quits.
func (r *Recorder) Close() {
	r.mu.Lock()
	r.closed = true
	r.mu.Unlock()
	r.Stop("")
}

func (r *Recorder) growing(ctx context.Context, topicID string) error {
	t, err := r.Garden.Get(ctx, topicID)
	if err == nil && t.Status != domain.StatusActive {
		err = errors.New("topic is not growing")
	}
	return err
}

func (r *Recorder) openTracks(mode domain.MeetingMode) ([]*track, error) {
	sources := []Source{Microphone}
	if mode == domain.MeetingCall {
		sources = append(sources, System)
	}
	var tracks []*track
	for _, src := range sources {
		s, err := r.Audio.Open(src)
		if err != nil {
			for _, t := range tracks {
				t.closeStream()
			}
			return nil, err
		}
		tracks = append(tracks, &track{source: src, open: r.Audio.Open, log: r.Log, stream: s})
	}
	return tracks, nil
}

func (r *Recorder) run(m domain.Meeting, start time.Time, tracks []*track, stop <-chan struct{}) {
	tick := time.NewTicker(pollEvery)
	defer tick.Stop()
	var (
		failure              error
		lastReport, lastSync time.Duration
	)
	for stopped := false; !stopped && failure == nil; {
		select {
		case <-stop:
			stopped = true
		case <-tick.C:
		}
		at := r.Clock.Now().Sub(start)
		syncNow := at-lastSync >= syncEvery
		for _, t := range tracks {
			err := t.step(at)
			if err == nil && syncNow {
				err = t.file.sync()
			}
			if err != nil && failure == nil {
				failure = err
			}
		}
		if syncNow {
			lastSync = at
		}
		if at-lastReport >= reportEvery {
			lastReport = at
			r.report(tracks, at)
		}
	}

	at := r.Clock.Now().Sub(start)
	m.Status = domain.MeetingRecorded
	for _, t := range tracks {
		if err := t.finish(at); err != nil && failure == nil {
			failure = err
		}
		m.Duration = max(m.Duration, samplesDuration(t.file.samples))
	}
	next := State{}
	if failure != nil {
		r.Log.Error("meeting recording stopped", "err", failure)
		next.Failed = "The recording stopped: " + failure.Error() + ". What was recorded until then is kept."
	}
	// If this fails, Recover does it on the next launch.
	if err := r.Store.SaveMeeting(context.Background(), m); err != nil {
		r.Log.Error("save meeting", "err", err)
	}
	r.mu.Lock()
	language := r.language
	r.mu.Unlock()
	r.Recorded(m, language)
	r.mu.Lock()
	r.state = next
	r.mu.Unlock()
	r.Log.Info("meeting recording ended", "duration", m.Duration.Round(time.Second))
	r.tend(m.TopicID)
	r.Changed()
}

func (r *Recorder) report(tracks []*track, at time.Duration) {
	r.mu.Lock()
	r.state.Meeting.Duration = at
	for _, t := range tracks {
		if t.source == Microphone {
			r.state.MicLevel, r.state.MicSilent = t.takePeak(), at-t.lastLoud > micSilence
		} else {
			r.state.SystemLevel, r.state.SystemSilent = t.takePeak(), !t.heard && at > systemSilence
		}
	}
	r.mu.Unlock()
	r.Changed()
}

// tend: a meeting takes care of its topic. It also tells the windows.
func (r *Recorder) tend(topicID string) {
	if _, err := r.Garden.Tend(context.Background(), topicID); err != nil {
		r.Log.Warn("tend topic after meeting", "err", err)
	}
}

// List returns the meetings of a topic, latest first.
func (r *Recorder) List(ctx context.Context, topicID string) ([]domain.Meeting, error) {
	return r.Store.ListMeetings(ctx, topicID)
}

// Delete deletes a meeting and its audio. The caller must have asked the user
// for confirmation.
func (r *Recorder) Delete(ctx context.Context, id string) error {
	m, err := r.Find(ctx, id)
	if err != nil {
		return err
	}
	if s := r.State(); s.Recording && s.Meeting.ID == id {
		return errors.New("stop the recording first")
	}
	if err := r.remove(ctx, m); err != nil {
		return err
	}
	r.tend(m.TopicID)
	return nil
}

// Find returns a meeting.
func (r *Recorder) Find(ctx context.Context, id string) (domain.Meeting, error) {
	ms, err := r.Store.ListMeetings(ctx, "")
	if err != nil {
		return domain.Meeting{}, err
	}
	for _, m := range ms {
		if m.ID == id {
			return m, nil
		}
	}
	return domain.Meeting{}, errors.New("meeting not found")
}

func (r *Recorder) remove(ctx context.Context, m domain.Meeting) error {
	dir, err := r.Paths.MeetingDir(m.TopicID, m.ID)
	if err != nil {
		return err
	}
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	return r.Store.DeleteMeeting(ctx, m.ID)
}

// Recover completes the meetings that were being recorded when the app
// crashed. It must run before any recording.
func (r *Recorder) Recover(ctx context.Context) error {
	ms, err := r.Store.ListMeetings(ctx, "")
	if err != nil {
		return err
	}
	for _, m := range ms {
		if m.Status != domain.MeetingRecording {
			continue
		}
		dir, err := r.Paths.MeetingDir(m.TopicID, m.ID)
		if err != nil {
			return err
		}
		failed := false
		for _, src := range []Source{Microphone, System} {
			d, err := repairWAV(filepath.Join(dir, string(src)+".wav"))
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				r.Log.Error("repair recording", "err", err)
				failed = true
			}
			m.Duration = max(m.Duration, d)
		}
		if failed {
			continue // keep everything, try again next time
		}
		if m.Duration == 0 && !m.HasTranscript {
			err = r.remove(ctx, m)
		} else {
			m.Status = domain.MeetingRecorded
			err = r.Store.SaveMeeting(ctx, m)
		}
		if err != nil {
			return err
		}
		if m.Duration > 0 && !m.HasTranscript {
			r.Recorded(m, "")
		}
		r.Log.Info("meeting recovered after a crash", "duration", m.Duration.Round(time.Second))
	}
	return nil
}
