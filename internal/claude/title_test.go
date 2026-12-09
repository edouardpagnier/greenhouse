package claude

import "testing"

func TestAtRest(t *testing.T) {
	for out, want := range map[string]bool{
		"":                                   false,
		"no title":                           false,
		"\x1b]0;✳ Story\x07":                 true,
		"\x1b]0;✳ Story\x1b\\ more":          true,
		"\x1b]0;◐ Story\x07":                 false,
		"\x1b]0;✳ A\x07 x \x1b]0;◑ A\x07":    false,
		"\x1b]0;◑ A\x07 x \x1b]0;✳ A\x07 y":  true,
		"\x1b]0;✳ A\x07 x \x1b]0;◐ cut":      true, // not complete yet
		"\x1b]0;claude\x07 ✳ in the output ": false,
	} {
		if got := AtRest([]byte(out)); got != want {
			t.Errorf("%q: %v", out, got)
		}
	}
}
