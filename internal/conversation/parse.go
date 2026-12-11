// Package conversation shows what was said in a topic's Claude Code session. It
// reads the file where Claude Code keeps the conversation, and completes it with
// the text being written, which the MessageDisplay hook reports. Nothing of it
// is stored or logged.
//
// The format of the file is internal to Claude Code and may change with any
// version. What is not understood is left out; the terminal always shows it all.
package conversation

import (
	"encoding/json"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// Kinds of items.
const (
	You    = "you"
	Claude = "claude"
	Steps  = "steps" // what Claude did between two messages
	Note   = "note"  // something that happened, such as a command
)

// Step is a tool that Claude used.
type Step struct {
	Tool   string `json:"tool"`
	Detail string `json:"detail"`
	Done   bool   `json:"done"`
	Failed bool   `json:"failed"`
}

// Item is a part of the conversation.
type Item struct {
	Kind  string `json:"kind"`
	Text  string `json:"text"`
	Steps []Step `json:"steps"`
	// Files are the documents that it names and that exist, when it is shown.
	Files []File `json:"files"`

	paths []string // absolute, that may be documents
}

const (
	maxText   = 100_000
	maxDetail = 400
)

// entry is a line of the file. Fields that may take several forms stay raw, so
// that one surprise does not lose the line.
type entry struct {
	Type      string          `json:"type"`
	UUID      string          `json:"uuid"`
	Parent    string          `json:"parentUuid"`
	Cwd       string          `json:"cwd"`
	Time      time.Time       `json:"timestamp"`
	Sidechain bool            `json:"isSidechain"` // a subagent
	Meta      bool            `json:"isMeta"`
	Summary   bool            `json:"isCompactSummary"`
	Origin    json.RawMessage `json:"origin"`
	Message   struct {
		Content json.RawMessage `json:"content"`
	} `json:"message"`
}

type block struct {
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Input     json.RawMessage `json:"input"`
	ToolUseID string          `json:"tool_use_id"`
	IsError   bool            `json:"is_error"`
}

// stepRef finds a step again when its result comes.
type stepRef struct{ item, step int }

// parser turns lines into items.
type parser struct {
	items []Item
	steps map[string]stepRef // by tool use
	after map[string]int     // how many items there were after each entry
	// messages counts what should have given items.
	messages int
	cwd      string // where the session works, for relative paths
	home     string
	// made are the documents that Claude wrote or presented, temporary ones
	// included, in order.
	made []Made
	// turn is when the user's last message came.
	turn time.Time
}

func newParser(home string) *parser {
	return &parser{steps: map[string]stepRef{}, after: map[string]int{}, home: home}
}

func (p *parser) line(b []byte) {
	var e entry
	if json.Unmarshal(b, &e) != nil || e.Sidechain {
		return
	}
	if e.Cwd != "" {
		p.cwd = e.Cwd
	}
	switch e.Type {
	case "user":
		p.user(e)
	case "assistant":
		p.messages++
		for _, b := range blocks(e.Message.Content) {
			switch b.Type {
			case "text":
				p.add(Claude, b.Text)
				if n := len(p.items); n > 0 && p.items[n-1].Kind == Claude {
					named := mentioned(b.Text)
					// Images named with a document are its previews: the
					// document is what the user wants to keep.
					withDocument := slices.ContainsFunc(named, func(m string) bool { return kindOf(m) != "image" })
					for _, m := range named {
						p.file(n-1, m)
						if !withDocument || kindOf(m) != "image" {
							p.keep(m)
						}
					}
				}
			case "tool_use":
				p.step(b)
			}
		}
	}
	if e.UUID != "" {
		p.after[e.UUID] = len(p.items)
	}
}

func (p *parser) user(e entry) {
	var texts []string
	for _, b := range blocks(e.Message.Content) {
		switch b.Type {
		case "tool_result":
			if r, ok := p.steps[b.ToolUseID]; ok && r.item < len(p.items) && r.step < len(p.items[r.item].Steps) {
				s := &p.items[r.item].Steps[r.step]
				s.Done, s.Failed = true, b.IsError
			}
		case "text":
			texts = append(texts, b.Text)
		case "image":
			texts = append(texts, "[Image]")
		}
	}
	text := strings.TrimSpace(pasted.ReplaceAllString(strings.Join(texts, "\n"), ""))
	if text == "" || e.Meta {
		return
	}
	p.messages++
	var origin struct {
		Kind string `json:"kind"`
	}
	_ = json.Unmarshal(e.Origin, &origin) // absent from some messages
	switch {
	case e.Summary:
		p.add(Note, "Claude summed up what came before")
	case strings.HasPrefix(text, "[Request interrupted"):
		p.add(Note, "Interrupted")
	case origin.Kind != "" && origin.Kind != "human":
		// Claude Code talking to Claude, when a helper reports.
	default:
		if note, ok := command(text); ok {
			p.add(Note, note)
			return
		}
		// The user went back to an earlier point: what followed is gone.
		if n, ok := p.after[e.Parent]; ok && n < len(p.items) {
			p.items = p.items[:n]
		}
		p.add(You, text)
		p.turn = e.Time
		for _, m := range mentioned(text) {
			p.file(len(p.items)-1, m)
		}
	}
}

// internalTag starts what Claude Code writes in the name of the user.
var (
	internalTag = regexp.MustCompile(`^<(command-(?:name|message|args)|local-command-[a-z]+|bash-[a-z]+|system-reminder|task-notification)>`)
	pasted      = regexp.MustCompile(`</?pasted_content(?: id="[^"]*")?>\n?`) // around a long paste
	commandName = regexp.MustCompile(`(?s)<command-name>(.*?)</command-name>`)
	commandArgs = regexp.MustCompile(`(?s)<command-args>(.*?)</command-args>`)
	bashInput   = regexp.MustCompile(`(?s)<bash-input>(.*?)</bash-input>`)
)

// command returns what to show for a message that the user did not type as
// such: the command, or nothing for its output.
func command(text string) (string, bool) {
	if !internalTag.MatchString(text) {
		return "", false
	}
	if m := commandName.FindStringSubmatch(text); m != nil {
		name := m[1]
		if a := commandArgs.FindStringSubmatch(text); a != nil {
			name += " " + a[1]
		}
		return strings.TrimSpace(name), true
	}
	if m := bashInput.FindStringSubmatch(text); m != nil {
		return "! " + strings.TrimSpace(m[1]), true
	}
	return "", true
}

func (p *parser) add(kind, text string) {
	if text = strings.TrimSpace(text); text != "" {
		p.items = append(p.items, Item{Kind: kind, Text: cut(text, maxText)})
	}
}

func (p *parser) step(b block) {
	if len(p.items) == 0 || p.items[len(p.items)-1].Kind != Steps {
		p.items = append(p.items, Item{Kind: Steps})
	}
	i := len(p.items) - 1
	p.items[i].Steps = append(p.items[i].Steps, Step{Tool: b.Name, Detail: detail(b.Input)})
	p.steps[b.ID] = stepRef{i, len(p.items[i].Steps) - 1}
	if fileTools[b.Name] {
		var in struct {
			File     string `json:"file_path"`
			Notebook string `json:"notebook_path"`
		}
		if json.Unmarshal(b.Input, &in) == nil {
			p.file(i, in.File+in.Notebook)
			if b.Name != "Read" {
				p.keep(in.File + in.Notebook)
			}
		}
	}
}

// file notes a path that may be a document.
func (p *parser) file(item int, path string) {
	if kindOf(path) == "" {
		return
	}
	if a := absolute(path, p.cwd, p.home); a != "" && !temporary(a) && len(p.items[item].paths) < 4*maxFiles && !slices.Contains(p.items[item].paths, a) {
		p.items[item].paths = append(p.items[item].paths, a)
	}
}

// Made is a document that Claude wrote or presented.
type Made struct {
	Path string
	// Since is when the user's message that it answered came, or zero: a file
	// that was not there before was made by Claude.
	Since time.Time
}

// maxMade bounds the documents kept from one session.
const maxMade = 1000

// previewName tells an image named as the preview of something else.
var previewName = regexp.MustCompile(`(?i)(preview|aper[çc]u|thumbnail|vignette)`)

// keep notes a document that Claude wrote or presented. Previews are left out.
func (p *parser) keep(path string) {
	if kindOf(path) == "" || len(p.made) >= maxMade || (kindOf(path) == "image" && previewName.MatchString(filepath.Base(path))) {
		return
	}
	if a := absolute(path, p.cwd, p.home); a != "" && !slices.ContainsFunc(p.made, func(m Made) bool { return m.Path == a }) {
		p.made = append(p.made, Made{Path: a, Since: p.turn})
	}
}

// detail tells what a tool was used on.
func detail(input json.RawMessage) string {
	var in map[string]any
	if json.Unmarshal(input, &in) != nil {
		return ""
	}
	for _, key := range []string{"command", "file_path", "notebook_path", "pattern", "query", "url", "description", "skill", "path"} {
		if s, ok := in[key].(string); ok && strings.TrimSpace(s) != "" {
			return cut(strings.TrimSpace(s), maxDetail)
		}
	}
	return ""
}

// blocks reads a content, which is a text or a list.
func blocks(raw json.RawMessage) []block {
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return []block{{Type: "text", Text: text}}
	}
	var list []json.RawMessage
	if json.Unmarshal(raw, &list) != nil {
		return nil
	}
	out := make([]block, 0, len(list))
	for _, r := range list {
		var b block
		if json.Unmarshal(r, &b) == nil {
			out = append(out, b)
		}
	}
	return out
}

func cut(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	for limit > 0 && !utf8.RuneStart(s[limit]) {
		limit--
	}
	return s[:limit] + "…"
}
