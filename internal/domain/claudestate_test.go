package domain

import "testing"

func TestNextClaudeState(t *testing.T) {
	all := []ClaudeState{ClaudeNone, ClaudeRunning, ClaudeDoneUnread, ClaudeWaitingInput, ClaudeIdle}

	// Inputs that lead to the same state from anywhere.
	for _, c := range []struct {
		in         ClaudeInput
		foreground bool
		want       ClaudeState
	}{
		{InputSessionStart, false, ClaudeIdle},
		{InputPrompt, false, ClaudeRunning},
		{InputStop, false, ClaudeDoneUnread},
		{InputStop, true, ClaudeIdle},
		{InputNeedsAnswer, false, ClaudeWaitingInput},
		{InputNeedsAnswer, true, ClaudeWaitingInput},
		{InputSessionEnd, false, ClaudeNone},
		{InputExit, true, ClaudeNone},
	} {
		for _, cur := range all {
			if got := NextClaudeState(cur, c.in, c.foreground); got != c.want {
				t.Errorf("%s + %s (foreground %v) = %s, want %s", cur, c.in, c.foreground, got, c.want)
			}
		}
	}

	// Inputs that only matter in one state.
	for _, c := range []struct {
		in       ClaudeInput
		from, to ClaudeState
	}{
		{InputTyping, ClaudeWaitingInput, ClaudeRunning},
		{InputFocus, ClaudeDoneUnread, ClaudeIdle},
		{"unknown", "", ""},
	} {
		for _, cur := range all {
			want := cur
			if cur == c.from {
				want = c.to
			}
			if got := NextClaudeState(cur, c.in, true); got != want {
				t.Errorf("%s + %s = %s, want %s", cur, c.in, got, want)
			}
		}
	}
}
