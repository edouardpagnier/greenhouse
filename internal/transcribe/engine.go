package transcribe

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Engines. Both run on this computer, as separate programs next to the app:
// their memory is freed at the end, and a crash does not take the app along.
const (
	Whisper = "whisper"
	System  = "system" // the one of macOS
)

// Languages. Auto is for Whisper only.
const (
	Auto    = "auto"
	French  = "fr"
	English = "en"
)

// Word is a word, or a few, with the time it was said.
type Word struct {
	Start, End time.Duration
	Text       string // with its leading space
}

// Engine turns an audio file into words.
type Engine interface {
	// Languages it can transcribe here; none if it is not available.
	Languages() []string
	// Transcribe returns the words and their language. It may write in work.
	Transcribe(ctx context.Context, wav, work, language string, progress func(float64)) ([]Word, string, error)
}

func helper(dir, name string) string {
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(dir, name)
}

// WhisperEngine runs whisper.cpp.
type WhisperEngine struct {
	Dir    string // of the program
	Models *Models
}

func (w *WhisperEngine) program() string { return helper(w.Dir, "greenhouse-whisper") }

// Languages implements Engine.
func (w *WhisperEngine) Languages() []string {
	if _, err := os.Stat(w.program()); err != nil {
		return nil
	}
	return []string{Auto, French, English}
}

// An example of the expected style: without it, French often comes without
// punctuation.
var whisperPrompts = map[string]string{
	French:  "Bonjour à tous. Merci d'être là, on commence ? Oui, allons-y.",
	English: "Hello, everyone. Thanks for joining, shall we start? Yes, let's go.",
	Auto:    "Hello, everyone. Bonjour à tous : on commence ?",
}

var whisperProgress = regexp.MustCompile(`progress = *(\d+)%`)

// Transcribe implements Engine.
func (w *WhisperEngine) Transcribe(ctx context.Context, wav, work, language string, progress func(float64)) ([]Word, string, error) {
	out := filepath.Join(work, "whisper")
	cmd := exec.CommandContext(ctx, w.program(),
		"--model", w.Models.Path(WhisperModel), "--vad", "--vad-model", w.Models.Path(VoiceModel), // silence makes it invent text
		"--language", language, "--prompt", whisperPrompts[language], "--carry-initial-prompt",
		"--max-len", "1", "--split-on-word", // one word at a time, with its time
		"--print-progress", "--output-json", "--output-file", out, "--file", wav)
	err := run(cmd, nil, func(line []byte) {
		if m := whisperProgress.FindSubmatch(line); m != nil {
			if n, err := strconv.Atoi(string(m[1])); err == nil {
				progress(float64(n) / 100)
			}
		}
	})
	if err != nil {
		return nil, "", err
	}
	b, err := os.ReadFile(out + ".json")
	if err != nil {
		return nil, "", err
	}
	return parseWhisper(b)
}

func parseWhisper(b []byte) ([]Word, string, error) {
	var res struct {
		Result        struct{ Language string }
		Transcription []struct {
			Offsets struct{ From, To int64 }
			Text    string
		}
	}
	// A word cut in the middle of a character is not valid UTF-8.
	if err := json.Unmarshal(bytes.ToValidUTF8(b, nil), &res); err != nil {
		return nil, "", fmt.Errorf("read the result of whisper: %w", err)
	}
	var words []Word
	for _, s := range res.Transcription {
		if strings.TrimSpace(s.Text) != "" {
			words = append(words, Word{
				Start: time.Duration(s.Offsets.From) * time.Millisecond, End: time.Duration(s.Offsets.To) * time.Millisecond, Text: s.Text,
			})
		}
	}
	return words, res.Result.Language, nil
}

// SystemEngine runs SpeechAnalyzer, from macOS 26.
type SystemEngine struct{ Dir string }

func (s *SystemEngine) program() string { return helper(s.Dir, "greenhouse-speech") }

type speechLine struct {
	Languages []string
	Progress  *float64
	Start     float64
	End       float64
	Text      string
	Error     string
}

// Languages implements Engine.
func (s *SystemEngine) Languages() []string {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	// On an older macOS the program does not even start.
	b, err := exec.CommandContext(ctx, s.program(), "languages").Output()
	var l speechLine
	if err != nil || json.Unmarshal(b, &l) != nil {
		return nil
	}
	return slices.DeleteFunc(l.Languages, func(l string) bool { return l != French && l != English })
}

// Transcribe implements Engine.
func (s *SystemEngine) Transcribe(ctx context.Context, wav, _, language string, progress func(float64)) ([]Word, string, error) {
	var (
		words  []Word
		failed error
	)
	err := run(exec.CommandContext(ctx, s.program(), "transcribe", language, wav), func(line []byte) {
		var l speechLine
		switch err := json.Unmarshal(line, &l); {
		case err != nil:
			failed = errors.New("unexpected answer from the speech recognition of macOS")
		case l.Error != "":
			failed = errors.New(l.Error)
		case l.Progress != nil:
			progress(*l.Progress)
		case strings.TrimSpace(l.Text) != "":
			words = append(words, Word{Start: seconds(l.Start), End: seconds(l.End), Text: l.Text})
		}
	}, nil)
	if failed != nil {
		err = failed
	}
	return words, language, err
}

func seconds(s float64) time.Duration { return time.Duration(s * float64(time.Second)) }

// run gives each line of the output to a function, or drops it: it may hold
// what was said, and must never reach the logs.
func run(cmd *exec.Cmd, stdout, stderr func([]byte)) error {
	cmd.WaitDelay = 2 * time.Second
	var done []chan struct{}
	var pipes []*io.PipeWriter
	lines := func(fn func([]byte)) io.Writer {
		if fn == nil {
			return nil
		}
		r, w := io.Pipe()
		end := make(chan struct{})
		done, pipes = append(done, end), append(pipes, w)
		go func() {
			defer close(end)
			sc := bufio.NewScanner(r)
			sc.Buffer(nil, 1<<20)
			for sc.Scan() {
				fn(sc.Bytes())
			}
			io.Copy(io.Discard, r)
		}()
		return w
	}
	if w := lines(stdout); w != nil {
		cmd.Stdout = w
	}
	if w := lines(stderr); w != nil {
		cmd.Stderr = w
	}
	err := cmd.Run()
	for i, w := range pipes {
		w.Close()
		<-done[i]
	}
	if err != nil {
		return fmt.Errorf("the speech recognition program failed: %w", err)
	}
	return nil
}
