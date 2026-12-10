package transcribe

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"math"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/edouardpagnier/greenhouse/internal/clock"
	"github.com/edouardpagnier/greenhouse/internal/domain"
	"github.com/edouardpagnier/greenhouse/internal/garden"
	"github.com/edouardpagnier/greenhouse/internal/meeting"
	"github.com/edouardpagnier/greenhouse/internal/paths"
	"github.com/edouardpagnier/greenhouse/internal/store"
)

// voice is noise in syllables, in its own bands.
func voice(seed uint64, seconds, from, to int) []float64 {
	r := rand.New(rand.NewPCG(seed, 1))
	out := make([]float64, seconds*meeting.SampleRate)
	var freqs, phases [12]float64
	level := 0.0
	for i := range out {
		if i%3200 == 0 {
			level = r.Float64()
			for k := range freqs {
				freqs[k], phases[k] = 150+3000*r.Float64(), 7*r.Float64()
			}
		}
		if i < from*meeting.SampleRate || i >= to*meeting.SampleRate {
			continue
		}
		for k := range freqs {
			out[i] += 400 * level * math.Sin(phases[k]+2*math.Pi*freqs[k]*float64(i)/meeting.SampleRate)
		}
	}
	return out
}

func samples(s []float64) []int16 {
	out := make([]int16, len(s))
	for i, v := range s {
		out[i] = int16(v)
	}
	return out
}

func energy(s []int16, from, to int) float64 {
	sum := 1.0
	for _, v := range s[from*meeting.SampleRate : to*meeting.SampleRate] {
		sum += float64(v) * float64(v)
	}
	return sum
}

func TestRemoveEcho(t *testing.T) {
	others := voice(1, 30, 0, 20)
	user := voice(2, 30, 15, 28)
	r := rand.New(rand.NewPCG(3, 1))
	mic := make([]float64, len(others))
	for i := range mic {
		mic[i] = user[i] + 5*r.NormFloat64()
		if i > 2500 { // late, softer, with a reflection
			mic[i] += 0.3*others[i-1500] + 0.1*others[i-2500]
		}
	}
	before := samples(mic)
	after := removeEcho(before, samples(others))
	if len(after) != len(before) {
		t.Fatal(len(after))
	}
	if left := energy(after, 1, 14) / energy(before, 1, 14); left > 0.02 {
		t.Errorf("%.3f of the echo left", left)
	}
	if left := energy(after, 16, 19) / energy(samples(user), 16, 19); left < 0.4 {
		t.Errorf("only %.2f of the user left while both talk", left)
	}
	if left := energy(after, 21, 28) / energy(before, 21, 28); left < 0.95 {
		t.Errorf("only %.2f of the user left when alone", left)
	}

	// With headphones the user stays whole, even over the others.
	alone := samples(voice(2, 30, 5, 28))
	if left := energy(removeEcho(alone, samples(others)), 6, 19) / energy(alone, 6, 19); left < 0.7 {
		t.Errorf("headphones: only %.2f of the user left", left)
	}
	if got := removeEcho(alone, make([]int16, len(alone))); energy(got, 6, 19) < 0.99*energy(alone, 6, 19) {
		t.Error("changed without any echo")
	}
	if got := removeEcho(alone[:100], nil); len(got) != 100 {
		t.Error("short recording")
	}
}

func word(at float64, text string) Word {
	return Word{Start: seconds(at), End: seconds(at + 0.3), Text: text}
}

func TestConversation(t *testing.T) {
	others := turns(domain.SpeakerOthers, []Word{
		word(0, " Shall"), word(0.4, " we"), word(0.8, " start"), {seconds(1.2), seconds(9), " now?"}, // stretched over the answer
		word(9, " Good."), word(12, " ..."),
	})
	mic := turns(domain.SpeakerMe, []Word{
		word(0.1, " shall"), word(0.5, " we"), word(0.9, " start"), word(1.3, " now"), // echo
		word(4, " Yes,"), word(4.4, " go"), word(6.5, " ahead."),
	})
	want := []domain.Segment{
		{Speaker: domain.SpeakerOthers, StartMs: 0, Text: "Shall we start now?"},
		{Speaker: domain.SpeakerMe, StartMs: 4000, Text: "Yes, go ahead."},
		{Speaker: domain.SpeakerOthers, StartMs: 9000, Text: "Good."},
	}
	if got := conversation(mic, others); !reflect.DeepEqual(got, want) {
		t.Errorf("%+v", got)
	}
}

