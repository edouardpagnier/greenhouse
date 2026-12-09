package desktop

import (
	"strings"
	"testing"
)

func TestQuitWarning(t *testing.T) {
	if quitWarning(0) != "" || !strings.HasPrefix(quitWarning(1), "A Claude session") || !strings.HasPrefix(quitWarning(3), "3 Claude sessions") {
		t.Error(quitWarning(0), quitWarning(1), quitWarning(3))
	}
}
