package meeting

import (
	"errors"
	"sync"
	"time"
)

// MaxDictation bounds what a dictation keeps.
const MaxDictation = 3 * time.Minute

// ErrNotListening means that there is no dictation to stop.
var ErrNotListening = errors.New("not listening")

// Dictation records the microphone in memory while the user holds a key, to
// write to Claude. Nothing is written to disk here.
type Dictation struct {
	Audio Audio

	mu      sync.Mutex
	stop    chan struct{} // closed to end the dictation in progress
	done    chan struct{} // closed once it ended
	samples []int16
	err     error
}

// Start listens to the microphone, after asking for it if the user never
// answered. A dictation in progress is dropped.
func (d *Dictation) Start() error {
	d.Cancel()
	if err := d.Audio.Allowed(); err != nil {
		return err
	}
	s, err := d.Audio.Open(Microphone)
	if err != nil {
		return err
	}
	stop, done := make(chan struct{}), make(chan struct{})
	d.mu.Lock()
	d.stop, d.done, d.samples, d.err = stop, done, nil, nil
	d.mu.Unlock()
	t := &track{stream: s}
	t.start()
	go func() {
		defer close(done)
		defer s.Close()
		tick := time.NewTicker(50 * time.Millisecond)
		defer tick.Stop()
		limit := int(MaxDictation.Seconds() * SampleRate)
		take := func() {
			for n := s.Read(t.buf); n > 0; n = s.Read(t.buf) {
				d.mu.Lock()
				if len(d.samples) < limit {
					d.samples = append(d.samples, t.rs.process(t.buf[:n])...)
				}
				d.mu.Unlock()
			}
		}
		for {
			take()
			if s.Changed() { // headphones plugged in: what was said is kept
				d.mu.Lock()
				d.err = errors.New("the microphone changed")
				d.mu.Unlock()
				return
			}
			select {
			case <-stop:
				take() // what came since the last tick
				return
			case <-tick.C:
			}
		}
	}()
	return nil
}

// Stop ends the dictation and returns what was heard, at SampleRate.
func (d *Dictation) Stop() ([]int16, error) {
	d.mu.Lock()
	stop, done := d.stop, d.done
	d.stop = nil
	d.mu.Unlock()
	if stop == nil {
		return nil, ErrNotListening
	}
	close(stop)
	<-done
	d.mu.Lock()
	defer d.mu.Unlock()
	s := d.samples
	d.samples = nil
	if len(s) == 0 && d.err != nil {
		return nil, d.err
	}
	return s, nil
}

// Cancel ends the dictation in progress, if any, and forgets it.
func (d *Dictation) Cancel() {
	_, _ = d.Stop()
}
