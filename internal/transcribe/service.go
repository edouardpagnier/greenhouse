// Package transcribe turns recorded meetings into text, on this computer. What
// was said never reaches the logs.
package transcribe

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/edouardpagnier/greenhouse/internal/domain"
	"github.com/edouardpagnier/greenhouse/internal/meeting"
	"github.com/edouardpagnier/greenhouse/internal/paths"
	"github.com/edouardpagnier/greenhouse/internal/store"
)

// Steps of a transcription.
const (
	StepDownload   = "downloading"
	StepTranscribe = "transcribing"
)

const (
	choiceKey  = "transcribe.choice"
	workPrefix = "work-"
)

// byDefault stands for the language of the settings.
const byDefault = "default"

// Choice is how the user wants meetings transcribed.
type Choice struct {
	// Language used when none is given.
	Language string `json:"language"`
	// Engines is the one to use for each language.
	Engines map[string]string `json:"engines"`
	// AllowDownload is true once the user agreed to download Whisper's model.
	AllowDownload bool `json:"allowDownload"`
	// KeepAudio keeps the audio of transcribed meetings, until it is turned off.
	KeepAudio bool `json:"keepAudio"`
}

// State describes what is in progress.
type State struct {
	MeetingID string // "" when only downloading
	Step      string // "" when nothing is in progress
	Progress  float64
	// Revision changes when the queue does, not with Progress.
	Revision int
	// DownloadFailed says why the last download did not work.
	DownloadFailed string
}

// Service transcribes meetings one after the other. The queue is in the
// database: it goes on after a restart.
type Service struct {
	Store   *store.Store
	Paths   paths.Paths
	Engines map[string]Engine
	Models  *Models // of Whisper
	// Changed is called when State changes, without any lock held. It must not
	// wait.
	Changed func()
	// Transcribed is called once the transcript of a meeting is saved.
	Transcribed func(meetingID string)
	Log         *slog.Logger

	wake chan struct{}

	mu       sync.Mutex
	state    State
	failed   map[string]string // by meeting, until the app quits
	download bool              // asked for, with or without a meeting
	cancel   context.CancelFunc
	done     chan struct{} // closed when the meeting in progress is over

	languagesOnce sync.Once
	languages     map[string][]string
}

// New returns a Service, whose Changed and Transcribed must be set. Nothing happens until Run.
func New(st *store.Store, p paths.Paths, engines map[string]Engine, models *Models, log *slog.Logger) *Service {
	return &Service{
		Store: st, Paths: p, Engines: engines, Models: models, Log: log,
		wake: make(chan struct{}, 1), failed: map[string]string{},
	}
}

// Available returns the languages of each engine that works here.
func (s *Service) Available() map[string][]string {
	s.languagesOnce.Do(func() {
		s.languages = map[string][]string{}
		for id, e := range s.Engines {
			if l := e.Languages(); len(l) > 0 {
				s.languages[id] = l
			}
		}
	})
	return s.languages
}

// Choice returns the last choice of the user, completed for what is available.
func (s *Service) Choice(ctx context.Context) Choice {
	c := Choice{}
	if _, err := s.Store.GetSetting(ctx, choiceKey, &c); err != nil {
		s.Log.Warn("read transcription choice", "err", err)
		c = Choice{KeepAudio: true} // never delete what the user may want to keep
	}
	if c.Engines == nil {
		c.Engines = map[string]string{}
	}
	can := func(engine, language string) bool { return slices.Contains(s.Available()[engine], language) }
	// On short tests macOS was as good in French and six times faster, Whisper
	// clearly better in English.
	for language, order := range map[string][]string{
		Auto: {Whisper}, French: {System, Whisper}, English: {Whisper, System},
	} {
		if can(c.Engines[language], language) {
			continue
		}
		delete(c.Engines, language)
		for _, e := range order {
			if can(e, language) {
				c.Engines[language] = e
				break
			}
		}
	}
	if c.Engines[c.Language] == "" {
		c.Language = French
		if c.Engines[Auto] != "" {
			c.Language = Auto
		}
	}
	return c
}

