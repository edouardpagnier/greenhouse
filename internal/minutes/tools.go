package minutes

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/edouardpagnier/greenhouse/internal/domain"
)

// Tool names, as a topic's Claude Code session sees them once prefixed with
// mcp__greenhouse__.
const (
	ToolList = "list_meetings"
	ToolRead = "read_minutes"
	ToolEdit = "edit_minutes"
)

// ToolPrefix is what Claude Code puts before the tools of Greenhouse.
const ToolPrefix = "mcp__greenhouse__"

// ToolDef describes a tool for Claude.
type ToolDef struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"inputSchema"`
}

// ToolDefs are the tools that a topic's session may use on the minutes of its
// meetings. Each one only reaches the meetings of that topic.
var ToolDefs = []ToolDef{
	{ToolList, "Lists the recorded meetings of the topic, latest first, with the id to give to the other tools and whether they have minutes.",
		json.RawMessage(`{"type":"object","additionalProperties":false,"properties":{}}`)},
	{ToolRead, "Returns the minutes of a meeting of the topic, as Greenhouse shows them to the user: participants, summary, decisions and actions.",
		json.RawMessage(`{"type":"object","additionalProperties":false,"required":["meeting_id"],"properties":{"meeting_id":{"type":"string"}}}`)},
	{ToolEdit, "Replaces the minutes of a meeting of the topic with this new version, when the user asks for changes. Read them first and give every field, changed or not. The user approves the change, and can undo it in Greenhouse. Keep the language of the minutes, and never invent what was not said.",
		json.RawMessage(`{"type":"object","additionalProperties":false,"required":["meeting_id","participants","summary","decisions","actions"],"properties":{
"meeting_id":{"type":"string"},
"participants":{"type":"array","items":{"type":"string"}},
"summary":{"type":"string"},
"decisions":{"type":"array","items":{"type":"string"}},
"actions":{"type":"array","items":{"type":"object","additionalProperties":false,"required":["task","owner","due"],"properties":{"task":{"type":"string"},"owner":{"type":"string"},"due":{"type":"string","description":"YYYY-MM-DD, or empty"}}}}}}`)},
}

// Store is what the tools need.
type Store interface {
	ListMeetings(ctx context.Context, topicID string) ([]domain.Meeting, error)
	Minutes(ctx context.Context, id string) (domain.Minutes, error)
	ClaudeEditMinutes(ctx context.Context, id string, m domain.Minutes) error
}

// Tools let a topic's session read and change the minutes of its meetings.
type Tools struct {
	Store Store
	// Changed is told when Claude changed minutes. It may be nil.
	Changed func(meetingID string)
}

// Edit is what edit_minutes gets.
type Edit struct {
	MeetingID string `json:"meeting_id"`
	domain.Minutes
}

// Limits of what Claude may write.
const (
	maxText  = 20_000
	maxItems = 100
)

// ErrUnknownTool means that there is no such tool.
var ErrUnknownTool = errors.New("unknown tool")

// Call runs a tool for the topic's session. The text goes back to Claude.
func (t *Tools) Call(ctx context.Context, topicID, name string, args json.RawMessage) (string, error) {
	switch name {
	case ToolList:
		ms, err := t.Store.ListMeetings(ctx, topicID)
		if err != nil {
			return "", err
		}
		if len(ms) == 0 {
			return "The topic has no recorded meeting.", nil
		}
		var b strings.Builder
		for _, m := range ms {
			fmt.Fprintf(&b, "- meeting_id: %s, %s, %d min, minutes: %s\n", m.ID, m.StartedAt.Format("Monday 2006-01-02 15:04"), int(m.Duration.Round(time.Minute).Minutes()), yesNo(m.HasMinutes))
		}
		return b.String(), nil
	case ToolRead:
		var in struct {
			MeetingID string `json:"meeting_id"`
		}
		if err := json.Unmarshal(args, &in); err != nil {
			return "", errors.New("give meeting_id")
		}
		m, err := t.minutes(ctx, topicID, in.MeetingID)
		if err != nil {
			return "", err
		}
		b, err := json.MarshalIndent(forClaude(m), "", "  ")
		return string(b), err
	case ToolEdit:
		in, err := ParseEdit(args)
		if err != nil {
			return "", err
		}
		old, err := t.minutes(ctx, topicID, in.MeetingID)
		if err != nil {
			return "", err
		}
		if err := t.Store.ClaudeEditMinutes(ctx, in.MeetingID, Merge(old, in.Minutes)); err != nil {
			return "", err
		}
		if t.Changed != nil {
			t.Changed(in.MeetingID)
		}
		return "Saved. The user sees the new minutes in Greenhouse, and can undo the change there.", nil
	}
	return "", ErrUnknownTool
}

// Current returns the minutes of a meeting of the topic, to show what a change
// does.
func (t *Tools) Current(ctx context.Context, topicID, meetingID string) (domain.Minutes, error) {
	return t.minutes(ctx, topicID, meetingID)
}

// minutes returns the minutes of a meeting, if it is one of the topic's.
func (t *Tools) minutes(ctx context.Context, topicID, meetingID string) (domain.Minutes, error) {
	ms, err := t.Store.ListMeetings(ctx, topicID)
	if err != nil {
		return domain.Minutes{}, err
	}
	for _, m := range ms {
		if m.ID == meetingID {
			if !m.HasMinutes {
				return domain.Minutes{}, errors.New("this meeting has no minutes yet")
			}
			return t.Store.Minutes(ctx, meetingID)
		}
	}
	return domain.Minutes{}, errors.New("no meeting of this topic has this id: list them first")
}

// ParseEdit reads what edit_minutes gets, within limits.
func ParseEdit(args json.RawMessage) (Edit, error) {
	var in Edit
	if err := json.Unmarshal(args, &in); err != nil {
		return Edit{}, fmt.Errorf("the minutes are not as described: %w", err)
	}
	if !domain.IsID(in.MeetingID) {
		return Edit{}, errors.New("give the meeting_id of a meeting of the topic")
	}
	m := in.Minutes.Clean()
	size := len(m.Summary)
	for _, s := range append(append([]string{}, m.Participants...), m.Decisions...) {
		size += len(s)
	}
	for _, a := range m.Actions {
		size += len(a.Task) + len(a.Owner)
	}
	if size > maxText || len(m.Participants)+len(m.Decisions)+len(m.Actions) > maxItems {
		return Edit{}, errors.New("the minutes are too long")
	}
	if m.Summary == "" {
		return Edit{}, errors.New("the summary cannot be empty")
	}
	in.Minutes = m
	return in, nil
}

// Merge keeps what Claude does not know about: the actions that became topics.
func Merge(old, m domain.Minutes) domain.Minutes {
	for i, a := range m.Actions {
		a.Planted = false
		for _, o := range old.Actions {
			if o.Planted && strings.EqualFold(o.Task, a.Task) {
				a.Planted = true
			}
		}
		m.Actions[i] = a
	}
	return m
}

// forClaude leaves out what only Greenhouse uses.
func forClaude(m domain.Minutes) any {
	type action struct {
		Task  string `json:"task"`
		Owner string `json:"owner"`
		Due   string `json:"due"`
	}
	out := struct {
		Participants []string `json:"participants"`
		Summary      string   `json:"summary"`
		Decisions    []string `json:"decisions"`
		Actions      []action `json:"actions"`
	}{Participants: m.Participants, Summary: m.Summary, Decisions: m.Decisions, Actions: []action{}}
	for _, a := range m.Actions {
		out.Actions = append(out.Actions, action{a.Task, a.Owner, a.Due})
	}
	return out
}

// Lines writes minutes as lines, to show what a change does.
func Lines(m domain.Minutes) []string {
	out := []string{}
	if len(m.Participants) > 0 {
		out = append(out, "Participants: "+strings.Join(m.Participants, ", "))
	}
	for _, p := range strings.Split(m.Summary, "\n") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	for _, d := range m.Decisions {
		out = append(out, "Decision: "+d)
	}
	for _, a := range m.Actions {
		l := "Action: " + a.Task
		if a.Owner != "" {
			l += " (" + a.Owner + ")"
		}
		if a.Due != "" {
			l += ", by " + a.Due
		}
		out = append(out, l)
	}
	return out
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

// maxDiff bounds the lines compared.
const maxDiff = 400

// Diff returns the lines removed from old and those added in new, in order.
func Diff(old, new []string) (removed, added []string) {
	if len(old) > maxDiff || len(new) > maxDiff {
		return old, new
	}
	// Longest common subsequence.
	n, m := len(old), len(new)
	lcs := make([][]int, n+1)
	for i := range lcs {
		lcs[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if old[i] == new[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else {
				lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
			}
		}
	}
	i, j := 0, 0
	for i < n && j < m {
		switch {
		case old[i] == new[j]:
			i, j = i+1, j+1
		case lcs[i+1][j] >= lcs[i][j+1]:
			removed = append(removed, old[i])
			i++
		default:
			added = append(added, new[j])
			j++
		}
	}
	return append(removed, old[i:]...), append(added, new[j:]...)
}
