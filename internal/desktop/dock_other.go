//go:build !darwin

package desktop

// setDockIcon does nothing: elsewhere the taskbar follows the windows.
func setDockIcon(bool) {}