func TestRejoinASentence(t *testing.T) {
	got := turns(domain.SpeakerMe, []Word{word(8, " Yes,"), word(8.4, " but"), word(36, " I"), word(50, " think"), word(50.4, " so.")})
	if len(got) != 2 || got[0].text != " Yes, but" { // "I" is a capital: it may be a new sentence
		t.Errorf("%+v", got)
	}
	got = turns(domain.SpeakerMe, []Word{word(1, " No."), word(8, " Oui,"), word(8.4, " mais"), word(36, " je"), word(36.4, " pense.")})
	if len(got) != 2 || got[1].text != " Oui, mais je pense." || got[1].start != 36*time.Second {
		t.Errorf("%+v", got)
	}
}

func TestParseWhisper(t *testing.T) {
	words, language, err := parseWhisper([]byte(`{"result":{"language":"fr"},"transcription":[
		{"offsets":{"from":100,"to":350},"text":" d'accord` + "\xc3" + `"},{"offsets":{"from":350,"to":350},"text":" "}]}`))
	if err != nil || language != French || len(words) != 1 || words[0] != (Word{100 * time.Millisecond, 350 * time.Millisecond, " d'accord"}) {
		t.Errorf("%+v %q %v", words, language, err)
	}
}

func TestDownload(t *testing.T) {
	content := []byte("the model")
	sum := sha256.Sum256(content)
	answer := []byte("something else")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(answer) }))
	defer srv.Close()
	f := Model{Name: "m.bin", URL: srv.URL, SHA256: hex.EncodeToString(sum[:]), Size: int64(len(content))}
	m := &Models{Dir: t.TempDir(), List: []Model{f}}
	if err := m.Download(context.Background(), func(float64) {}); err == nil || m.Missing() != f.Size {
		t.Fatal("accepted another file")
	}
	if left, _ := os.ReadDir(m.Dir); len(left) != 0 {
		t.Fatal("left", left)
	}
	answer = content
	last := 0.0
	if err := m.Download(context.Background(), func(p float64) { last = p }); err != nil || last != 1 || m.Missing() != 0 {
		t.Fatal(err, last)
	}
	srv.Close() // not asked again
	if err := m.Download(context.Background(), func(float64) {}); err != nil {
		t.Fatal(err)
	}
}

type fakeEngine struct {
	transcribed []string
	languages   []string
	asked       []string
	words       map[string][]Word // by file name
	err         error
	wait        bool
}

func (e *fakeEngine) Languages() []string { return e.languages }
func (e *fakeEngine) Transcribe(ctx context.Context, wav, work, language string, progress func(float64)) ([]Word, string, error) {
	e.asked = append(e.asked, filepath.Base(wav)+" "+language)
	progress(0.5)
	if e.wait {
		<-ctx.Done()
		return nil, "", ctx.Err()
	}
	if language == Auto {
		language = French
	}
	return e.words[filepath.Base(wav)], language, e.err
}

