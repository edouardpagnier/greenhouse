package meeting

import (
	"errors"
	"testing"
	"time"
)

func TestDictation(t *testing.T) {
	a := &fakeAudio{streams: map[Source]*fakeStream{}}
	d := &Dictation{Audio: a}
	if _, err := d.Stop(); !errors.Is(err, ErrNotListening) {
		t.Fatal(err)
	}
	if err := d.Start(); err != nil {
		t.Fatal(err)
	}
	s := a.streams[Microphone]
	s.feed(0.5, time.Second)
	time.Sleep(150 * time.Millisecond)
	s.feed(0.5, time.Second)
	got, err := d.Stop()
	if err != nil || len(got) < SampleRate*19/10 || len(got) > 2*SampleRate || !s.closed {
		t.Fatalf("%d samples, %v, closed %v", len(got), err, s.closed)
	}
	if _, err := d.Stop(); !errors.Is(err, ErrNotListening) {
		t.Fatal(err)
	}

	// Starting again drops what was not stopped.
	if err := d.Start(); err != nil {
		t.Fatal(err)
	}
	a.streams[Microphone].feed(0.5, time.Second)
	time.Sleep(100 * time.Millisecond)
	first := a.streams[Microphone]
	if err := d.Start(); err != nil {
		t.Fatal(err)
	}
	if got, _ := d.Stop(); len(got) != 0 || !first.closed {
		t.Fatalf("%d samples kept", len(got))
	}

	a.refused = errors.New("refused")
	if err := d.Start(); err == nil {
		t.Fatal("started without the microphone")
	}
}
