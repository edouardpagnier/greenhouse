//go:build unix

package term

import (
	"bytes"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestRingKeepsTailAndOffsets(t *testing.T) {
	r := NewRing(10)
	r.Write([]byte("hello "))
	r.Write([]byte("world"))
	off, data := r.Snapshot()
	if off != 0 || string(data) != "hello world" { // 11 <= 12.5: not trimmed yet
		t.Fatalf("got %d %q", off, data)
	}
	r.Write([]byte("!!!"))
	off, data = r.Snapshot()
	if r.Total() != 14 || off+int64(len(data)) != 14 || len(data) > 10 {
		t.Fatalf("total %d off %d data %q", r.Total(), off, data)
	}
}

func TestRingCutsAtLineBreak(t *testing.T) {
	r := NewRing(8)
	r.Write([]byte("aaaa\x1b[31mbb\ncccc"))
	off, data := r.Snapshot()
	if string(data) != "cccc" || off != 12 {
		t.Fatalf("got %d %q", off, data)
	}
}

type recorder struct {
	mu    sync.Mutex
	out   bytes.Buffer
	next  int64
	gaps  bool
	exits chan int
}

func newRecorder() *recorder { return &recorder{exits: make(chan int, 4)} }

func (r *recorder) callbacks() Callbacks {
	return Callbacks{
		Output: func(_ string, off int64, d []byte) {
			r.mu.Lock()
			defer r.mu.Unlock()
			if off != r.next {
				r.gaps = true
			}
			r.next = off + int64(len(d))
			r.out.Write(d)
		},
		Exit: func(_ string, code int) { r.exits <- code },
	}
}

func (r *recorder) text() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.out.String()
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func sh(script string, cols, rows uint16) Spec {
	return Spec{Path: "/bin/sh", Args: []string{"-c", script}, Dir: "/", Env: []string{"PATH=/usr/bin:/bin"}, Cols: cols, Rows: rows}
}

func TestStartOutputExitAndRestart(t *testing.T) {
	rec := newRecorder()
	m := NewManager(1<<16, rec.callbacks(), nil)
	if err := m.Start("a", sh("stty size; echo hi; exit 3", 100, 30)); err != nil {
		t.Fatal(err)
	}
	if code := <-rec.exits; code != 3 {
		t.Fatalf("exit code %d", code)
	}
	if got := rec.text(); !strings.Contains(got, "30 100") || !strings.Contains(got, "hi") {
		t.Fatalf("output %q", got)
	}
	s := m.Snapshot("a")
	if !s.Exists || s.Running || s.ExitCode != 3 || string(s.Data) != rec.text() {
		t.Fatalf("snapshot %+v", s)
	}
	if err := m.Write("a", []byte("x")); err != ErrNotRunning {
		t.Fatalf("write after exit: %v", err)
	}

	// Restarting keeps offsets increasing.
	if err := m.Start("a", sh("echo again", 80, 24)); err != nil {
		t.Fatal(err)
	}
	<-rec.exits
	if rec.gaps {
		t.Fatal("output offsets have gaps")
	}
	if s := m.Snapshot("a"); !strings.HasSuffix(strings.TrimSpace(string(s.Data)), "again") {
		t.Fatalf("snapshot after restart %q", s.Data)
	}
	if s := m.Snapshot("missing"); s.Exists {
		t.Fatal("unknown key exists")
	}
}

func TestWriteResizeAndStop(t *testing.T) {
	rec := newRecorder()
	m := NewManager(1<<16, rec.callbacks(), nil)
	// Reads a line, echoes it, prints the size after SIGWINCH, then waits.
	script := `trap 'stty size' WINCH; read line; echo "got:$line"; while :; do sleep 1; done`
	if err := m.Start("b", sh(script, 80, 24)); err != nil {
		t.Fatal(err)
	}
	if err := m.Start("b", sh("true", 80, 24)); err == nil {
		t.Fatal("second start of a running terminal succeeded")
	}
	if err := m.Write("b", []byte("ping\n")); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "echo", func() bool { return strings.Contains(rec.text(), "got:ping") })
	if err := m.Resize("b", 120, 40); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "resize", func() bool { return strings.Contains(rec.text(), "40 120") })
	if !m.Running("b") {
		t.Fatal("not running")
	}
	m.Stop("b", 2*time.Second)
	<-rec.exits
	if m.Running("b") {
		t.Fatal("still running after stop")
	}
}

func TestStopKillsStubbornProcess(t *testing.T) {
	rec := newRecorder()
	m := NewManager(1<<16, rec.callbacks(), nil)
	if err := m.Start("c", sh(`trap '' HUP; echo ready; while :; do sleep 1; done`, 80, 24)); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "ready", func() bool { return strings.Contains(rec.text(), "ready") })
	start := time.Now()
	m.StopAll(200 * time.Millisecond)
	if m.Running("c") || time.Since(start) > 3*time.Second {
		t.Fatal("stubborn process not killed")
	}
	m.Forget("c", time.Second)
	if m.Snapshot("c").Exists {
		t.Fatal("forgotten terminal still exists")
	}
}
