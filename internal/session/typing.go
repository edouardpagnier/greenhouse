package session

import "regexp"

// automatic matches what a terminal emulator sends without a key press:
// focus and mouse reports, and replies to the program's queries. Claude Code
// asks for some of these, so merely selecting a topic writes to its terminal.
var automatic = regexp.MustCompile(`(?s)` +
	`\x1b\[[IO]` + // focus in, focus out
	`|\x1b\[<[0-9;]*[Mm]` + // mouse (SGR)
	`|\x1b\[M.{3}` + // mouse (X10)
	`|\x1b\[[0-9]+;[0-9]+R` + // cursor position
	`|\x1b\[0n` + // device status
	`|\x1b\[[?>=][0-9;]*[cnuR]` + // device attributes, keyboard mode, private status
	`|\x1b\[\??[0-9;]*\$y` + // mode report
	`|\x1b\[[0-9;]*t` + // window size
	`|\x1b[P\]_].*?(?:\x07|\x1b\\)`) // DCS, OSC (colours) and APC replies

// isTyping reports whether terminal input holds something the user typed or
// pasted.
func isTyping(data []byte) bool {
	return len(automatic.ReplaceAll(data, nil)) > 0
}
