//go:build !darwin

package desktop

import "errors"

func watchLaunch() {}

func launchedAtLogin() bool { return false }

// confirm is not implemented here yet: it accepts.
func confirm(title, text, action string) bool { return true }

func openFile(path string, reveal bool) error { return errors.New("not available here yet") }

func trashFile(path string) error { return errors.New("not available here yet") }