func newService(t *testing.T) (*Service, domain.Meeting, map[string]*fakeEngine) {
	t.Helper()
	ctx := context.Background()
	p := paths.Paths{Root: t.TempDir()}
	if err := p.EnsureBase(); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(ctx, p.Database())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	log := slog.New(slog.DiscardHandler)
	tp, err := garden.New(st, clock.Real{}, p, nil, log).Plant(ctx, "Project", "")
	if err != nil {
		t.Fatal(err)
	}
	m := domain.Meeting{ID: domain.NewID(), TopicID: tp.ID, Mode: domain.MeetingCall, Status: domain.MeetingRecorded, StartedAt: time.Now()}
	if err := st.SaveMeeting(ctx, m); err != nil {
		t.Fatal(err)
	}
	m.HasAudio = true
	dir, _ := p.MeetingDir(tp.ID, m.ID)
	os.MkdirAll(dir, 0o700)
	for _, name := range []string{"me.wav", "others.wav"} {
		if err := meeting.WriteWAV(filepath.Join(dir, name), make([]int16, 1000)); err != nil {
			t.Fatal(err)
		}
	}
	words := map[string][]Word{"others.wav": {word(0, " Bonjour.")}, "me.wav": {word(5, " Salut.")}}
	fakes := map[string]*fakeEngine{
		Whisper: {languages: []string{Auto, French, English}, words: words}, System: {languages: []string{French, English}, words: words},
	}
	s := New(st, p, map[string]Engine{Whisper: fakes[Whisper], System: fakes[System]}, &Models{Dir: p.ModelsDir()}, log)
	s.Transcribed = func(id string) { fakes[Whisper].transcribed = append(fakes[Whisper].transcribed, id) }
	s.Changed = func() { s.State() } // as the app does: no lock may be held
	if err := s.Store.SetSetting(ctx, choiceKey, Choice{Language: Auto}); err != nil {
		t.Fatal(err)
	}
	return s, m, fakes
}

// start runs the queue in the background, until the returned function is called.
func start(s *Service) func() {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); s.Run(ctx) }()
	return func() { cancel(); <-done }
}

