package desktop

import (
	"context"
	"log/slog"
	"os"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/edouardpagnier/greenhouse/internal/garden"
	"github.com/edouardpagnier/greenhouse/internal/meeting"
	"github.com/edouardpagnier/greenhouse/internal/session"
)

// Event names shared with the frontend.
const (
	EventTopicsChanged = "topics:changed"
	EventOpenTopic     = "nav:open-topic"
	EventOpenSettings  = "nav:open-settings"
	EventOpenSearch    = "nav:open-search"
)

func init() {
	application.RegisterEvent[string](EventOpenTopic)
}

// Shell owns the native pieces: windows, menu bar icon, dialogs.
type Shell struct {
	updates *updater
	app     *application.App
	main    *application.WebviewWindow
	tray    *application.WebviewWindow
	icon    *application.SystemTray

	plainIcon, budIcon []byte

	garden     *garden.Garden
	notifier   *notifier
	gardener   *gardenerWindow
	sessions   *session.Service
	budChanged chan struct{} // capacity 1: coalesces icon refreshes

	recorder         *meeting.Recorder
	recordingChanged chan struct{} // same
	stopItem         *application.MenuItem

	foregroundMu sync.Mutex
	shownTopic   string // topic displayed in the main window, focused or not
	shownSession string // and its session shown
}

func newShell(app *application.App, g *garden.Garden, sessions *session.Service, recorder *meeting.Recorder, log *slog.Logger) *Shell {
	s := &Shell{
		app: app, plainIcon: trayIconPNG(false), budIcon: trayIconPNG(true),
		garden: g, sessions: sessions, budChanged: make(chan struct{}, 1),
		recorder: recorder, recordingChanged: make(chan struct{}, 1),
	}

	s.main = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:      "main",
		Title:     "Greenhouse",
		Width:     1100,
		Height:    720,
		MinWidth:  720,
		MinHeight: 480,
		URL:       "/",
		Hidden:    true, // see start
		Mac: application.MacWindow{
			InvisibleTitleBarHeight: 38,
			TitleBar:                application.MacTitleBarHiddenInset,
		},
	})
	// Closing the main window only hides it: the app lives in the menu bar,
	// and is in the Dock as long as this window is open.
	s.main.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		s.main.Hide()
		setDockIcon(false)
		e.Cancel()
	})

	// Claude finishing in the topic under the user's eyes leaves no bud.
	s.main.OnWindowEvent(events.Common.WindowFocus, func(*application.WindowEvent) { s.refreshForeground() })
	s.main.OnWindowEvent(events.Common.WindowLostFocus, func(*application.WindowEvent) { s.refreshForeground() })

	s.tray = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:            "tray",
		Title:           "Greenhouse",
		Width:           360,
		Height:          560,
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

	s.gardener = newGardenerWindow(app)

	// Opening the app again (Dock, Finder) means the main window. Without this
	// Wails would show every hidden window.
	app.Event.RegisterApplicationEventHook(events.Mac.ApplicationShouldHandleReopen, func(e *application.ApplicationEvent) {
		e.Cancel()
		s.ShowMain()
	})
	app.Menu.Set(s.appMenu())

	menu := application.NewMenu()
	s.stopItem = menu.Add("Stop Recording").SetHidden(true).OnClick(func(*application.Context) { go recorder.Stop("") })
	menu.Add("Open Greenhouse").OnClick(func(*application.Context) { s.ShowMain() })
	menu.Add("Ask the Gardener…").OnClick(func(*application.Context) { s.gardener.show(false) })
	menu.Add("Search…").OnClick(func(*application.Context) { s.OpenSearch() })
	menu.Add("Settings…").OnClick(func(*application.Context) { s.OpenSettings() })
	menu.AddSeparator()
	menu.Add("Quit Greenhouse").OnClick(func(*application.Context) { app.Quit() })

	s.icon = app.SystemTray.New()
	s.icon.SetTemplateIcon(s.plainIcon)
	s.icon.SetTooltip("Greenhouse")
	s.icon.SetMenu(menu)
	s.icon.AttachWindow(s.tray).WindowOffset(5)
	s.notifier = newNotifier(s, g, log)
	go s.watchBud()
	go s.watchRecording()
	return s
}

// ShowTopic records which topic, and which of its sessions, the main window
// displays ("" for none).
func (s *Shell) ShowTopic(id, sessionID string) {
	if sessionID == "" {
		sessionID = id
	}
	s.foregroundMu.Lock()
	s.shownTopic, s.shownSession = id, sessionID
	s.foregroundMu.Unlock()
	s.refreshForeground()
}

// refreshForeground works out which topic the user is looking at. It asks
// the window rather than trusting the event: Wails runs listeners
// concurrently, so quick focus changes may be reported out of order.
func (s *Shell) refreshForeground() {
	s.foregroundMu.Lock()
	defer s.foregroundMu.Unlock()
	id, session := "", ""
	if s.main.IsFocused() {
		id, session = s.shownTopic, s.shownSession
	}
	s.sessions.SetForeground(context.Background(), id, session)
	if id != "" {
		s.notifier.clear(id)
	}
}

// watchBud keeps the menu bar icon in line with the topics. It has its own
// goroutine because changing the icon waits for the main thread, which on
// quit waits for the sessions to end, and those report a topic change.
func (s *Shell) watchBud() {
	shown := false
	for range s.budChanged {
		bud, err := s.garden.HasBud(context.Background())
		if err != nil || bud == shown {
			continue
		}
		s.SetBud(bud)
		shown = bud
	}
}

// start opens the main window with the app, except at login: Greenhouse then
// stays in the menu bar.
func (s *Shell) start() {
	if !launchedAtLogin() {
		s.ShowMain()
		return
	}
	// Wails puts the app in the Dock at about the same time: have the last word.
	time.Sleep(time.Second)
	if !s.main.IsVisible() {
		setDockIcon(false)
	}
}

// ShowMain brings the main window to the front.
func (s *Shell) ShowMain() {
	setDockIcon(true)
	if s.main.IsMinimised() {
		s.main.UnMinimise()
	}
	s.main.Show()
	s.main.Focus()
}

// OpenTopic shows the main window on a topic.
func (s *Shell) OpenTopic(id string) {
	s.tray.Hide()
	s.ShowMain()
	s.app.Event.Emit(EventOpenTopic, id)
}

// CheckForUpdates shows the settings, where the version is, and asks GitHub.
func (s *Shell) CheckForUpdates() {
	s.OpenSettings()
	if s.updates != nil {
		go s.updates.check(s.app.Context())
	}
}

// OpenSettings shows the main window on the settings screen.
func (s *Shell) OpenSettings() {
	s.tray.Hide()
	s.ShowMain()
	s.app.Event.Emit(EventOpenSettings)
}

// OpenSearch shows the main window on the search screen.
func (s *Shell) OpenSearch() {
	s.tray.Hide()
	s.ShowMain()
	s.app.Event.Emit(EventOpenSearch)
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
	select {
	case s.budChanged <- struct{}{}:
	default: // a refresh is already due
	}
}

func (s *Shell) pickProgram() (string, error) {
	return s.app.Dialog.OpenFile().
		CanChooseDirectories(false).
		CanChooseFiles(true).
		ShowHiddenFiles(true). // claude usually lives in ~/.local/bin
		ResolvesAliases(false).
		SetTitle("Choose the claude program").
		AttachToWindow(s.main).
		PromptForSingleSelection()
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
