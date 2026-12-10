package meeting

import (
	"context"
	"encoding/binary"
	"errors"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/edouardpagnier/greenhouse/internal/clock"
	"github.com/edouardpagnier/greenhouse/internal/domain"
	"github.com/edouardpagnier/greenhouse/internal/garden"
	"github.com/edouardpagnier/greenhouse/internal/paths"
	"github.com/edouardpagnier/greenhouse/internal/store"
)

func tone(freq, rate float64, n int) []float32 {
	out := make([]float32, n)
	for i := range out {
		out[i] = float32(0.5 * math.Sin(2*math.Pi*freq*float64(i)/rate))
	}
	return out
}

func rms(s []int16) float64 {
	sum := 0.0
	for _, v := range s {
		sum += float64(v) * float64(v) / 32767 / 32767
	}
	return math.Sqrt(sum / float64(len(s)))
}

func TestResampler(t *testing.T) {
	for _, rate := range []float64{16000, 24000, 44100, 48000, 96000, 8000} {
		convert := func(freq float64) []int16 {
			r := newResampler(rate)
			in := tone(freq, rate, int(rate))
			var out []int16
			for len(in) > 0 { // in uneven pieces
				n := min(len(in), 701)
				out = append(out, r.process(in[:n])...)
				in = in[n:]
			}
			return out
		}
		out := convert(1000)
		if d := SampleRate - len(out); d < 0 || d > 100 {
			t.Errorf("%v Hz: %d samples for a second", rate, len(out))
		}
		for i, v := range out[200 : len(out)-200] {
			want := 0.5 * math.Sin(2*math.Pi*1000*float64(i+200)/SampleRate)
			if math.Abs(float64(v)/32767-want) > 0.01 {
				t.Errorf("%v Hz: sample %d is %v, want %v", rate, i, float64(v)/32767, want)
				break
			}
		}
		if rate > 2*10000 { // above what 16 kHz can hold: removed, not folded
			if l := rms(convert(10000)[200:]); l > 0.005 {
				t.Errorf("%v Hz: 10 kHz left at %v", rate, l)
			}
		}
	}
}

// fakeStream gives a constant, at 16 kHz, as time goes by.
type fakeStream struct {
	mu      sync.Mutex
	pending []float32
	changed bool
	closed  bool
}

func (s *fakeStream) Rate() float64 { return SampleRate }
func (s *fakeStream) Read(buf []float32) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := copy(buf, s.pending)
	s.pending = s.pending[n:]
	return n
}
func (s *fakeStream) Changed() bool { return s.changed }
func (s *fakeStream) Close()        { s.closed = true }
func (s *fakeStream) feed(level float32, d time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for range int(d.Seconds() * SampleRate) {
		s.pending = append(s.pending, level)
	}
}

func readWAV(t *testing.T, path string) []int16 {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(b[:4]) != "RIFF" || int(binary.LittleEndian.Uint32(b[40:])) != len(b)-wavHeader || int(binary.LittleEndian.Uint32(b[4:])) != len(b)-8 {
		t.Fatalf("bad header %q for %d bytes", b[:wavHeader], len(b))
	}
	out := make([]int16, (len(b)-wavHeader)/2)
	for i := range out {
		out[i] = int16(binary.LittleEndian.Uint16(b[wavHeader+2*i:]))
	}
	return out
}

func TestTrackFollowsTheDevice(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.wav")
	f, err := createWAV(path)
	if err != nil {
		t.Fatal(err)
	}
	first, second := &fakeStream{}, &fakeStream{}
	missing := true
	tr := &track{stream: first, file: f, log: slog.New(slog.DiscardHandler), open: func(Source) (Stream, error) {
		if missing {
			return nil, errors.New("no device")
		}
		return second, nil
	}}
	first.feed(0.9, time.Second) // before the start
	tr.start()
	step := func(at time.Duration) {
		t.Helper()
		if err := tr.step(at); err != nil {
			t.Fatal(err)
		}
	}
	first.feed(0.25, time.Second)
	step(time.Second)
	first.changed = true
	step(time.Second) // unplugged, and nothing else there
	if !first.closed || tr.stream != nil {
		t.Fatal("old device still in use")
	}
	missing = false
	step(2 * time.Second) // too early to try again
	if tr.stream != nil {
		t.Fatal("tried again at once")
	}
	step(4 * time.Second)
	second.feed(0.5, time.Second)
	step(5 * time.Second)
	if err := tr.finish(6 * time.Second); err != nil {
		t.Fatal(err)
	}
	s := readWAV(t, path)
	if len(s) != 6*SampleRate {
		t.Fatalf("%d samples", len(s))
	}
	for at, want := range map[float64]float64{0.5: 0.25, 2: 0, 3.9: 0, 4.5: 0.5, 5.5: 0} {
		if got := float64(s[int(at*SampleRate)]) / 32767; math.Abs(got-want) > 0.01 {
			t.Errorf("at %v s: %v, want %v", at, got, want)
		}
	}
}