// SaveChoice stores the languages and engines chosen by the user.
func (s *Service) SaveChoice(ctx context.Context, c Choice) error {
	if c.Engines[c.Language] == "" {
		return errors.New("choose an engine for this language")
	}
	for language, e := range c.Engines {
		if !slices.Contains(s.Available()[e], language) {
			return errors.New("this language cannot be transcribed with this engine")
		}
	}
	before := s.Choice(ctx)
	c.AllowDownload = before.AllowDownload
	if err := s.Store.SetSetting(ctx, choiceKey, c); err != nil {
		return err
	}
	if before.KeepAudio && !c.KeepAudio {
		if err := s.deleteTranscribed(ctx); err != nil {
			return err
		}
	}
	s.changed() // what waited for Whisper may go on with another engine
	return nil
}

// Download gets Whisper's model now, and remembers that the user agreed.
func (s *Service) Download(ctx context.Context) error {
	c := s.Choice(ctx)
	c.AllowDownload = true
	if err := s.Store.SetSetting(ctx, choiceKey, c); err != nil {
		return err
	}
	s.mu.Lock()
	s.download = true
	s.state.DownloadFailed = ""
	s.mu.Unlock()
	s.changed()
	return nil
}

// State returns what is in progress.
func (s *Service) State() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}

// Failed says why the transcription of a meeting did not work.
func (s *Service) Failed(meetingID string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.failed[meetingID]
}

// NeedsDownload reports whether a waiting meeting needs the user's agreement to
// download Whisper's model.
func (s *Service) NeedsDownload(ctx context.Context, m domain.Meeting) bool {
	if m.Pending == "" {
		return false
	}
	c := s.Choice(ctx)
	return s.blocked(c, m)
}

func (s *Service) blocked(c Choice, m domain.Meeting) bool {
	return c.Engines[resolve(c, m)] == Whisper && !c.AllowDownload && s.Models.Missing() > 0
}

func resolve(c Choice, m domain.Meeting) string {
	if m.Pending == byDefault {
		return c.Language
	}
	return m.Pending
}

// Queue transcribes a recorded meeting as soon as possible. The language may be
// "" for the default.
func (s *Service) Queue(ctx context.Context, m domain.Meeting, language string) error {
	switch language {
	case "":
		language = byDefault
	case Auto, French, English:
	default:
		return errors.New("unknown language")
	}
	if m.Status != domain.MeetingRecorded || !m.HasAudio {
		return errors.New("this meeting has no audio to transcribe")
	}
	if err := s.Store.SetPending(ctx, m.ID, language); err != nil {
		return err
	}
	s.mu.Lock()
	delete(s.failed, m.ID)
	s.mu.Unlock()
	s.changed()
	return nil
}

