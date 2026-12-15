package desktop

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/edouardpagnier/greenhouse/internal/clock"
	"github.com/edouardpagnier/greenhouse/internal/paths"
	"github.com/edouardpagnier/greenhouse/internal/prefs"
	"github.com/edouardpagnier/greenhouse/internal/store"
	"github.com/edouardpagnier/greenhouse/internal/update"
)

// EventUpdate carries an UpdateStatus when it changes.
const EventUpdate = "update:status"

func init() {
	application.RegisterEvent[UpdateStatus](EventUpdate)
}

// UpdateStatus is what the settings show about versions.
type UpdateStatus struct {
	// Version is the one running: "dev" outside a built app.
	Version string `json:"version"`
	// Latest is the latest release, once asked.
	Latest *update.Release `json:"latest"`
	// Available is true when Latest is newer than Version.
	Available bool `json:"available"`
	// CheckedAt is when GitHub was last asked.
	CheckedAt *time.Time `json:"checkedAt"`
	// Error is the last check's or install's, for the user.
	Error string `json:"error"`
	// Installing is "", "downloading" or "installing".
	Installing string `json:"installing"`
	// Installable is false when this copy cannot replace itself, and Why says
	// why.
	Installable bool   `json:"installable"`
	Why         string `json:"why"`
}

// updater checks the GitHub releases and replaces the app with a newer one,
// signed with the same certificate as the running app.
type updater struct {
	checker *update.Checker
	bundle  string // the running .app, "" outside one
	version string
	paths   paths.Paths
	store   *store.Store
	prefs   func(context.Context) prefs.Prefs
	emit    func(UpdateStatus)
	// restart quits, then opens the app at path once quit.
	restart func(path string)
	clock   clock.Clock
	log     *slog.Logger

	mu     sync.Mutex
	status UpdateStatus
}

func newUpdater(u *updater) *updater {
	if u.bundle == "" {
		u.bundle = runningBundle()
	}
	u.version = "dev"
	if u.bundle != "" {
		if v := plistValue(u.bundle, "CFBundleShortVersionString"); v != "" {
			u.version = v
		}
	}
	u.status = UpdateStatus{Version: u.version}
	u.status.Installable, u.status.Why = u.installable()
	return u
}

func (u *updater) installable() (bool, string) {
	if u.bundle == "" {
		return false, "This is a development build."
	}
	if syscall.Access(filepath.Dir(u.bundle), 2) != nil { // W_OK
		return false, "Greenhouse cannot write to " + filepath.Dir(u.bundle) + "."
	}
	return true, ""
}

// runningBundle is the .app of this program, or "".
func runningBundle() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		return ""
	}
	macos := filepath.Dir(exe)
	contents := filepath.Dir(macos)
	app := filepath.Dir(contents)
	if filepath.Base(macos) != "MacOS" || filepath.Base(contents) != "Contents" || filepath.Ext(app) != ".app" {
		return ""
	}
	return app
}

// plistValue reads a string of the Info.plist of a bundle, or "".
func plistValue(bundle, key string) string {
	b, err := os.ReadFile(filepath.Join(bundle, "Contents", "Info.plist"))
	if err != nil {
		return ""
	}
	re := regexp.MustCompile(`<key>` + regexp.QuoteMeta(key) + `</key>\s*<string>([^<]*)</string>`)
	if m := re.FindSubmatch(b); m != nil {
		return strings.TrimSpace(string(m[1]))
	}
	return ""
}

func (u *updater) get() UpdateStatus {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.status
}

func (u *updater) set(f func(*UpdateStatus)) UpdateStatus {
	u.mu.Lock()
	f(&u.status)
	s := u.status
	u.mu.Unlock()
	if u.emit != nil {
		u.emit(s)
	}
	return s
}

// check asks GitHub for the latest release.
func (u *updater) check(ctx context.Context) UpdateStatus {
	r, err := u.checker.Latest(ctx)
	now := u.clock.Now()
	return u.set(func(s *UpdateStatus) {
		s.CheckedAt, s.Error = &now, ""
		switch {
		case errors.Is(err, update.ErrNoRelease):
			s.Latest, s.Available = nil, false
		case err != nil:
			s.Error = err.Error()
			if r.Version != "" { // a release without an app for this Mac
				s.Latest, s.Available = &r, false
			}
		default:
			s.Latest, s.Available = &r, update.Newer(r.Version, s.Version)
			if s.Available {
				u.log.Info("a newer version is out", "version", r.Version)
			}
		}
	})
}

// run checks once a day while the user wants it.
func (u *updater) run(ctx context.Context) {
	t := time.NewTimer(time.Minute) // not while the app starts
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		s := u.get()
		if u.prefs(ctx).CheckUpdates && s.Installing == "" && (s.CheckedAt == nil || u.clock.Now().Sub(*s.CheckedAt) >= 24*time.Hour) {
			u.check(ctx)
		}
		t.Reset(time.Hour)
	}
}

// install downloads the latest release, checks it, backs up the database,
// puts the new app in place of this one and restarts. The previous app is
// kept in the data folder.
func (u *updater) install(ctx context.Context) error {
	s := u.get()
	switch {
	case s.Installing != "":
		return errors.New("already installing")
	case !s.Installable:
		return errors.New(s.Why)
	case !s.Available || s.Latest == nil:
		return errors.New("there is no newer version")
	}
	if busy, err := u.store.Busy(ctx); err != nil {
		return err
	} else if busy != "" {
		return fmt.Errorf("not now: %s. Try again once it is done", busy)
	}
	rel := *s.Latest
	u.set(func(s *UpdateStatus) { s.Installing, s.Error = "downloading", "" })
	err := u.replace(ctx, rel)
	if err != nil {
		u.log.Warn("update failed", "version", rel.Version, "err", err)
		u.set(func(s *UpdateStatus) { s.Installing, s.Error = "", err.Error() })
		return err
	}
	u.log.Info("updated, restarting", "version", rel.Version)
	u.restart(u.bundle)
	return nil
}

