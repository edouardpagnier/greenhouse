package desktop

import (
	"os/exec"
	"path/filepath"
)

// openFile opens a document with its app, as a double click would, or shows it
// in the Finder.
func openFile(path string, reveal bool) error {
	if !filepath.IsAbs(path) { // never taken for an option of open
		return exec.ErrNotFound
	}
	args := []string{path}
	if reveal {
		args = []string{"-R", path}
	}
	return exec.Command("/usr/bin/open", args...).Run()
}
