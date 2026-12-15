package desktop

import (
	"context"
	"errors"
	"log/slog"
	"os/user"
	"strings"
	"sync"

	"github.com/edouardpagnier/greenhouse/internal/claude"
	"github.com/edouardpagnier/greenhouse/internal/domain"
	"github.com/edouardpagnier/greenhouse/internal/garden"
	"github.com/edouardpagnier/greenhouse/internal/prefs"
)

// SettingsView is what the settings screen shows and sends back.
type SettingsView struct {
	Name             string `json:"name"` // "" for the name of the account
	Reminders        bool   `json:"reminders"`
	DoneAfterMinutes int    `json:"doneAfterMinutes"`
	// Wilting delays by horizon, in minutes.
	WiltToday   int `json:"wiltToday"`
	WiltWeek    int `json:"wiltWeek"`
	WiltMonth   int `json:"wiltMonth"`
	WiltSomeday int `json:"wiltSomeday"`

	QuietHours bool   `json:"quietHours"`
	QuietFrom  string `json:"quietFrom"` // HH:MM
	QuietTo    string `json:"quietTo"`

	// Minutes sends each transcript to Claude for the minutes.
	Minutes bool `json:"minutes"`
	// Briefing gives each Claude session its topic.
	Briefing bool `json:"briefing"`
	// Manager lets each Claude session hand work to subagents.
	Manager bool `json:"manager"`
	// Review goes back to the topics of the day, once a day.
	Review bool `json:"review"`

	Shortcut     string `json:"shortcut"` // "" for none
	CheckUpdates bool   `json:"checkUpdates"`
	ClaudeBinary string `json:"claudeBinary"` // "" for automatic
}

// SettingsStatus tells what the system makes of the settings.
type SettingsStatus struct {
	// NotificationsAllowed is false when macOS will not show reminders.
	NotificationsAllowed bool `json:"notificationsAllowed"`
	// ShortcutActive is false when the shortcut could not be registered.
	ShortcutActive bool `json:"shortcutActive"`
	// OpenAtLogin is kept by the system, where the user can change it too.
	OpenAtLogin bool `json:"openAtLogin"`
	// AccountName is used when the user gave no name.
	AccountName string `json:"accountName"`
}

func toSettingsView(p prefs.Prefs) SettingsView {
	return SettingsView{
		Name: p.Name, Reminders: p.Reminders, DoneAfterMinutes: p.DoneAfterMinutes,
		WiltToday:   p.WiltAfterMinutes[domain.HorizonToday],
		WiltWeek:    p.WiltAfterMinutes[domain.HorizonWeek],
		WiltMonth:   p.WiltAfterMinutes[domain.HorizonMonth],
		WiltSomeday: p.WiltAfterMinutes[domain.HorizonSomeday],
		QuietHours:  p.QuietHours, QuietFrom: p.QuietFrom, QuietTo: p.QuietTo,
		Minutes: p.Minutes, Briefing: p.Briefing, Manager: p.Manager, Review: p.Review, Shortcut: p.Shortcut, ClaudeBinary: p.ClaudeBinary, CheckUpdates: p.CheckUpdates,
	}
}

func (v SettingsView) prefs() prefs.Prefs {
	return prefs.Prefs{
		Name: strings.TrimSpace(v.Name), Reminders: v.Reminders, DoneAfterMinutes: v.DoneAfterMinutes,
		WiltAfterMinutes: map[domain.Horizon]int{
			domain.HorizonToday: v.WiltToday, domain.HorizonWeek: v.WiltWeek,
			domain.HorizonMonth: v.WiltMonth, domain.HorizonSomeday: v.WiltSomeday,
		},
		QuietHours: v.QuietHours, QuietFrom: v.QuietFrom, QuietTo: v.QuietTo,
		Minutes: v.Minutes, Briefing: v.Briefing, Manager: v.Manager, Review: v.Review, Shortcut: v.Shortcut, ClaudeBinary: v.ClaudeBinary, CheckUpdates: v.CheckUpdates,
	}
}

// accountName is the name of the user's account on this computer.
var accountName = sync.OnceValue(func() string {
	if u, err := user.Current(); err == nil {
		if name := strings.TrimSpace(u.Name); name != "" {
			return name
		}
		return u.Username
	}
	return "The user"
})

// userName is what minutes call the user.
func userName(p prefs.Prefs) string {
	if p.Name != "" {
		return p.Name
	}
	return accountName()
}

// SettingsService exposes the preferences to the settings screen.
type SettingsService struct {
	garden *garden.Garden
	shell  *Shell
	log    *slog.Logger
}

// Get returns the current settings.
func (s *SettingsService) Get(ctx context.Context) SettingsView {
	return toSettingsView(s.garden.Prefs(ctx))
}

// Defaults returns the settings of a new user.
func (s *SettingsService) Defaults() SettingsView { return toSettingsView(prefs.Default()) }

// Status tells whether the system lets the settings take effect.
func (s *SettingsService) Status() SettingsStatus {
	login, err := s.shell.app.Autostart.IsEnabled()
	if err != nil {
		s.log.Warn("read login item", "err", err)
	}
	return SettingsStatus{
		NotificationsAllowed: s.shell.notifier.allowed(),
		ShortcutActive:       s.shell.gardener.active() != "",
		OpenAtLogin:          login,
		AccountName:          accountName(),
	}
}

// SetOpenAtLogin adds or removes Greenhouse from the login items.
func (s *SettingsService) SetOpenAtLogin(on bool) error {
	login := s.shell.app.Autostart
	if !on {
		return login.Disable()
	}
	if err := login.Enable(); err != nil {
		s.log.Warn("add login item", "err", err)
		return errors.New("macOS refused. Allow Greenhouse in System Settings › General › Login Items")
	}
	if ok, err := login.IsEnabled(); err != nil || !ok {
		return errors.New("allow Greenhouse in System Settings › General › Login Items")
	}
	return nil
}

// Save validates, applies and stores the settings. On error nothing changes.
func (s *SettingsService) Save(ctx context.Context, v SettingsView) error {
	p, before := v.prefs(), s.garden.Prefs(ctx)
	if err := p.Validate(); err != nil {
		return err
	}
	if p.ClaudeBinary != "" && p.ClaudeBinary != before.ClaudeBinary {
		if err := claude.CheckBinary(p.ClaudeBinary); err != nil {
			return err
		}
	}
	// Only when it changes: a shortcut refused at startup must not prevent
	// saving the rest.
	active := s.shell.gardener.active()
	if p.Shortcut != before.Shortcut {
		if err := s.shell.gardener.setShortcut(p.Shortcut); err != nil {
			s.log.Warn("register shortcut", "shortcut", p.Shortcut, "err", err)
			return errors.New("this shortcut is not available, another app may be using it")
		}
	}
	if err := s.garden.SavePrefs(ctx, p); err != nil {
		if err := s.shell.gardener.setShortcut(active); err != nil {
			s.log.Warn("restore shortcut", "err", err)
		}
		return err
	}
	return nil
}

// PickClaudeBinary opens the native file picker. It returns "" if cancelled.
func (s *SettingsService) PickClaudeBinary() (string, error) { return s.shell.pickProgram() }