// Cancel takes a meeting out of the queue and waits until nothing uses it. Its
// audio is kept.
func (s *Service) Cancel(ctx context.Context, meetingID string) error {
	err := s.Store.SetPending(ctx, meetingID, "")
	s.mu.Lock()
	var done chan struct{}
	if s.state.MeetingID == meetingID && s.done != nil {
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

// changed wakes Run up and tells the windows.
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

// next does one thing, and reports whether there was any.
func (s *Service) next(ctx context.Context) bool {
	s.mu.Lock()
	download := s.download
	s.download = false
	s.mu.Unlock()
	if download && s.Models.Missing() > 0 {
		s.work(ctx, "", StepDownload, func(ctx context.Context) error {
			err := s.Models.Download(ctx, s.progress(StepDownload, 0, 1))
			if err != nil && ctx.Err() == nil {
				s.Log.Error("download", "err", err)
				s.mu.Lock()
				s.state.DownloadFailed = err.Error()
				s.mu.Unlock()
			}
			return nil
		})
		return true
	}
	ms, err := s.Store.ListMeetings(ctx, "")
	if err != nil {
		if ctx.Err() == nil {
			s.Log.Error("read the transcription queue", "err", err)
		}
		return false
	}
	var c Choice
	for _, m := range slices.Backward(ms) { // oldest first
		if m.Pending == "" {
			continue
		}
		if c.Engines == nil {
			c = s.Choice(ctx)
		}
		if s.blocked(c, m) {
			continue
		}
		s.work(ctx, m.ID, StepTranscribe, func(ctx context.Context) error { return s.transcribe(ctx, m, c) })
		return true
	}
	return false
}

func (s *Service) work(parent context.Context, meetingID, step string, do func(context.Context) error) {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	done := make(chan struct{})
	s.mu.Lock()
	s.cancel, s.done = cancel, done
	s.state.MeetingID, s.state.Step, s.state.Progress = meetingID, step, 0
	s.state.Revision++
	s.mu.Unlock()
	// Cancelled between the reading of the queue and now?
	if ms, err := s.Store.ListMeetings(ctx, ""); meetingID != "" && (err != nil ||
		!slices.ContainsFunc(ms, func(m domain.Meeting) bool { return m.ID == meetingID && m.Pending != "" })) {
		cancel()
	}
	s.Changed()
	if err := do(ctx); err != nil && ctx.Err() == nil {
		s.Log.Error("transcribe meeting", "err", err)
		// Out of the queue: the user decides whether to try again.
		if err := s.Store.SetPending(parent, meetingID, ""); err != nil {
			s.Log.Error("update the transcription queue", "err", err)
			select { // do not try again and again
			case <-parent.Done():
			case <-time.After(time.Minute):
			}
		}
		s.mu.Lock()
		s.failed[meetingID] = err.Error()
		s.mu.Unlock()
	}
	s.mu.Lock()
	s.state.MeetingID, s.state.Step, s.state.Progress = "", "", 0
	s.state.Revision++
	s.done = nil
	s.mu.Unlock()
	close(done)
	s.Changed()
}

// Clean deletes what a crash or an error left: temporary files, and the audio
// of transcribed meetings unless the user keeps it. Before Run.
func (s *Service) Clean(ctx context.Context) error {
	left, err := filepath.Glob(filepath.Join(s.Paths.MeetingsRoot(), "*", "*", workPrefix+"*"))
	dictations, e := filepath.Glob(filepath.Join(s.Paths.RunDir(), dictationPrefix+"*"))
	left, err = append(left, dictations...), errors.Join(err, e)
	for _, dir := range left {
		err = errors.Join(err, os.RemoveAll(dir))
	}
	if s.Choice(ctx).KeepAudio {
		return err
	}
	return errors.Join(err, s.deleteTranscribed(ctx))
}

// deleteTranscribed deletes the audio of transcribed meetings.
func (s *Service) deleteTranscribed(ctx context.Context) error {
	ms, err := s.Store.ListMeetings(ctx, "")
	for _, m := range ms {
		if m.HasTranscript && m.HasAudio {
			err = errors.Join(err, s.deleteAudio(ctx, m))
		}
	}
	return err
}

func (s *Service) deleteAudio(ctx context.Context, m domain.Meeting) error {
	dir, err := s.Paths.MeetingDir(m.TopicID, m.ID)
	if err != nil {
		return err
	}
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	return s.Store.AudioDeleted(ctx, m.ID)
}

func (s *Service) progress(step string, from, to float64) func(float64) {
	last := -1
	return func(p float64) {
		p = from + (to-from)*max(0, min(1, p))
		if int(100*p) == last {
			return
		}
		last = int(100 * p)
		s.mu.Lock()
		s.state.Step, s.state.Progress = step, p
		s.mu.Unlock()
		s.Changed()
	}
}

func (s *Service) transcribe(ctx context.Context, m domain.Meeting, c Choice) error {
	language := resolve(c, m)
	engineID := c.Engines[language]
	engine := s.Engines[engineID]
	if engine == nil {
		return errors.New("no engine can transcribe this language here")
	}
	dir, err := s.Paths.MeetingDir(m.TopicID, m.ID)
	if err != nil {
		return err
	}
	if engineID == Whisper && s.Models.Missing() > 0 {
		if err := s.Models.Download(ctx, s.progress(StepDownload, 0, 1)); err != nil {
			return err
		}
	}
	work, err := os.MkdirTemp(dir, workPrefix) // 0700
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)

	micFile, othersFile := filepath.Join(dir, string(meeting.Microphone)+".wav"), filepath.Join(dir, string(meeting.System)+".wav")
	speaker, start := domain.SpeakerRoom, 0.0
	var others []turn
	if m.Mode == domain.MeetingCall {
		speaker, start = domain.SpeakerMe, 0.5
		words, found, err := engine.Transcribe(ctx, othersFile, work, language, s.progress(StepTranscribe, 0, 0.5))
		if err != nil {
			return err
		}
		others = turns(domain.SpeakerOthers, words)
		if len(others) > 0 && (found == French || found == English) {
			language = found // a few words of the user are not enough to tell
		}
		if micFile, err = withoutEcho(micFile, othersFile, work); err != nil {
			return err
		}
	}
	words, found, err := engine.Transcribe(ctx, micFile, work, language, s.progress(StepTranscribe, start, 1))
	if err != nil {
		return err
	}
	if language == Auto {
		language = found
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	segments := conversation(turns(speaker, words), others)
	if len(segments) == 0 {
		return errors.New("no speech was found in this recording")
	}
	if err := s.Store.SaveTranscript(context.Background(), m.ID, engineID, language, segments); err != nil {
		return err
	}
	s.Log.Info("meeting transcribed", "engine", engineID, "language", language, "segments", len(segments))
	if s.Choice(context.Background()).KeepAudio { // asked now: it may have changed meanwhile
		s.Log.Info("audio kept")
	} else if err := s.deleteAudio(context.Background(), m); err != nil {
		s.Log.Error("delete the audio, Clean will try again", "err", err)
	}
	s.Transcribed(m.ID)
	return nil
}

func withoutEcho(mic, others, work string) (string, error) {
	a, err := meeting.ReadWAV(mic)
	if err != nil {
		return "", err
	}
	b, err := meeting.ReadWAV(others)
	if err != nil {
		return "", err
	}
	out := filepath.Join(work, "me.wav")
	return out, meeting.WriteWAV(out, removeEcho(a, b))
}

// dictationPrefix names the folders of dictations, in the run directory.
const dictationPrefix = "dictation-"

// Dictate turns a few words to Claude into text, in the language and with the
// engine of the settings. Nothing is kept: the audio is deleted at once.
func (s *Service) Dictate(ctx context.Context, samples []int16) (string, error) {
	if len(samples) < meeting.SampleRate/3 {
		return "", nil
	}
	c := s.Choice(ctx)
	engineID := c.Engines[c.Language]
	engine := s.Engines[engineID]
	if engine == nil {
		return "", errors.New("no engine can transcribe speech here")
	}
	if engineID == Whisper && s.Models.Missing() > 0 {
		return "", errors.New("download Whisper's model in the settings first")
	}
	if err := os.MkdirAll(s.Paths.RunDir(), 0o700); err != nil {
		return "", err
	}
	work, err := os.MkdirTemp(s.Paths.RunDir(), dictationPrefix) // 0700
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(work)
	wav := filepath.Join(work, "dictation.wav")
	if err := meeting.WriteWAV(wav, samples); err != nil {
		return "", err
	}
	words, _, err := engine.Transcribe(ctx, wav, work, c.Language, func(float64) {})
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for _, w := range words {
		b.WriteString(w.Text)
	}
	return strings.Join(strings.Fields(b.String()), " "), nil
}