func TestTrackReopensAStalledDevice(t *testing.T) {
	f, _ := createWAV(filepath.Join(t.TempDir(), "a.wav"))
	defer f.f.Close()
	opened := 0
	tr := &track{stream: &fakeStream{}, file: f, log: slog.New(slog.DiscardHandler), open: func(Source) (Stream, error) {
		opened++
		return &fakeStream{}, nil
	}}
	tr.start()
	tr.step(time.Second)
	if opened != 0 {
		t.Fatal("reopened too early")
	}
	tr.step(stallAfter)
	if opened != 1 {
		t.Fatal("not reopened")
	}
}

type fakeAudio struct {
	mu       sync.Mutex
	refused  error
	missing  Source
	streams  map[Source]*fakeStream
	awake    int
	recorded []string
}

func (a *fakeAudio) Allowed() error { return a.refused }
func (a *fakeAudio) Open(s Source) (Stream, error) {
	if s == a.missing {
		return nil, errors.New("not available")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.streams[s] = &fakeStream{}
	return a.streams[s], nil
}
func (a *fakeAudio) KeepAwake() func() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.awake++
	return func() { a.mu.Lock(); a.awake--; a.mu.Unlock() }
}

func newRecorder(t *testing.T) (*Recorder, *fakeAudio) {
	t.Helper()
	p := paths.Paths{Root: t.TempDir()}
	if err := p.EnsureBase(); err != nil {
		t.Fatal(err)
	}
	s, err := store.Open(context.Background(), p.Database())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	log := slog.New(slog.DiscardHandler)
	a := &fakeAudio{streams: map[Source]*fakeStream{}}
	return &Recorder{
		Garden: garden.New(s, clock.Real{}, p, nil, log), Store: s, Paths: p, Clock: clock.Real{}, Audio: a, Changed: func() {}, Recorded: func(m domain.Meeting, l string) { a.recorded = append(a.recorded, m.ID+" "+l) }, Log: log,
	}, a
}

func TestRecordACall(t *testing.T) {
	r, a := newRecorder(t)
	ctx := context.Background()
	tp, _ := r.Garden.Plant(ctx, "Project", "")
	m, err := r.Start(ctx, tp.ID, domain.MeetingCall)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.Start(ctx, tp.ID, domain.MeetingRoom); err != ErrBusy {
		t.Fatal(err)
	}
	if !r.RecordingIn(tp.ID) || r.Delete(ctx, m.ID) == nil {
		t.Fatal("a recording in progress must be protected")
	}
	a.streams[Microphone].feed(0.5, 300*time.Millisecond)
	a.streams[System].feed(0.25, 300*time.Millisecond)
	time.Sleep(700 * time.Millisecond)
	if s := r.State(); s.MicLevel != 0.5 || s.SystemLevel != 0.25 || s.Meeting.Duration == 0 {
		t.Errorf("%+v", s)
	}
	r.Stop("en")
	r.Stop("fr") // harmless
	if len(a.recorded) != 1 || a.recorded[0] != m.ID+" en" {
		t.Error(a.recorded)
	}
	if r.State().Recording || a.awake != 0 || !a.streams[System].closed {
		t.Error("still recording")
	}
	ms, _ := r.List(ctx, tp.ID)
	if len(ms) != 1 || ms[0].Status != domain.MeetingRecorded || ms[0].Duration < 600*time.Millisecond {
		t.Fatalf("%+v", ms)
	}
	dir, _ := r.Paths.MeetingDir(tp.ID, m.ID)
	for name, want := range map[string]float64{"me.wav": 0.5, "others.wav": 0.25} {
		path := filepath.Join(dir, name)
		if got := float64(readWAV(t, path)[2000]) / 32767; math.Abs(got-want) > 0.01 {
			t.Errorf("%s: %v", name, got)
		}
		if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
			t.Errorf("%s: %v", name, info.Mode())
		}
	}
	if err := r.Delete(ctx, m.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Error("audio left behind")
	}
}

