// Package claude knows how to launch Claude Code for a topic: which binary,
// which arguments, which environment, and whether a session already exists.
package claude

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/edouardpagnier/greenhouse/internal/domain"
)

// Environment variables passed to Claude Code (and so to its hooks).
const (
	EnvTopicID = "GREENHOUSE_TOPIC_ID"
	// EnvTools names the tools the tool server gives: those of a topic's
	// session, or the gardener's.
	EnvTools = "GREENHOUSE_TOOLS"
	// EnvSessionID is the session among the topic's.
	EnvSessionID = "GREENHOUSE_SESSION_ID"
	EnvPort      = "GREENHOUSE_PORT"
	EnvToken     = "GREENHOUSE_TOKEN"
)

// Launch describes one Claude Code process.
type Launch struct {
	Path string
	Args []string
	Env  []string
}

// Options for a launch.
type Options struct {
	SessionID string
	// Resume continues an existing session instead of creating it.
	Resume bool
	// SettingsPath is an extra settings file (hooks), passed with
	// --settings. Claude Code does not remember it across resumes, so it
	// must be passed every time.
	SettingsPath string
	// MCPConfigPath gives the session Greenhouse's tools (--mcp-config), on top
	// of the user's own.
	MCPConfigPath string
	// SystemPrompt is added to Claude Code's own. A conversation keeps the one it
	// started with until it is compacted. Other processes can read it.
	SystemPrompt string
	// Extra environment variables (KEY=value).
	Env []string
}

// Launcher resolves the claude binary and the user's PATH once, from their
// login shell: apps started from Finder get a minimal PATH, while Claude
// Code and the tools it runs (git, node…) are usually set up in the shell
// profile.
type Launcher struct {
	// Shell is the user's shell, e.g. /bin/zsh.
	Shell string
	// Binary returns the claude binary chosen by the user (absolute path), or
	// "" for the one found by the shell. Optional.
	Binary func() string
	// PluginDir is a plugin loaded by the sessions of topics (WriteLook). Optional.
	PluginDir string
	// BaseEnv is the environment to start from (usually os.Environ()).
	BaseEnv []string

	once     sync.Once
	path     string // resolved binary
	shellEnv string // PATH from the login shell
}

// NewLauncher returns a launcher for the current user.
func NewLauncher() *Launcher {
	sh := os.Getenv("SHELL")
	if sh == "" {
		sh = "/bin/zsh"
	}
	return &Launcher{Shell: sh, BaseEnv: os.Environ()}
}

// ErrNotFound means the claude binary could not be found.
var ErrNotFound = errors.New("claude Code was not found: install it, or make sure `claude` is on your shell's PATH")

// Command builds the launch for one session.
func (l *Launcher) Command(o Options) (Launch, error) {
	if !domain.IsID(o.SessionID) {
		return Launch{}, errors.New("invalid session id")
	}
	path, err := l.binary()
	if err != nil {
		return Launch{}, err
	}
	args := []string{}
	if o.Resume {
		args = append(args, "--resume", o.SessionID)
	} else {
		args = append(args, "--session-id", o.SessionID)
	}
	if o.SettingsPath != "" {
		args = append(args, "--settings", o.SettingsPath)
	}
	if o.MCPConfigPath != "" {
		args = append(args, "--mcp-config", o.MCPConfigPath)
	}
	if o.SystemPrompt != "" {
		args = append(args, "--append-system-prompt", o.SystemPrompt)
	}
	if l.PluginDir != "" {
		args = append(args, "--plugin-dir", l.PluginDir)
	}
	return Launch{Path: path, Args: args, Env: l.environ(o.Env)}, nil
}

// Background builds a launch that belongs to no topic. env is added to the
// environment.
func (l *Launcher) Background(args []string, env ...string) (Launch, error) {
	path, err := l.binary()
	if err != nil {
		return Launch{}, err
	}
	return Launch{Path: path, Args: args, Env: l.environ(env)}, nil
}

func (l *Launcher) binary() (string, error) {
	l.once.Do(l.resolve)
	if l.Binary != nil {
		if b := l.Binary(); b != "" {
			return b, nil
		}
	}
	if l.path == "" {
		return "", ErrNotFound
	}
	return l.path, nil
}

// inherited variables that describe the parent terminal or a parent Claude
// Code session, not the one we start.
var dropPrefixes = []string{
	"TERM=", "TERM_PROGRAM=", "TERM_PROGRAM_VERSION=", "TERM_SESSION_ID=", "COLORTERM=",
	"ITERM_", "LC_TERMINAL", "VSCODE_",
	"CLAUDECODE=", "CLAUDE_PID=", "CLAUDE_CODE_ENTRYPOINT=", "CLAUDE_CODE_EXECPATH=",
	"CLAUDE_CODE_SESSION_", "CLAUDE_CODE_CHILD_", "CLAUDE_CODE_MESSAGING_", "CLAUDE_CODE_STARTER_",
	"GREENHOUSE_",
}

func (l *Launcher) environ(extra []string) []string {
	env := make([]string, 0, len(l.BaseEnv)+len(extra)+4)
	hasLang := false
	for _, kv := range l.BaseEnv {
		if hasAnyPrefix(kv, dropPrefixes) || strings.HasPrefix(kv, "PATH=") {
			continue
		}
		if strings.HasPrefix(kv, "LANG=") && len(kv) > len("LANG=") {
			hasLang = true
		}
		env = append(env, kv)
	}
	env = append(env, "PATH="+l.shellEnv, "TERM=xterm-256color", "COLORTERM=truecolor")
	if !hasLang {
		env = append(env, "LANG=en_US.UTF-8")
	}
	return append(env, extra...)
}

