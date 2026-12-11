//go:build !darwin

package topicfiles

import (
	"os"
	"time"
)

// born does not know when a file was created: it is then never taken for one
// that Claude made.
func born(os.FileInfo) (time.Time, bool) { return time.Time{}, false }
