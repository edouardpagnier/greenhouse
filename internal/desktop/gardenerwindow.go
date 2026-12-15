package desktop

import (
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// EventGardenerShown tells the gardener's window to start afresh. It carries
// true when the shortcut opened it: the microphone then starts at once.
const EventGardenerShown = "gardener:shown"

func init() {
	application.RegisterEvent[bool](EventGardenerShown)
}

// gardenerWindow is the small floating window of the gardener, opened from
// anywhere by the global shortcut.
type gardenerWindow struct {
	app    *application.App
	window *application.WebviewWindow

	mu       sync.Mutex
	shortcut string // currently registered, or ""
}

func newGardenerWindow(app *application.App) *gardenerWindow {
	q := &gardenerWindow{app: app}
	q.window = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:          "gardener",
		Title:         "Gardener",
		Width:         560,
		Height:        150,
		URL:           "/#/gardener",
		Frameless:     true,
		Hidden:        true,
		AlwaysOnTop:   true,
		DisableResize: true,
		// It stays while the gardener works, even when the user goes back to
		// what they were doing; Escape or the shortcut closes it.
		Windows: application.WindowsWindow{HiddenOnTaskbar: true},
		Mac: application.MacWindow{
			// A non-activating panel takes the keyboard without bringing
			// Greenhouse forward: once it closes, the user is back where
			// they were, full screen apps included.
			WindowClass:      application.MacWindowClassPanel,
			PanelPreferences: application.MacPanelPreferences{FloatingPanel: true, NonActivating: true},
			CollectionBehavior: application.MacWindowCollectionBehaviorMoveToActiveSpace |
				application.MacWindowCollectionBehaviorFullScreenAuxiliary,
		},
	})
	q.window.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		q.window.Hide()
		e.Cancel()
	})
	return q
}

// show opens the window. voice starts the microphone.
func (q *gardenerWindow) show(voice bool) {
	q.window.SetSize(560, 150)
	q.window.Center()
	q.window.Show()
	q.window.Focus()
	q.app.Event.Emit(EventGardenerShown, voice)
}

// pressed opens the window and listens; pressed again, the window decides:
// it sends what was said, or listens again.
func (q *gardenerWindow) pressed() {
	if q.window.IsVisible() {
		q.window.Focus()
		q.app.Event.Emit(EventGardenerShortcut)
		return
	}
	q.show(true)
}

// setShortcut replaces the global shortcut ("" for none). If the new one is
// refused, the current one stays.
func (q *gardenerWindow) setShortcut(s string) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	if s == q.shortcut {
		return nil
	}
	if s != "" {
		if err := q.app.GlobalShortcut.Register(s, q.pressed); err != nil {
			return err
		}
	}
	old := q.shortcut
	q.shortcut = s
	if old != "" {
		return q.app.GlobalShortcut.Unregister(old)
	}
	return nil
}

// active returns the registered shortcut, or "".
func (q *gardenerWindow) active() string {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.shortcut
}