func (s *Service) get(t *testing.T, id string) domain.Meeting {
	t.Helper()
	ms, err := s.Store.ListMeetings(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range ms {
		if m.ID == id {
			return m
		}
	}
	t.Fatal("no meeting")
	return domain.Meeting{}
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

func TestTranscribeWhenRecorded(t *testing.T) {
	s, m, fakes := newService(t)
	ctx := context.Background()
	if c := s.Choice(ctx); c.Language != Auto || c.Engines[Auto] != Whisper || c.Engines[French] != System || c.Engines[English] != Whisper {
		t.Fatalf("%+v", c)
	}
	dir, _ := s.Paths.MeetingDir(m.TopicID, m.ID)
	defer start(s)()
	if err := s.Queue(ctx, m, ""); err != nil {
		t.Fatal(err)
	}
	eventually(t, "transcript", func() bool { return s.State().Step == "" && !s.get(t, m.ID).HasAudio })
	if got := fakes[Whisper].transcribed; len(got) != 1 || got[0] != m.ID {
		t.Error(got)
	}
	if want := []string{"others.wav auto", "me.wav fr"}; !reflect.DeepEqual(fakes[Whisper].asked, want) {
		t.Errorf("%v", fakes[Whisper].asked)
	}
	got, err := s.Store.Transcript(ctx, m.ID)
	if err != nil || len(got) != 2 || got[0].Speaker != domain.SpeakerOthers || got[1] != (domain.Segment{Speaker: domain.SpeakerMe, StartMs: 5000, Text: "Salut."}) {
		t.Fatalf("%+v %v", got, err)
	}
	if m = s.get(t, m.ID); m.Pending != "" || m.Engine != Whisper || m.Language != French {
		t.Errorf("%+v", m)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Error("audio left")
	}
	if s.Queue(ctx, m, "") == nil {
		t.Error("queued without audio")
	}
}

func TestLanguageGivenWhenStopping(t *testing.T) {
	s, m, fakes := newService(t)
	defer start(s)()
	if s.Queue(context.Background(), m, "de") == nil {
		t.Error("unknown language")
	}
	if err := s.Queue(context.Background(), m, French); err != nil {
		t.Fatal(err)
	}
	eventually(t, "transcript", func() bool { return !s.get(t, m.ID).HasAudio })
	if len(fakes[System].asked) != 2 || len(fakes[Whisper].asked) != 0 {
		t.Error("not the engine of this language")
	}
}

func TestQueueSurvivesARestart(t *testing.T) {
	s, m, fakes := newService(t)
	ctx := context.Background()
	fakes[Whisper].wait = true
	quit := start(s)
	s.Queue(ctx, m, "")
	eventually(t, "start", func() bool { return s.State().Progress > 0 })
	quit()
	if m := s.get(t, m.ID); m.Pending == "" || !m.HasAudio || s.Failed(m.ID) != "" {
		t.Fatalf("%+v", m)
	}
	fakes[Whisper].wait = false
	defer start(s)()
	eventually(t, "transcript", func() bool { return s.get(t, m.ID).HasTranscript })
}

func TestAudioIsKeptWhenItFails(t *testing.T) {
	s, m, fakes := newService(t)
	ctx := context.Background()
	dir, _ := s.Paths.MeetingDir(m.TopicID, m.ID)
	kept := func() {
		t.Helper()
		eventually(t, "end", func() bool { return s.State().Step == "" && s.get(t, m.ID).Pending == "" })
		if left, _ := os.ReadDir(dir); len(left) != 2 {
			t.Errorf("%v", left)
		}
		if got, _ := s.Store.Transcript(ctx, m.ID); got != nil {
			t.Errorf("%+v", got)
		}
	}
	fakes[Whisper].err = errors.New("crashed")
	quit := start(s)
	s.Queue(ctx, m, "")
	eventually(t, "failure", func() bool { return s.Failed(m.ID) != "" })
	kept()
	quit()
	fakes[Whisper].err, fakes[Whisper].words = nil, nil // nobody talks
	quit = start(s)
	s.Queue(ctx, m, "")
	eventually(t, "failure", func() bool { return s.Failed(m.ID) != "" })
	kept()
	quit()
	fakes[Whisper].wait = true
	defer start(s)()
	s.Queue(ctx, m, "")
	eventually(t, "start", func() bool { return s.State().Progress > 0 })
	if err := s.Cancel(ctx, m.ID); err != nil || s.Failed(m.ID) != "" {
		t.Error(err, s.Failed(m.ID))
	}
	kept()
}

func TestWhisperWaitsForTheUsersAgreement(t *testing.T) {
	content := []byte("the model")
	sum := sha256.Sum256(content)
	asked := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { asked = true; w.Write(content) }))
	defer srv.Close()
	s, m, _ := newService(t)
	ctx := context.Background()
	s.Models.List = []Model{{Name: "m.bin", URL: srv.URL, SHA256: hex.EncodeToString(sum[:]), Size: int64(len(content))}}
	quit := start(s)
	s.Queue(ctx, m, "")
	time.Sleep(100 * time.Millisecond)
	quit()
	if asked || !s.NeedsDownload(ctx, s.get(t, m.ID)) {
		t.Fatal("downloaded without asking")
	}
	defer start(s)()
	if err := s.Download(ctx); err != nil {
		t.Fatal(err)
	}
	eventually(t, "transcript", func() bool { return s.get(t, m.ID).HasTranscript })
}

func TestDictate(t *testing.T) {
	s, _, fakes := newService(t)
	ctx := context.Background()
	fakes[Whisper].words["dictation.wav"] = []Word{word(0, " Fix"), word(1, " the  DNS,"), word(2, " please.")}
	fakes[System].words = map[string][]Word{"dictation.wav": {word(0, " Répare le DNS.")}}
	if text, err := s.Dictate(ctx, make([]int16, 100)); text != "" || err != nil || len(fakes[Whisper].asked) > 0 {
		t.Fatal("transcribed a click", text, err)
	}
	s.Models.List = []Model{{Name: "m.bin", Size: 1}}
	if _, err := s.Dictate(ctx, make([]int16, meeting.SampleRate)); err == nil {
		t.Fatal("Whisper ran without its model")
	}
	s.Models.List = nil // downloaded
	if text, err := s.Dictate(ctx, make([]int16, meeting.SampleRate)); text != "Fix the DNS, please." || err != nil {
		t.Fatalf("%q %v", text, err)
	}
	s.Store.SetSetting(ctx, choiceKey, Choice{Language: French})
	if text, _ := s.Dictate(ctx, make([]int16, meeting.SampleRate)); text != "Répare le DNS." || fakes[System].asked[0] != "dictation.wav fr" {
		t.Fatalf("%q %v", text, fakes[System].asked)
	}
	if left, _ := os.ReadDir(s.Paths.RunDir()); len(left) != 0 {
		t.Fatalf("audio left: %v", left)
	}
}

