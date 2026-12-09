package claude

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const sid = "0b9f3f0e-8a3c-4c3e-9d6a-2f1e5b7c9d01"

func fakeClaude(t *testing.T) (dir, bin string) {
	t.Helper()
	dir = t.TempDir()
	bin = filepath.Join(dir, "claude")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir, bin
}

func TestCommandArgsAndEnv(t *testing.T) {
	dir, bin := fakeClaude(t)
	l := &Launcher{
		Shell: "/bin/sh", // non-interactive-friendly; resolution falls back to BaseEnv PATH
		BaseEnv: []string{
			"PATH=" + dir, "HOME=/home/u", "TERM_PROGRAM=iTerm.app", "CLAUDECODE=1",
			"CLAUDE_CODE_SESSION_ID=x", "CLAUDE_CODE_USE_BEDROCK=1", "GREENHOUSE_TOKEN=old",
		},
	}
	got, err := l.Command(Options{SessionID: sid, SettingsPath: "/run/s.json", Env: []string{EnvTopicID + "=t1"}})
	if err != nil {
		t.Fatal(err)
	}
	if got.Path != bin {
		t.Errorf("path %q, want %q", got.Path, bin)
	}
	if want := []string{"--session-id", sid, "--settings", "/run/s.json"}; !slices.Equal(got.Args, want) {
		t.Errorf("args %v", got.Args)
	}
	env := strings.Join(got.Env, "\n")
	for _, want := range []string{"HOME=/home/u", "TERM=xterm-256color", "CLAUDE_CODE_USE_BEDROCK=1", "GREENHOUSE_TOPIC_ID=t1", "LANG=en_US.UTF-8"} {
		if !strings.Contains(env, want) {
			t.Errorf("env lacks %s", want)
		}
	}
	for _, bad := range []string{"iTerm", "CLAUDECODE", "CLAUDE_CODE_SESSION_ID", "GREENHOUSE_TOKEN=old"} {
		if strings.Contains(env, bad) {
			t.Errorf("env leaks %s", bad)
		}
	}

	got, _ = l.Command(Options{SessionID: sid, Resume: true})
	if want := []string{"--resume", sid}; !slices.Equal(got.Args, want) {
		t.Errorf("resume args %v", got.Args)
	}
	if _, err := l.Command(Options{SessionID: "../x"}); err == nil {
		t.Error("invalid session id accepted")
	}
}

func TestCommandNotFound(t *testing.T) {
	l := &Launcher{Shell: "/nonexistent", BaseEnv: []string{"PATH=" + t.TempDir()}}
	t.Setenv("HOME", t.TempDir())
	if _, err := l.Command(Options{SessionID: sid}); err != ErrNotFound {
		t.Fatalf("err %v", err)
	}
}

func TestBinaryOverride(t *testing.T) {
	_, bin := fakeClaude(t)
	l := &Launcher{Shell: "/nonexistent", Binary: bin, BaseEnv: []string{"PATH=/usr/bin"}}
	got, err := l.Command(Options{SessionID: sid})
	if err != nil || got.Path != bin {
		t.Fatalf("%v %v", got, err)
	}
}

func TestParseShellOutput(t *testing.T) {
	out := []byte("motd noise\n" + beginMark + "\n/a:/b\n/a/claude\n" + endMark + "\n")
	p, bin, ok := parseShellOutput(out)
	if !ok || p != "/a:/b" || bin != "/a/claude" {
		t.Fatalf("%q %q %v", p, bin, ok)
	}
	if _, _, ok := parseShellOutput([]byte("nothing")); ok {
		t.Error("parsed garbage")
	}
}

func TestSessionExists(t *testing.T) {
	cfg := t.TempDir()
	if SessionExists(cfg, sid) {
		t.Fatal("exists before creation")
	}
	proj := filepath.Join(cfg, "projects", "-some-dir")
	if err := os.MkdirAll(proj, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(proj, sid+".jsonl"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if !SessionExists(cfg, sid) {
		t.Fatal("not found")
	}
	if SessionExists(cfg, "*") {
		t.Fatal("glob accepted")
	}
	if ConfigDir([]string{"CLAUDE_CONFIG_DIR=/x"}) != "/x" {
		t.Fatal("CLAUDE_CONFIG_DIR ignored")
	}
}
