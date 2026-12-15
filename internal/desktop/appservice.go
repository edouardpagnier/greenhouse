package desktop

// AppService exposes window-level actions to the frontend.
type AppService struct {
	shell *Shell
}

// OpenTopic shows the main window focused on a topic.
func (s *AppService) OpenTopic(id string) { s.shell.OpenTopic(id) }

// ShowingTopic tells which topic, and which of its sessions, the main window
// displays ("" for none).
func (s *AppService) ShowingTopic(id, sessionID string) { s.shell.ShowTopic(id, sessionID) }

// ShowMain brings the main window to the front.
func (s *AppService) ShowMain() { s.shell.ShowMain() }

// HideTray hides the menu bar window.
func (s *AppService) HideTray() { s.shell.tray.Hide() }

// OpenSettings shows the settings screen.
func (s *AppService) OpenSettings() { s.shell.OpenSettings() }

// HideGardener hides the gardener's window.
func (s *AppService) HideGardener() { s.shell.gardener.window.Hide() }

// Quit exits Greenhouse.
func (s *AppService) Quit() { s.shell.app.Quit() }
