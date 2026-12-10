// Package hooks lets Claude Code sessions report their state to Greenhouse.
//
// Each session is started with a generated --settings file whose hooks run
// `greenhouse hook`. That short-lived process (Relay) forwards the event to
// the Server listening on 127.0.0.1 inside the app, with a token generated
// at each start. The answer may hold a briefing, which the relay hands to Claude
// Code for the conversation.
package hooks

import "github.com/edouardpagnier/greenhouse/internal/domain"

// TokenHeader carries the token of the topic's session, and TopicHeader the
// topic.
const (
	TokenHeader = "X-Greenhouse-Token"
	TopicHeader = "X-Greenhouse-Topic"
)

// Subcommand is the argument that makes the greenhouse binary act as a relay.
const Subcommand = "hook"

// Payload is what the relay sends. Claude Code's hook input also holds
// prompts and answers: they are not listed here, so they never leave the
// relay.
type Payload struct {
	TopicID          string `json:"topic_id"`
	Event            string `json:"hook_event_name"`
	Source           string `json:"source,omitempty"`            // SessionStart
	NotificationType string `json:"notification_type,omitempty"` // Notification
	// Page of the briefing to return. Only page 0 reports the event.
	Page int `json:"greenhouse_page,omitempty"`
}

// answer is what the server returns when it has something for Claude.
type answer struct {
	Context string `json:"context"`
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
