package meeting

import (
	"log/slog"
	"math"
	"time"
)

// Source is what a track records.
type Source string

const (
	// Microphone is the user, or everyone in the room.
	Microphone Source = "me"
	// System is the sound of the computer: the others in a call.
	System Source = "others"
)

// Stream delivers the samples of a source, mixed down to mono.
type Stream interface {
	Rate() float64
	// Read takes the samples received since the last call, without waiting.
	Read(buf []float32) int
	// Changed reports that the stream no longer follows the device in use: it
	// must be opened again.
	Changed() bool
	Close()
}

const (
	stallAfter = 2 * time.Second
	retryEvery = 2 * time.Second
)

// track records one source in one file. Times are since the start of the
// recording.
type track struct {
	source Source
	open   func(Source) (Stream, error)
	log    *slog.Logger
	file   *wavFile

	stream Stream // nil while the device is missing
	rs     *resampler
	buf    []float32

	lastData time.Duration // samples received
	lastLoud time.Duration // sound heard, however low
	heard    bool
	peak     float32 // since the last takePeak
	retryAt  time.Duration
}

// start begins with what the stream hears from now on.
func (t *track) start() {
	t.buf = make([]float32, 16384)
	for t.stream.Read(t.buf) > 0 {
	}
	t.rs = newResampler(t.stream.Rate())
}

// step records what came since the last call. When the device changes
// (headphones plugged in), it goes on with the new one, and silence fills the
// gap: the two tracks stay aligned.
func (t *track) step(at time.Duration) error {
	if t.stream != nil {
		for {
			n := t.stream.Read(t.buf)
			if n == 0 {
				break
			}
			t.lastData = at
			for _, s := range t.buf[:n] {
				if a := float32(math.Abs(float64(s))); a > 0 {
					t.peak, t.lastLoud, t.heard = max(t.peak, a), at, true
				}
			}
			if err := t.file.write(t.rs.process(t.buf[:n])); err != nil {
				return err
			}
		}
		if !t.stream.Changed() && at-t.lastData < stallAfter {
			return nil
		}
		t.closeStream()
		t.retryAt = at
	}
	if at < t.retryAt {
		return nil
	}
	s, err := t.open(t.source)
	if err != nil {
		t.log.Warn("reopen audio device", "track", t.source, "err", err)
		t.retryAt = at + retryEvery
		return nil
	}
	t.stream, t.rs, t.lastData = s, newResampler(s.Rate()), at
	return t.file.padTo(at)
}

func (t *track) closeStream() {
	if t.stream != nil {
		t.stream.Close()
		t.stream = nil
	}
}

func (t *track) takePeak() float32 {
	p := t.peak
	t.peak = 0
	return p
}

// finish ends the file at the given time.
func (t *track) finish(at time.Duration) error {
	t.closeStream()
	err := t.file.padTo(at)
	if e := t.file.close(); err == nil {
		err = e
	}
	return err
}
