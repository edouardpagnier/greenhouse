package term

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"sync"
	"time"

	"github.com/creack/pty"
)

// ErrNotRunning is returned when writing to a terminal whose process ended.
var ErrNotRunning = errors.New("terminal is not running")

// Spec describes the process to run in a terminal.
type Spec struct {
	// Path is the absolute path of the program; Args excludes argv[0].
	Path string
	Args []string
	Dir  string
	Env  []string
	Cols uint16
	Rows uint16
}

// Snapshot is the state of one terminal, enough to redraw it.
type Snapshot struct {
	// Exists is false when no process was ever started for this key.
	Exists   bool
	Running  bool
	ExitCode int
	// Offset is the absolute offset of Data's first byte.
	Offset int64
	Data   []byte
}

// Callbacks receive terminal activity. They are called from the reader and
// waiter goroutines: they must not block for long. Output for one key is
// delivered in order.
type Callbacks struct {
	// Output receives bytes produced by the process, with the absolute
	// offset of their first byte.
	Output func(key string, offset int64, data []byte)
	// Exit is called once the process has ended and its output is drained.
	Exit func(key string, code int)
}

// Manager owns one terminal per key (a topic id).
type Manager struct {
	mu         sync.Mutex
	terms      map[string]*terminal
	cb         Callbacks
	scrollback int
	log        *slog.Logger
}

type terminal struct {
	key string

	mu       sync.Mutex
	ring     *Ring
	pty      *os.File
	proc     *os.Process
	running  bool
	exitCode int
	done     chan struct{} // closed when the current process is finalised
}

