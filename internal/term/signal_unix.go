//go:build unix

package term

import (
	"os"
	"syscall"
)

type sig int

const (
	hangup sig = iota
	kill
)

// signalGroup signals the process group led by proc: the child is a session
// leader (see Start), so this also reaches what it spawned.
func signalGroup(proc *os.Process, s sig) {
	ss := syscall.SIGHUP
	if s == kill {
		ss = syscall.SIGKILL
	}
	if err := syscall.Kill(-proc.Pid, ss); err != nil {
		_ = proc.Signal(ss)
	}
}
