package conversation

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/edouardpagnier/greenhouse/internal/domain"
)

// Ask is a permission waiting for the user, as the conversation shows it.
type Ask struct {
	ID string `json:"id"`
	// Title says what Claude wants, such as "Claude wants to run a command".
	Title string `json:"title"`
	// Subject is the command, the file, the address…
	Subject string `json:"subject"`
	// Detail is Claude's description, or the input of an unknown tool.
	Detail string `json:"detail"`
	// Lines are the change to a file: removed and added lines.
	Lines []Line `json:"lines"`
	// More counts lines left out.
	More int `json:"more"`
}

// Line is a line of a change.
type Line struct {
	Added bool   `json:"added"`
	Text  string `json:"text"`
}

// maxLines bounds the lines of a change shown.
const maxLines = 120

type pending struct {
	Ask
	answer chan string
}

// ErrAnswered means that the permission was answered, or is no longer asked.
var ErrAnswered = errors.New("Claude no longer asks this")

// Ask shows a permission in the session's conversation and waits for the user's
// answer: "allow", "deny", or "" when the context ends first, which happens
// when the user answers in the terminal.
func (s *Service) Ask(ctx context.Context, topicID, sessionID string, p domain.Permission, asked func()) string {
	a, ok := Ask{}, false
	if s.Describe != nil {
		a, ok = s.Describe(ctx, topicID, p)
	}
	if !ok {
		a, ok = describe(p)
	}
	if !ok {
		return ""
	}
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	a.ID = hex.EncodeToString(b)
	w := &pending{Ask: a, answer: make(chan string, 1)}
	s.mu.Lock()
	t := s.topic(sessionID)
	t.asks = append(t.asks, w)
	s.changed(t)
	s.mu.Unlock()
	asked()
	defer s.forget(sessionID, a.ID)
	select {
	case d := <-w.answer:
		return d
	case <-ctx.Done():
		return ""
	}
}

// Decide answers a permission that the session's conversation shows.
func (s *Service) Decide(sessionID, id string, allow bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	t := s.topic(sessionID)
	for _, w := range t.asks {
		if w.ID == id {
			d := "deny"
			if allow {
				d = "allow"
			}
			select {
			case w.answer <- d:
				return nil
			default:
				return ErrAnswered
			}
		}
	}
	return ErrAnswered
}

func (s *Service) forget(sessionID, id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t := s.topic(sessionID)
	for i, w := range t.asks {
		if w.ID == id {
			t.asks = append(t.asks[:i], t.asks[i+1:]...)
			s.changed(t)
			return
		}
	}
}

// describe tells what a permission is about. ok is false when it cannot be
// shown, and is left to the terminal.
func describe(p domain.Permission) (a Ask, ok bool) {
	var in map[string]any
	if json.Unmarshal(p.Input, &in) != nil {
		return a, false
	}
	str := func(k string) string { s, _ := in[k].(string); return s }
	who := "Claude"
	if p.Agent {
		who = "A helper"
	}
	wants := func(what, subject string) Ask {
		return Ask{Title: who + " wants to " + what, Subject: cut(subject, 4000)}
	}
	switch p.Tool {
	case "Bash":
		a = wants("run a command", str("command"))
		a.Detail = str("description")
	case "Write":
		a = wants("write a file", str("file_path"))
		a.change("", str("content"))
	case "Edit":
		a = wants("edit a file", str("file_path"))
		a.change(str("old_string"), str("new_string"))
	case "MultiEdit":
		a = wants("edit a file", str("file_path"))
		edits, _ := in["edits"].([]any)
		for _, e := range edits {
			m, _ := e.(map[string]any)
			old, _ := m["old_string"].(string)
			new, _ := m["new_string"].(string)
			a.change(old, new)
		}
	case "NotebookEdit":
		a = wants("edit a notebook", str("notebook_path"))
		a.change("", str("new_source"))
	case "Read":
		a = wants("read a file", str("file_path"))
	case "Glob", "Grep":
		a = wants("search files", strings.TrimSpace(str("pattern")+" "+str("path")))
	case "WebFetch":
		a = wants("open a web page", str("url"))
	case "WebSearch":
		a = wants("search the web", str("query"))
	default:
		name := p.Tool
		if parts := strings.SplitN(p.Tool, "__", 3); len(parts) == 3 && parts[0] == "mcp" {
			name = fmt.Sprintf("%s of %s", parts[2], parts[1])
		}
		a = wants("use "+name, "")
		var b bytes.Buffer
		if json.Indent(&b, p.Input, "", "  ") == nil {
			a.Detail = cut(b.String(), 8000)
		}
	}
	if a.Subject == "" && a.Detail == "" && len(a.Lines) == 0 {
		return a, false // nothing to show what is allowed
	}
	return a, true
}

// change adds the lines removed and added.
func (a *Ask) change(old, new string) {
	add := func(text string, added bool) {
		if text == "" {
			return
		}
		for _, l := range strings.Split(strings.TrimSuffix(text, "\n"), "\n") {
			if len(a.Lines) >= maxLines {
				a.More++
				continue
			}
			a.Lines = append(a.Lines, Line{Added: added, Text: cut(l, 500)})
		}
	}
	add(old, false)
	add(new, true)
}