// NewManager returns a manager keeping scrollback bytes of output per
// terminal.
func NewManager(scrollback int, cb Callbacks, log *slog.Logger) *Manager {
	if log == nil {
		log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	if cb.Output == nil {
		cb.Output = func(string, int64, []byte) {}
	}
	if cb.Exit == nil {
		cb.Exit = func(string, int) {}
	}
	return &Manager{terms: map[string]*terminal{}, cb: cb, scrollback: scrollback, log: log}
}

func (m *Manager) get(key string) *terminal {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.terms[key]
}

// Start runs spec in a new pseudo-terminal under key. Output of a previous,
// ended process for the same key is kept: offsets keep increasing.
func (m *Manager) Start(key string, spec Spec) error {
	m.mu.Lock()
	t := m.terms[key]
	if t == nil {
		t = &terminal{key: key, ring: NewRing(m.scrollback)}
		m.terms[key] = t
	}
	m.mu.Unlock()

	t.mu.Lock()
	defer t.mu.Unlock()
	if t.running {
		return fmt.Errorf("terminal %s is already running", key)
	}
	cmd := exec.Command(spec.Path, spec.Args...)
	cmd.Dir = spec.Dir
	cmd.Env = spec.Env
	size := &pty.Winsize{Cols: orDefault(spec.Cols, 80), Rows: orDefault(spec.Rows, 24)}
	// pty.StartWithSize makes the child a session leader with the pty as
	// its controlling terminal: its process group id is its pid.
	f, err := pty.StartWithSize(cmd, size)
	if err != nil {
		return fmt.Errorf("start %s: %w", spec.Path, err)
	}
	t.pty, t.proc, t.running, t.exitCode = f, cmd.Process, true, 0
	t.done = make(chan struct{})
	m.log.Info("terminal started", "key", key, "pid", cmd.Process.Pid)

	readerDone := make(chan struct{})
	go m.read(t, f, readerDone)
	go m.wait(t, cmd, f, readerDone, t.done)
	return nil
}

func (m *Manager) read(t *terminal, f *os.File, done chan<- struct{}) {
	defer close(done)
	buf := make([]byte, 32*1024)
	for {
		n, err := f.Read(buf)
		if n > 0 {
			data := make([]byte, n)
			copy(data, buf[:n])
			t.mu.Lock()
			offset := t.ring.Total()
			t.ring.Write(data)
			t.mu.Unlock()
			m.cb.Output(t.key, offset, data)
		}
		if err != nil {
			return // EIO once the child side is closed, or the pty was closed
		}
	}
}

func (m *Manager) wait(t *terminal, cmd *exec.Cmd, f *os.File, readerDone <-chan struct{}, done chan struct{}) {
	_ = cmd.Wait()
	code := -1
	if cmd.ProcessState != nil {
		code = cmd.ProcessState.ExitCode()
	}
	// Let the reader drain what the process wrote last. A leftover
	// grandchild may keep the pty open: closing it ends the reader anyway.
	select {
	case <-readerDone:
	case <-time.After(500 * time.Millisecond):
	}
	_ = f.Close()
	<-readerDone

	t.mu.Lock()
	t.running, t.exitCode, t.pty, t.proc = false, code, nil, nil
	t.mu.Unlock()
	m.log.Info("terminal exited", "key", t.key, "code", code)
	m.cb.Exit(t.key, code)
	close(done)
}

// Write sends input (keystrokes, pasted text) to the process.
func (m *Manager) Write(key string, p []byte) error {
	t := m.get(key)
	if t == nil {
		return ErrNotRunning
	}
	t.mu.Lock()
	f := t.pty
	t.mu.Unlock()
	if f == nil {
		return ErrNotRunning
	}
	_, err := f.Write(p)
	return err
}

// Resize changes the terminal size; the kernel sends SIGWINCH to the
// process.
func (m *Manager) Resize(key string, cols, rows uint16) error {
	if cols == 0 || rows == 0 {
		return errors.New("invalid terminal size")
	}
	t := m.get(key)
	if t == nil {
		return ErrNotRunning
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.pty == nil {
		return ErrNotRunning
	}
	return pty.Setsize(t.pty, &pty.Winsize{Cols: cols, Rows: rows})
}

// Snapshot returns the terminal's state and kept output.
func (m *Manager) Snapshot(key string) Snapshot {
	t := m.get(key)
	if t == nil {
		return Snapshot{}
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	off, data := t.ring.Snapshot()
	return Snapshot{Exists: true, Running: t.running, ExitCode: t.exitCode, Offset: off, Data: data}
}

// Running reports whether a process is alive under key.
func (m *Manager) Running(key string) bool {
	t := m.get(key)
	if t == nil {
		return false
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.running
}

// RunningCount returns how many processes are alive.
func (m *Manager) RunningCount() int {
	m.mu.Lock()
	keys := make([]string, 0, len(m.terms))
	for k := range m.terms {
		keys = append(keys, k)
	}
	m.mu.Unlock()
	n := 0
	for _, k := range keys {
		if m.Running(k) {
			n++
		}
	}
	return n
}

// Stop asks the process group to hang up (SIGHUP, as when a terminal window
// closes), then kills it if it is still alive after grace. It returns once
// the process has ended.
func (m *Manager) Stop(key string, grace time.Duration) {
	t := m.get(key)
	if t == nil {
		return
	}
	t.mu.Lock()
	proc, done, running := t.proc, t.done, t.running
	t.mu.Unlock()
	if !running || proc == nil {
		return
	}
	signalGroup(proc, hangup)
	select {
	case <-done:
		return
	case <-time.After(grace):
	}
	m.log.Warn("terminal did not hang up, killing it", "key", key)
	signalGroup(proc, kill)
	<-done
}

// Forget stops the terminal and drops its scrollback.
func (m *Manager) Forget(key string, grace time.Duration) {
	m.Stop(key, grace)
	m.mu.Lock()
	delete(m.terms, key)
	m.mu.Unlock()
}

// StopAll stops every running terminal concurrently (on quit).
func (m *Manager) StopAll(grace time.Duration) {
	m.mu.Lock()
	keys := make([]string, 0, len(m.terms))
	for k := range m.terms {
		keys = append(keys, k)
	}
	m.mu.Unlock()
	var wg sync.WaitGroup
	for _, k := range keys {
		wg.Add(1)
		go func() {
			defer wg.Done()
			m.Stop(k, grace)
		}()
	}
	wg.Wait()
}

func orDefault(v, d uint16) uint16 {
	if v == 0 {
		return d
	}
	return v
}
