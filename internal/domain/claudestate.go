package domain

import "encoding/json"

// ClaudeInput is something that can change a topic's Claude state: a hook
// reported by Claude Code, an action of the user, or the end of the process.
// The values are written to the events journal.
type ClaudeInput string

const (
	InputSessionStart ClaudeInput = "session_start" // the session is ready
	InputPrompt       ClaudeInput = "prompt"        // the user sent a prompt
	InputStop         ClaudeInput = "stop"          // Claude finished its turn, or gave up on an error
	InputDelegated    ClaudeInput = "delegated"     // Claude finished its turn, and waits for its helpers
	InputNeedsAnswer  ClaudeInput = "needs_answer"  // Claude shows a permission prompt or a question
	InputTyping       ClaudeInput = "typing"        // the user types in the terminal
	InputInterrupt    ClaudeInput = "interrupt"     // the user stopped Claude, or refused what it asked
	InputFocus        ClaudeInput = "focus"         // the topic comes to the foreground
	InputSessionEnd   ClaudeInput = "session_end"   // Claude Code closes the session
	InputExit         ClaudeInput = "exit"          // the process ended
)

// Helpers is what a hook says about the subagents of a session.
type Helpers struct {
	Started, Stopped string // the id of one of them, or ""
	// Running lists all those at work, when Known.
	Running []string
	Known   bool
}

// Permission is what Claude asks to do, waiting for the user's answer.
type Permission struct {
	Tool  string
	Input json.RawMessage // as Claude Code gives it
	Agent bool            // asked by a helper
}

// LiveText is a part of a message that Claude is writing.
type LiveText struct {
	MessageID string
	Index     int
	Text      string
}

// NextClaudeState is the state machine behind buds. foreground tells whether
// the user is looking at the topic: what finishes under their eyes is
// already read.
func NextClaudeState(cur ClaudeState, in ClaudeInput, foreground bool) ClaudeState {
	switch in {
	case InputSessionStart:
		return ClaudeIdle
	case InputPrompt, InputDelegated: // helpers report to Claude, which goes on by itself
		return ClaudeRunning
	case InputStop:
		if foreground {
			return ClaudeIdle
		}
		return ClaudeDoneUnread
	case InputNeedsAnswer:
		return ClaudeWaitingInput
	case InputTyping:
		if cur == ClaudeWaitingInput {
			return ClaudeRunning
		}
	case InputInterrupt:
		if cur == ClaudeRunning {
			return ClaudeIdle
		}
	case InputFocus:
		if cur == ClaudeDoneUnread {
			return ClaudeIdle
		}
	case InputSessionEnd, InputExit:
		return ClaudeNone
	}
	return cur
}