func TestClean(t *testing.T) {
	s, m, _ := newService(t)
	ctx := context.Background()
	dir, _ := s.Paths.MeetingDir(m.TopicID, m.ID)
	os.MkdirAll(filepath.Join(dir, workPrefix+"1"), 0o700)
	os.MkdirAll(filepath.Join(s.Paths.RunDir(), dictationPrefix+"1"), 0o700)
	if err := s.Clean(ctx); err != nil {
		t.Fatal(err)
	}
	if left, _ := os.ReadDir(s.Paths.RunDir()); len(left) != 0 {
		t.Errorf("dictation left: %v", left)
	}
	if left, _ := os.ReadDir(dir); len(left) != 2 {
		t.Errorf("%v", left)
	}
	s.Store.SaveTranscript(ctx, m.ID, Whisper, French, []domain.Segment{})
	if err := s.Clean(ctx); err != nil || s.get(t, m.ID).HasAudio {
		t.Error("audio of a transcribed meeting left", err)
	}
}

func TestUnreadableChoiceDeletesNothing(t *testing.T) {
	s, m, _ := newService(t)
	ctx := context.Background()
	s.Store.SaveTranscript(ctx, m.ID, Whisper, French, []domain.Segment{})
	s.Store.SetSetting(ctx, choiceKey, "damaged")
	if err := s.Clean(ctx); err != nil || !s.get(t, m.ID).HasAudio {
		t.Error("audio deleted", err)
	}
}

func TestKeepAudioUntilTurnedOff(t *testing.T) {
	s, m, _ := newService(t)
	ctx := context.Background()
	dir, _ := s.Paths.MeetingDir(m.TopicID, m.ID)
	c := s.Choice(ctx)
	c.KeepAudio = true
	if err := s.SaveChoice(ctx, c); err != nil {
		t.Fatal(err)
	}
	defer start(s)()
	s.Queue(ctx, m, "")
	eventually(t, "transcript", func() bool { return s.State().Step == "" && s.get(t, m.ID).HasTranscript })
	if err := s.Clean(ctx); err != nil { // the next launch
		t.Fatal(err)
	}
	if left, _ := os.ReadDir(dir); len(left) != 2 || !s.get(t, m.ID).HasAudio {
		t.Errorf("%v", left)
	}
	waiting := domain.Meeting{ID: domain.NewID(), TopicID: m.TopicID, Mode: m.Mode, Status: m.Status, StartedAt: m.StartedAt}
	if err := s.Store.SaveMeeting(ctx, waiting); err != nil {
		t.Fatal(err)
	}
	c.KeepAudio = false
	if err := s.SaveChoice(ctx, c); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) || s.get(t, m.ID).HasAudio {
		t.Error("audio left")
	}
	if !s.get(t, waiting.ID).HasAudio {
		t.Error("audio that is not transcribed yet was deleted")
	}
}

func TestChoice(t *testing.T) {
	s, _, _ := newService(t)
	ctx := context.Background()
	c := s.Choice(ctx)
	c.Language, c.Engines[English], c.AllowDownload = English, System, true
	if err := s.SaveChoice(ctx, c); err != nil {
		t.Fatal(err)
	}
	if got := s.Choice(ctx); got.Language != English || got.Engines[English] != System || got.AllowDownload {
		t.Errorf("%+v", got)
	}
	c.Engines[Auto] = System
	if s.SaveChoice(ctx, c) == nil {
		t.Error("macOS cannot detect the language")
	}
}

func TestChoiceWithoutTheSystemEngine(t *testing.T) {
	s, _, fakes := newService(t)
	fakes[System].languages = nil
	if c := s.Choice(context.Background()); c.Engines[French] != Whisper {
		t.Errorf("%+v", c)
	}
}
