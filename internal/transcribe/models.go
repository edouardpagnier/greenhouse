package transcribe

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// Model is a file to download, at a fixed revision.
type Model struct {
	Name, URL, SHA256 string
	Size              int64
}

var (
	// WhisperModel is large-v3-turbo, quantized.
	WhisperModel = Model{
		Name:   "ggml-large-v3-turbo-q5_0.bin",
		URL:    "https://huggingface.co/ggerganov/whisper.cpp/resolve/5359861c739e955e79d9a303bcbc70fb988958b1/ggml-large-v3-turbo-q5_0.bin",
		SHA256: "394221709cd5ad1f40c46e6031ca61bce88931e6e088c188294c6d5a55ffa7e2",
		Size:   574041195,
	}
	// VoiceModel tells speech from silence.
	VoiceModel = Model{
		Name:   "ggml-silero-v6.2.0.bin",
		URL:    "https://huggingface.co/ggml-org/whisper-vad/resolve/9ffd54a1e1ee413ddf265af9913beaf518d1639b/ggml-silero-v6.2.0.bin",
		SHA256: "2aa269b785eeb53a82983a20501ddf7c1d9c48e33ab63a41391ac6c9f7fb6987",
		Size:   885098,
	}
)

// Models downloads models, only when the user asks for it.
type Models struct {
	Dir  string
	List []Model
}

const stalledAfter = time.Minute

// Path is where a model is, once downloaded.
func (m *Models) Path(f Model) string { return filepath.Join(m.Dir, f.Name) }

// Missing is the number of bytes left to download.
func (m *Models) Missing() int64 {
	var n int64
	for _, f := range m.List {
		if !m.has(f) {
			n += f.Size
		}
	}
	return n
}

func (m *Models) has(f Model) bool {
	info, err := os.Stat(m.Path(f))
	return err == nil && info.Size() == f.Size // its content was verified before it got this name
}

// Download fetches what is missing.
func (m *Models) Download(ctx context.Context, progress func(float64)) error {
	total, done := m.Missing(), int64(0)
	for _, f := range m.List {
		if m.has(f) {
			continue
		}
		err := m.fetch(ctx, f, func(n int) {
			done += int64(n)
			progress(float64(done) / float64(total))
		})
		if err != nil {
			return fmt.Errorf("download the speech model: %w", err)
		}
	}
	return nil
}

func (m *Models) fetch(ctx context.Context, f Model, received func(int)) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	stalled := time.AfterFunc(stalledAfter, func() { cancel(errors.New("the connection stalled")) })
	defer stalled.Stop()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, f.URL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "") // tell nothing more than needed
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return cause(ctx, err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("the server answered %s", res.Status)
	}
	part := m.Path(f) + ".part"
	out, err := os.OpenFile(part, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer os.Remove(part) // gone already if all went well
	defer out.Close()
	sum := sha256.New()
	body := io.TeeReader(io.LimitReader(res.Body, f.Size+1), writerFunc(func(p []byte) {
		stalled.Reset(stalledAfter)
		received(len(p))
	}))
	if _, err := io.Copy(io.MultiWriter(out, sum), body); err != nil {
		return cause(ctx, err)
	}
	if hex.EncodeToString(sum.Sum(nil)) != f.SHA256 {
		return errors.New("the file received is not the expected one")
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Rename(part, m.Path(f))
}

func cause(ctx context.Context, err error) error {
	if c := context.Cause(ctx); c != nil {
		return c
	}
	return err
}

type writerFunc func([]byte)

func (f writerFunc) Write(p []byte) (int, error) {
	f(p)
	return len(p), nil
}
