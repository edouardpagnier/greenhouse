package desktop

import "fmt"

// quitWarning returns what quitting interrupts, or "" if nothing.
func quitWarning(sessions int) string {
	switch sessions {
	case 0:
		return ""
	case 1:
		return "A Claude session is open. Quitting stops it, even if Claude is working. You can resume the conversation later."
	}
	return fmt.Sprintf("%d Claude sessions are open. Quitting stops them, even if Claude is working. You can resume the conversations later.", sessions)
}

// confirmQuit asks before interrupting Claude sessions. Main thread only.
func confirmQuit(sessions int) bool {
	text := quitWarning(sessions)
	return text == "" || confirm("Quit Greenhouse?", text+"\n\nTo keep everything running, close the window instead.", "Quit")
}
