package desktop

import (
	"os"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// Event names shared with the frontend.
const (
	EventTopicsChanged = "topics:changed"
	EventOpenTopic     = "nav:open-topic"
)

func init() {
	application.RegisterEvent[string](EventOpenTopic)
}

// Shell owns the native pieces: windows, menu bar icon, dialogs.
type Shell struct {
	app  *application.App
	main *application.WebviewWindow
	tray *application.WebviewWindow
	icon *application.SystemTray

	plainIcon, budIcon []byte
}

func newShell(app *application.App) *Shell {
	s := &Shell{app: app, plainIcon: trayIconPNG(false), budIcon: trayIconPNG(true)}

	s.main = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:      "main",
		Title:     "Greenhouse",
		Width:     1100,
		Height:    720,
		MinWidth:  720,
		MinHeight: 480,
		URL:       "/",
		Mac: application.MacWindow{
			InvisibleTitleBarHeight: 38,
			TitleBar:                application.MacTitleBarHiddenInset,
		},
	})
	// Closing the main window only hides it: the app lives in the menu bar.
	s.main.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		s.main.Hide()
		e.Cancel()
	})

	s.tray = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:            "tray",
		Title:           "Greenhouse",
		Width:           360,
		Height:          520,
		URL:             "/#/tray",
		Frameless:       true,
		Hidden:          true,
		AlwaysOnTop:     true,
		DisableResize:   true,
		HideOnEscape:    true,
		HideOnFocusLost: true,
		Windows:         application.WindowsWindow{HiddenOnTaskbar: true},
	})
	s.tray.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		s.tray.Hide()
		e.Cancel()
	})

	menu := application.NewMenu()
	menu.Add("Open Greenhouse").OnClick(func(*application.Context) { s.ShowMain() })
	menu.AddSeparator()
	menu.Add("Quit Greenhouse").OnClick(func(*application.Context) { app.Quit() })

	s.icon = app.SystemTray.New()
	s.icon.SetTemplateIcon(s.plainIcon)
	s.icon.SetTooltip("Greenhouse")
	s.icon.SetMenu(menu)
	s.icon.AttachWindow(s.tray).WindowOffset(5)
	return s
}

// ShowMain brings the main window to the front.
func (s *Shell) ShowMain() {
	s.main.Show()
	s.main.Focus()
}

// OpenTopic shows the main window on a topic.
func (s *Shell) OpenTopic(id string) {
	s.tray.Hide()
	s.ShowMain()
	s.app.Event.Emit(EventOpenTopic, id)
}

// SetBud switches the menu bar icon between the plain leaf and the leaf
// with a bud indicator.
func (s *Shell) SetBud(on bool) {
	if on {
		s.icon.SetTemplateIcon(s.budIcon)
	} else {
		s.icon.SetTemplateIcon(s.plainIcon)
	}
}

// TopicsChanged implements garden.Publisher.
func (s *Shell) TopicsChanged() {
	s.app.Event.Emit(EventTopicsChanged)
}

func (s *Shell) pickFolder() (string, error) {
	dlg := s.app.Dialog.OpenFile().
		CanChooseDirectories(true).
		CanChooseFiles(false).
		CanCreateDirectories(true).
		SetTitle("Choose a working folder").
		AttachToWindow(s.main)
	if home, err := os.UserHomeDir(); err == nil {
		dlg = dlg.SetDirectory(home)
	}
	return dlg.PromptForSingleSelection()
}
