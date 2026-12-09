package claude

import "bytes"

// restMark starts the terminal title while Claude Code is at rest: waiting
// for a prompt or for an answer. While it works the mark is an animation.
const restMark = "✳"

// AtRest reports whether the last title set in a session's output says that
// Claude is not working. It is false when there is no title to tell.
//
// Claude Code runs no hook when the user interrupts it, and may write nothing
// to the transcript either: the title is the only trace (seen with 2.1.340).
func AtRest(output []byte) bool {
	for {
		i := bytes.LastIndex(output, []byte("\x1b]0;"))
		if i < 0 {
			return false
		}
		title := output[i+4:]
		if bytes.ContainsAny(title, "\x07\x1b") { // complete
			return bytes.HasPrefix(title, []byte(restMark))
		}
		output = output[:i]
	}
}