func TestRecordWithoutATopic(t *testing.T) {
	r, a := newRecorder(t)
	ctx := context.Background()
	a.refused = errors.New("refused")
	if _, err := r.Start(ctx, "", domain.MeetingRoom); err != a.refused {
		t.Fatal(err)
	}
	a.refused, a.missing = nil, System
	if _, err := r.Start(ctx, "", domain.MeetingCall); err == nil || !a.streams[Microphone].closed {
		t.Fatal("started without the sound of the computer", err)
	}
	if ts, _ := r.Garden.Active(ctx); len(ts) != 0 {
		t.Fatal("planted for nothing")
	}
	m, err := r.Start(ctx, "", domain.MeetingRoom) // needs no system audio
	if err != nil {
		t.Fatal(err)
	}
	r.Close()
	if ts, _ := r.Garden.Active(ctx); len(ts) != 1 || ts[0].ID != m.TopicID {
		t.Fatalf("%+v", ts)
	}
	if _, err := r.Start(ctx, "", domain.MeetingRoom); err != ErrBusy {
		t.Fatal("started while quitting")
	}
}

func TestRecoverKeepsATranscribedMeeting(t *testing.T) {
	r, a := newRecorder(t)
	ctx := context.Background()
	tp, _ := r.Garden.Plant(ctx, "Project", "")
	// Its end was not saved, then its audio was deleted once transcribed.
	m := domain.Meeting{ID: domain.NewID(), TopicID: tp.ID, Mode: domain.MeetingRoom, Status: domain.MeetingRecording, StartedAt: time.Now()}
	if err := errors.Join(r.Store.SaveMeeting(ctx, m), r.Store.SaveTranscript(ctx, m.ID, "whisper", "fr", []domain.Segment{{Text: "Hello."}}), r.Recover(ctx)); err != nil {
		t.Fatal(err)
	}
	if ms, _ := r.List(ctx, ""); len(ms) != 1 || ms[0].Status != domain.MeetingRecorded || !ms[0].HasTranscript || len(a.recorded) != 0 {
		t.Fatalf("%+v %v", ms, a.recorded)
	}
}

func TestRecoverAfterACrash(t *testing.T) {
	r, a := newRecorder(t)
	ctx := context.Background()
	tp, _ := r.Garden.Plant(ctx, "Project", "")
	crashed := func(samples int) domain.Meeting {
		m := domain.Meeting{ID: domain.NewID(), TopicID: tp.ID, Mode: domain.MeetingRoom, Status: domain.MeetingRecording, StartedAt: time.Now()}
		if err := r.Store.SaveMeeting(ctx, m); err != nil {
			t.Fatal(err)
		}
		dir, _ := r.Paths.MeetingDir(tp.ID, m.ID)
		os.MkdirAll(dir, 0o700)
		w, err := createWAV(filepath.Join(dir, "me.wav"))
		if err != nil {
			t.Fatal(err)
		}
		w.write(make([]int16, samples))
		w.f.Close() // the header still says 0
		return m
	}
	kept := crashed(3 * SampleRate)
	crashed(0)
	if err := r.Recover(ctx); err != nil {
		t.Fatal(err)
	}
	if len(a.recorded) != 1 || a.recorded[0] != kept.ID+" " {
		t.Error(a.recorded)
	}
	ms, _ := r.List(ctx, "")
	if len(ms) != 1 || ms[0].ID != kept.ID || ms[0].Status != domain.MeetingRecorded || ms[0].Duration != 3*time.Second {
		t.Fatalf("%+v", ms)
	}
	dir, _ := r.Paths.MeetingDir(tp.ID, kept.ID)
	if n := len(readWAV(t, filepath.Join(dir, "me.wav"))); n != 3*SampleRate {
		t.Error(n)
	}

	// Deleting the topic deletes its recordings.
	r.Garden.Harvest(ctx, tp.ID)
	if err := r.Garden.Purge(ctx, tp.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Error("audio left behind")
	}
	if ms, _ := r.List(ctx, ""); len(ms) != 0 {
		t.Errorf("%+v", ms)
	}
}