func hasAnyPrefix(s string, prefixes []string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

const (
	beginMark = "__GREENHOUSE_BEGIN__"
	endMark   = "__GREENHOUSE_END__"
)

// resolve asks the login shell for PATH and the claude binary. An
// interactive shell is used because tools are often added to PATH in rc
// files (e.g. ~/.zshrc); stdin is closed and a timeout bounds slow or
// chatty profiles. Markers isolate our output from whatever they print.
func (l *Launcher) resolve() {
	basePath := envValue(l.BaseEnv, "PATH")
	l.shellEnv = basePath
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	script := `printf '%s\n%s\n%s\n%s\n' "` + beginMark + `" "$PATH" "$(command -v claude)" "` + endMark + `"`
	cmd := exec.CommandContext(ctx, l.Shell, "-l", "-i", "-c", script)
	cmd.Env = l.BaseEnv
	cmd.Stdin = nil
	if out, err := cmd.Output(); err == nil || len(out) > 0 {
		if p, bin, ok := parseShellOutput(out); ok {
			if p != "" {
				l.shellEnv = p
			}
			if filepath.IsAbs(bin) {
				l.path = bin
			}
		}
	}
	if l.shellEnv == "" {
		l.shellEnv = "/usr/bin:/bin:/usr/sbin:/sbin"
	}
	if l.path == "" {
		l.path = lookPath("claude", fallbackPath(l.shellEnv))
	}
}

func parseShellOutput(out []byte) (path, bin string, ok bool) {
	i := bytes.LastIndex(out, []byte(beginMark+"\n"))
	if i < 0 {
		return "", "", false
	}
	lines := strings.Split(string(out[i+len(beginMark)+1:]), "\n")
	if len(lines) < 3 || lines[2] != endMark {
		return "", "", false
	}
	return lines[0], lines[1], true
}

// fallbackPath adds the usual install locations of Claude Code.
func fallbackPath(p string) string {
	home, _ := os.UserHomeDir()
	extra := []string{"/opt/homebrew/bin", "/usr/local/bin"}
	if home != "" {
		extra = append([]string{filepath.Join(home, ".local", "bin"), filepath.Join(home, ".claude", "local")}, extra...)
	}
	return p + string(os.PathListSeparator) + strings.Join(extra, string(os.PathListSeparator))
}

func lookPath(name, pathList string) string {
	for _, dir := range filepath.SplitList(pathList) {
		if dir == "" || !filepath.IsAbs(dir) {
			continue
		}
		p := filepath.Join(dir, name)
		if info, err := os.Stat(p); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return p
		}
	}
	return ""
}

func envValue(env []string, key string) string {
	for i := len(env) - 1; i >= 0; i-- {
		if v, ok := strings.CutPrefix(env[i], key+"="); ok {
			return v
		}
	}
	return ""
}

// ConfigDir is Claude Code's configuration directory: $CLAUDE_CONFIG_DIR,
// or ~/.claude. Greenhouse only reads from it.
func ConfigDir(env []string) string {
	if d := envValue(env, "CLAUDE_CONFIG_DIR"); d != "" {
		return d
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".claude")
}

// Transcript tells what Claude Code has stored for a session id, and so how
// the id can be used.
type Transcript int

const (
	// TranscriptNone: the id is free, start with --session-id.
	TranscriptNone Transcript = iota
	// TranscriptEmpty: there is a file but no message in it, as when a
	// session is closed before the first prompt. Claude Code refuses both to
	// resume it and to create it again: another id is needed.
	TranscriptEmpty
	// TranscriptResumable: there is a conversation, continue with --resume.
	TranscriptResumable
)

// CheckBinary reports whether path can be run as claude.
func CheckBinary(path string) error {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() || info.Mode()&0o111 == 0 {
		return errors.New("there is no program at this path")
	}
	return nil
}

// FindTranscript looks for the session's transcript. Transcripts live under
// <config>/projects/<encoded cwd>/<id>.jsonl; the id is unique, so any
// project directory will do.
func FindTranscript(configDir, sessionID string) Transcript {
	if !domain.IsID(sessionID) { // also keeps glob metacharacters out
		return TranscriptNone
	}
	matches, _ := filepath.Glob(filepath.Join(configDir, "projects", "*", sessionID+".jsonl"))
	found := TranscriptNone
	for _, m := range matches {
		if hasMessage(m) {
			return TranscriptResumable
		}
		found = TranscriptEmpty
	}
	return found
}

// TranscriptFile returns the file of a session, or "" when there is none. One
// that holds a conversation is preferred.
func TranscriptFile(configDir, sessionID string) string {
	if !domain.IsID(sessionID) {
		return ""
	}
	matches, _ := filepath.Glob(filepath.Join(configDir, "projects", "*", sessionID+".jsonl"))
	for _, m := range matches {
		if hasMessage(m) {
			return m
		}
	}
	return ""
}

// hasMessage reports whether a transcript holds a message, reading no further
// than the first one. When in doubt (unreadable file, unknown format) it says
// yes: a failed resume is visible, an abandoned conversation is not.
func hasMessage(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return true
	}
	defer f.Close()
	dec := json.NewDecoder(f)
	for {
		var entry struct {
			Type string `json:"type"`
		}
		if err := dec.Decode(&entry); err != nil {
			return err != io.EOF
		}
		if entry.Type == "user" || entry.Type == "assistant" {
			return true
		}
	}
}