func (u *updater) replace(ctx context.Context, rel update.Release) error {
	// The new app must satisfy what the running one was signed with.
	out, err := exec.CommandContext(ctx, "/usr/bin/codesign", "-d", "-r-", u.bundle).CombinedOutput()
	if err != nil {
		return fmt.Errorf("the signature of this copy cannot be read: %s", firstLine(string(out)))
	}
	var requirement string
	for _, l := range strings.Split(string(out), "\n") {
		if r, ok := strings.CutPrefix(l, "designated => "); ok {
			requirement = r
		}
	}
	if !strings.Contains(requirement, "certificate") {
		return errors.New("this copy is not signed with a certificate, so an update cannot be checked: download it from GitHub")
	}

	dir := filepath.Join(u.paths.RunDir(), "update")
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	zip, err := u.checker.Download(ctx, rel, dir)
	if err != nil {
		return err
	}
	u.set(func(s *UpdateStatus) { s.Installing = "installing" })
	unzipped := filepath.Join(dir, "app")
	if out, err := exec.CommandContext(ctx, "/usr/bin/ditto", "-x", "-k", zip, unzipped).CombinedOutput(); err != nil {
		return fmt.Errorf("the download cannot be opened: %s", firstLine(string(out)))
	}
	entries, err := os.ReadDir(unzipped)
	if err != nil {
		return err
	}
	if len(entries) != 1 || entries[0].Name() != filepath.Base(u.bundle) || !entries[0].IsDir() {
		return errors.New("the download does not hold the app")
	}
	app := filepath.Join(unzipped, entries[0].Name())
	if plistValue(app, "CFBundleIdentifier") != plistValue(u.bundle, "CFBundleIdentifier") || plistValue(app, "CFBundleShortVersionString") != rel.Version {
		return errors.New("the download is not the version expected")
	}
	if out, err := exec.CommandContext(ctx, "/usr/bin/codesign", "--verify", "--deep", "--strict", "-R="+requirement, app).CombinedOutput(); err != nil {
		return fmt.Errorf("the new version is not signed like this one, so it was not installed: %s", firstLine(string(out)))
	}

	backups := filepath.Join(u.paths.Root, "backups")
	if err := os.MkdirAll(backups, 0o700); err != nil {
		return err
	}
	backup := filepath.Join(backups, fmt.Sprintf("greenhouse-before-%s-%s.db", rel.Version, u.clock.Now().Format("20060102-150405")))
	if err := u.store.Backup(ctx, backup); err != nil {
		return fmt.Errorf("the database could not be backed up: %w", err)
	}

	previous := filepath.Join(u.paths.Root, "previous", filepath.Base(u.bundle))
	if err := os.RemoveAll(filepath.Dir(previous)); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(previous), 0o700); err != nil {
		return err
	}
	// A running app can be moved: its files stay open.
	if err := os.Rename(u.bundle, previous); err != nil {
		return fmt.Errorf("the app could not be moved aside: %w", err)
	}
	if err := os.Rename(app, u.bundle); err != nil {
		if out, derr := exec.Command("/usr/bin/ditto", app, u.bundle).CombinedOutput(); derr != nil {
			os.RemoveAll(u.bundle)
			if rerr := os.Rename(previous, u.bundle); rerr != nil {
				return fmt.Errorf("the update failed and the previous app is in %s: %w", previous, rerr)
			}
			return fmt.Errorf("the new app could not be put in place: %s", firstLine(string(out)))
		}
	}
	return nil
}

func firstLine(s string) string {
	s, _, _ = strings.Cut(strings.TrimSpace(s), "\n")
	if len(s) > 300 {
		s = s[:300]
	}
	return s
}

// relaunch opens the app at path once this process has quit.
func relaunch(path string) error {
	cmd := exec.Command("/bin/sh", "-c", `while /bin/kill -0 "$1" 2>/dev/null; do /bin/sleep 0.2; done; exec /usr/bin/open "$2"`,
		"greenhouse-update", fmt.Sprint(os.Getpid()), path)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return cmd.Start()
}

// UpdateService shows the version and installs updates.
type UpdateService struct {
	updater *updater
	shell   *Shell
}

// Status returns the version and what the last check found.
func (s *UpdateService) Status() UpdateStatus { return s.updater.get() }

// Check asks GitHub for the latest release now.
func (s *UpdateService) Check(ctx context.Context) UpdateStatus { return s.updater.check(ctx) }

// Install installs the newer version and restarts Greenhouse.
func (s *UpdateService) Install(ctx context.Context) error {
	return s.updater.install(context.WithoutCancel(ctx))
}

// OpenRelease shows the latest release on GitHub, in the browser.
func (s *UpdateService) OpenRelease() error {
	st := s.updater.get()
	if st.Latest == nil || !strings.HasPrefix(st.Latest.Page, "https://github.com/") {
		return errors.New("no release to show")
	}
	return s.shell.app.Browser.OpenURL(st.Latest.Page)
}
