package hooks

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/edouardpagnier/greenhouse/internal/claude"
	"github.com/edouardpagnier/greenhouse/internal/domain"
)

type hookCommand struct {
	Type    string   `json:"type"`
	Command string   `json:"command"`
	Args    []string `json:"args"`
	Timeout int      `json:"timeout"` // seconds
}

type hookGroup struct {
	Matcher string        `json:"matcher,omitempty"`
	Hooks   []hookCommand `json:"hooks"`
}

// The tool server, see internal/toolserver.
const (
	ToolServerName    = "greenhouse"
	ToolServerCommand = "mcp"
)

const (
	settingsPrefix = "claude-"
	settingsSuffix = ".json"
)

// Injector prepares the hooks of each session. It implements session.Hooks.
type Injector struct {
	// Dir receives the settings files (mode 0700).
	Dir string
	// Executable is the absolute path of the greenhouse binary.
	Executable string
	// Env returns the variables the relay of a topic needs (Server.Env).
	Env func(topicID string) []string
	// Pages is how many hooks share the briefing of a session that starts.
	Pages int
}

// Settings writes the topic's --settings file and returns its path with the
// environment of the session. The file holds no secret: the port and the
// token only travel in the environment.
func (i *Injector) Settings(topicID string) (string, []string, error) {
	if !domain.IsID(topicID) {
		return "", nil, errors.New("invalid topic id")
	}
	b, err := settingsJSON(i.Executable, i.Pages)
	if err != nil {
		return "", nil, err
	}
	path := filepath.Join(i.Dir, settingsPrefix+topicID+settingsSuffix)
	if err := writePrivate(path, b); err != nil {
		return "", nil, err
	}
	return path, i.Env(topicID), nil
}

// Tools writes the topic's --mcp-config file, which starts Greenhouse's tool
// server, and returns its path. It holds no secret: the server finds the port
// and the token in the session's environment.
func (i *Injector) Tools(topicID string) (string, error) {
	if !domain.IsID(topicID) {
		return "", errors.New("invalid topic id")
	}
	b, err := json.MarshalIndent(map[string]any{"mcpServers": map[string]any{
		ToolServerName: map[string]any{"type": "stdio", "command": i.Executable, "args": []string{ToolServerCommand}},
	}}, "", "  ")
	if err != nil {
		return "", err
	}
	path := filepath.Join(i.Dir, settingsPrefix+"tools-"+topicID+settingsSuffix)
	return path, writePrivate(path, b)
}

// Clean removes the settings files left by a previous run.
func (i *Injector) Clean() error {
	files, err := filepath.Glob(filepath.Join(i.Dir, settingsPrefix+"*"+settingsSuffix))
	for _, f := range files {
		err = errors.Join(err, os.Remove(f))
	}
	return err
}

func settingsJSON(executable string, pages int) ([]byte, error) {
	// With args, Claude Code runs the command directly, without a shell:
	// the path needs no quoting.
	run := []hookCommand{{Type: "command", Command: executable, Args: []string{Subcommand}, Timeout: 5}}
	every := []hookGroup{{Hooks: run}}
	start := slices.Clone(run)
	for page := 1; page < pages; page++ {
		start = append(start, hookCommand{Type: "command", Command: executable, Args: []string{Subcommand, strconv.Itoa(page)}, Timeout: 5})
	}
	return json.MarshalIndent(map[string]any{
		"theme":              claude.Theme,
		"spinnerTipsEnabled": false,
		// Reading the minutes needs no question; changing them does.
		"permissions": map[string]any{"allow": []string{
			"mcp__" + ToolServerName + "__list_meetings", "mcp__" + ToolServerName + "__read_minutes",
		}},
		// The folder is shown above the terminal.
		"env": map[string]string{"CLAUDE_CODE_HIDE_CWD": "1"},
		"hooks": map[string][]hookGroup{
			"SessionStart":      {{Hooks: start}},
			"UserPromptSubmit":  every,
			"Stop":              every,
			"StopFailure":       every,
			"MessageDisplay":    every,
			"PermissionRequest": {{Hooks: []hookCommand{{Type: "command", Command: executable, Args: []string{Subcommand}, Timeout: 600}}}},
			"Notification":      {{Matcher: "permission_prompt|elicitation_dialog|elicitation_url_dialog", Hooks: run}},
			"SessionEnd":        every,
			"SubagentStart":     every,
			"SubagentStop":      every,
		},
	}, "", "  ")
}

// writePrivate replaces path atomically with a 0600 file.
func writePrivate(path string, b []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".tmp-*") // created 0600
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	err = errors.Join(err, f.Close())
	if err == nil {
		err = os.Rename(f.Name(), path)
	}
	if err != nil {
		os.Remove(f.Name())
	}
	return err
}
