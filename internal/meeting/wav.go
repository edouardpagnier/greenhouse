package meeting

import (
	"encoding/binary"
	"os"
	"time"
)

// SampleRate of the recordings: what speech recognition works with. They are
// mono, 16 bits: about 2 MB a minute for each track.
const SampleRate = 16000

const wavHeader = 44

// wavFile is a WAV file being written. Its header is refreshed by sync, and
// repairWAV fixes it after a crash: audio is never lost with the app.
type wavFile struct {
	f       *os.File
	samples int64
}

func createWAV(path string) (*wavFile, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	w := &wavFile{f: f}
	if err := w.writeHeader(); err != nil {
		f.Close()
		return nil, err
	}
	return w, nil
}

func (w *wavFile) write(s []int16) error {
	if len(s) == 0 {
		return nil
	}
	b := make([]byte, 2*len(s))
	for i, v := range s {
		binary.LittleEndian.PutUint16(b[2*i:], uint16(v))
	}
	if _, err := w.f.WriteAt(b, wavHeader+2*w.samples); err != nil {
		return err
	}
	w.samples += int64(len(s))
	return nil
}

// padTo adds silence up to a time.
func (w *wavFile) padTo(at time.Duration) error {
	missing := int64(at.Seconds()*SampleRate) - w.samples
	for missing > 0 {
		n := min(missing, SampleRate)
		if err := w.write(make([]int16, n)); err != nil {
			return err
		}
		missing -= n
	}
	return nil
}

func (w *wavFile) sync() error {
	if err := w.writeHeader(); err != nil {
		return err
	}
	return w.f.Sync()
}

func (w *wavFile) close() error {
	err := w.sync()
	if e := w.f.Close(); err == nil {
		err = e
	}
	return err
}

func (w *wavFile) writeHeader() error {
	size := uint32(2 * w.samples)
	h := make([]byte, 0, wavHeader)
	le := binary.LittleEndian
	h = append(h, "RIFF"...)
	h = le.AppendUint32(h, wavHeader-8+size)
	h = append(h, "WAVEfmt "...)
	h = le.AppendUint32(h, 16)
	h = le.AppendUint16(h, 1) // PCM
	h = le.AppendUint16(h, 1) // mono
	h = le.AppendUint32(h, SampleRate)
	h = le.AppendUint32(h, 2*SampleRate)
	h = le.AppendUint16(h, 2)
	h = le.AppendUint16(h, 16)
	h = append(h, "data"...)
	h = le.AppendUint32(h, size)
	_, err := w.f.WriteAt(h, 0)
	return err
}

func samplesDuration(n int64) time.Duration {
	return time.Duration(n) * time.Second / SampleRate
}

// repairWAV makes the header of a file left by a crash match its content, and
// returns its length.
func repairWAV(path string) (time.Duration, error) {
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return 0, err
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return 0, err
	}
	w := &wavFile{f: f, samples: max(0, info.Size()-wavHeader) / 2}
	return samplesDuration(w.samples), w.close()
}

// ReadWAV returns the samples of a recording.
func ReadWAV(path string) ([]int16, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(b) < wavHeader {
		return nil, nil
	}
	b = b[wavHeader:]
	out := make([]int16, len(b)/2)
	for i := range out {
		out[i] = int16(binary.LittleEndian.Uint16(b[2*i:]))
	}
	return out, nil
}

// WriteWAV creates a recording, readable by the user only.
func WriteWAV(path string, samples []int16) error {
	w, err := createWAV(path)
	if err != nil {
		return err
	}
	if err := w.write(samples); err != nil {
		w.f.Close()
		return err
	}
	return w.close()
}
