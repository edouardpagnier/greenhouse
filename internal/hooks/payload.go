// Package hooks lets Claude Code sessions report their state to Greenhouse.
//
// Each session is started with a generated --settings file whose hooks run
// `greenhouse hook`. That short-lived process (Relay) forwards the event to
// the Server listening on 127.0.0.1 inside the app, with a token generated
// at each start. The answer may hold a briefing, which the relay hands to Claude
// Code for the conversation.
package hooks

import "encoding/json"

import "github.com/edouardpagnier/greenhouse/internal/domain"

// TokenHeader carries the token of the topic's session, and TopicHeader the
// topic.
const (
	TokenHeader = "X-Greenhouse-Token"
	TopicHeader = "X-Greenhouse-Topic"
)

// Subcommand is the argument that makes the greenhouse binary act as a relay.
const Subcommand = "hook"

// Payload is what the relay sends. Claude Code's hook input also holds prompts,
// answers and what tools are used on: they are not listed here, so they never
// leave the relay. The exceptions are the text Claude is writing, and what it
// asks permission to do, which the app shows.
type Payload struct {
	TopicID string `json:"topic_id"`
	// SessionID is Greenhouse's session among the topic's, not Claude Code's.
	SessionID        string `json:"greenhouse_session_id,omitempty"`
	Event            string `json:"hook_event_name"`
	Source           string `json:"source,omitempty"`            // SessionStart
	NotificationType string `json:"notification_type,omitempty"` // Notification
	// The subagent that started or stopped. Claude Code also runs some of its
	// own, without a type.
	AgentID   string `json:"agent_id,omitempty"`
	AgentType string `json:"agent_type,omitempty"`
	// Tasks are still at work when Claude finishes its turn (Stop).
	Tasks []task `json:"background_tasks,omitempty"`
	// The message being written (MessageDisplay).
	MessageID string `json:"message_id,omitempty"`
	Index     int    `json:"index,omitempty"`
	Delta     string `json:"delta,omitempty"`
	// What Claude asks to do (PermissionRequest), shown for the user to answer.
	ToolName  string          `json:"tool_name,omitempty"`
	ToolInput json.RawMessage `json:"tool_input,omitempty"`
	// Page of the briefing to return. Only page 0 reports the event.
	Page int `json:"greenhouse_page,omitempty"`
}

// task leaves out the description and the command.
type task struct {
	ID     string `json:"id"`
	Type   string `json:"type"`
	Status string `json:"status"`
}

// helpers returns what the event says about subagents. Other tasks do not
// count: a server left running does not mean that Claude is working.
func (p Payload) helpers() domain.Helpers {
	switch p.Event {
	case "SubagentStart":
		if p.AgentType != "" {
			return domain.Helpers{Started: p.AgentID}
		}
	case "SubagentStop":
		return domain.Helpers{Stopped: p.AgentID}
	case "Stop":
		h := domain.Helpers{Known: true}
		for _, t := range p.Tasks {
			if t.Type == "subagent" && t.Status == "running" {
				h.Running = append(h.Running, t.ID)
			}
		}
		return h
	case "SessionStart":
		return domain.Helpers{Known: p.Source != "compact"}
	}
	return domain.Helpers{}
}

// answer is what the server returns when it has something for Claude.
type answer struct {
	Context string `json:"context,omitempty"`
	// Decision is allow or deny, when the user answered a permission in the app.
	Decision string `json:"decision,omitempty"`
}

// input translates a hook event for the state machine. ok is false for
// events that say nothing about the state.
func (p Payload) input() (in domain.ClaudeInput, ok bool) {
	switch p.Event {
	case "SessionStart":
		// Compaction restarts the session in the middle of a turn: Claude
		// is still working.
		return domain.InputSessionStart, p.Source != "compact"
	case "UserPromptSubmit":
		return domain.InputPrompt, true
	case "Stop", "StopFailure": // StopFailure replaces Stop on API errors
		return domain.InputStop, true
	case "PermissionRequest": // the notification only comes after some seconds
		return domain.InputNeedsAnswer, true
	case "Notification":
		switch p.NotificationType {
		case "permission_prompt", "elicitation_dialog", "elicitation_url_dialog":
			return domain.InputNeedsAnswer, true
		}
	case "SessionEnd":
		return domain.InputSessionEnd, true
	}
	return "", false
}

// Tools whose permission is always answered in the terminal: they ask the user
// to choose, rather than to allow.
var choices = map[string]bool{"AskUserQuestion": true, "ExitPlanMode": true, "EnterPlanMode": true}

// asks reports a permission that the app may answer.
func (p Payload) asks() bool {
	return p.Event == "PermissionRequest" && p.ToolName != "" && !choices[p.ToolName] &&
		len(p.ToolInput) > 0 && len(p.ToolInput) <= maxToolInput && json.Valid(p.ToolInput)
}
