package desktop

import (
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// EventQuickShown tells the quick plant window to start with an empty,
// focused field.
const EventQuickShown = "quick:shown"

// quickPlant is the small field opened from anywhere by the global shortcut.
type quickPlant struct {
	app    *application.App
	window *application.WebviewWindow

	mu       sync.Mutex
	shortcut string // currently registered, or ""
}

func newQuickPlant(app *application.App) *quickPlant {
	q := &quickPlant{app: app}
	q.window = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:            "quick",
		Title:           "Plant a topic",
		Width:           520,
		Height:          116,
		URL:             "/#/quick",
		Frameless:       true,
		Hidden:          true,
		AlwaysOnTop:     true,
		DisableResize:   true,
		HideOnEscape:    true,
		HideOnFocusLost: true,
		Windows:         application.WindowsWindow{HiddenOnTaskbar: true},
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

func (q *quickPlant) show() {
	q.window.Center()
	q.window.Show()
	q.window.Focus()
	q.app.Event.Emit(EventQuickShown)
}

func (q *quickPlant) toggle() {
	if q.window.IsVisible() {
		q.window.Hide()
		return
	}
	q.show()
}

// setShortcut replaces the global shortcut ("" for none). If the new one is
// refused, the current one stays.
func (q *quickPlant) setShortcut(s string) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	if s == q.shortcut {
		return nil
	}
	if s != "" {
		if err := q.app.GlobalShortcut.Register(s, q.toggle); err != nil {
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
func (q *quickPlant) active() string {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.shortcut
}
