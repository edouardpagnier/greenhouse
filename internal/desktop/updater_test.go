package desktop

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/edouardpagnier/greenhouse/internal/clock"
	"github.com/edouardpagnier/greenhouse/internal/paths"
	"github.com/edouardpagnier/greenhouse/internal/prefs"
	"github.com/edouardpagnier/greenhouse/internal/store"
	"github.com/edouardpagnier/greenhouse/internal/update"
)

func fakeBundle(t *testing.T, dir, version string) string {
	t.Helper()
	app := filepath.Join(dir, "Greenhouse.app")
	os.MkdirAll(filepath.Join(app, "Contents", "MacOS"), 0o700)
	plist := fmt.Sprintf(`<plist><dict>
	<key>CFBundleIdentifier</key>
		<string>io.example.greenhouse</string>
	<key>CFBundleShortVersionString</key>
		<string>%s</string>
</dict></plist>`, version)
	if err := os.WriteFile(filepath.Join(app, "Contents", "Info.plist"), []byte(plist), 0o600); err != nil {
		t.Fatal(err)
	}
	return app
}

func TestUpdater(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	bundle := fakeBundle(t, dir, "0.1.0")
	if plistValue(bundle, "CFBundleIdentifier") != "io.example.greenhouse" || plistValue(bundle, "Missing") != "" {
		t.Fatal("plist")
	}
	latest := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if latest == "" {
			http.NotFound(w, r)
			return
		}
		fmt.Fprintf(w, `{"tag_name":"v%s","html_url":"https://github.com/x","assets":[{"name":"Greenhouse-%[1]s-arm64.zip","browser_download_url":"https://github.com/a"},{"name":"Greenhouse-%[1]s-arm64.zip.sha256","browser_download_url":"https://github.com/b"}]}`, latest)
	}))
	defer srv.Close()
	st, err := store.Open(ctx, filepath.Join(dir, "g.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	var emitted []UpdateStatus
	u := newUpdater(&updater{
		checker: &update.Checker{API: srv.URL, Client: srv.Client(), Arch: "arm64"}, bundle: bundle,
		paths: paths.Paths{Root: dir}, store: st, prefs: func(context.Context) prefs.Prefs { return prefs.Default() },
		clock: clock.NewFake(time.Now()), log: slog.New(slog.DiscardHandler),
		emit:    func(s UpdateStatus) { emitted = append(emitted, s) },
		restart: func(string) { t.Fatal("restarted") },
	})
	if s := u.get(); s.Version != "0.1.0" || !s.Installable {
		t.Fatalf("%+v", s)
	}
	if s := u.check(ctx); s.Latest != nil || s.Available || s.CheckedAt == nil || s.Error != "" {
		t.Fatalf("nothing published: %+v", s)
	}
	if err := u.install(ctx); err == nil || !strings.Contains(err.Error(), "no newer version") {
		t.Fatal(err)
	}
	latest = "0.1.0"
	if s := u.check(ctx); s.Available {
		t.Fatal("the same version is newer")
	}
	latest = "0.2.0"
	if s := u.check(ctx); !s.Available || s.Latest.Version != "0.2.0" || len(emitted) != 3 {
		t.Fatalf("%+v", s)
	}
	// This bundle has no signature: nothing is downloaded nor moved.
	if err := u.install(ctx); err == nil || !strings.Contains(err.Error(), "signature") {
		t.Fatal(err)
	}
	if s := u.get(); s.Installing != "" || s.Error == "" {
		t.Fatalf("%+v", s)
	}
	if _, err := os.Stat(filepath.Join(bundle, "Contents", "Info.plist")); err != nil {
		t.Fatal("the app moved")
	}
	// Outside an app, nothing to install.
	dev := newUpdater(&updater{checker: u.checker, bundle: "", clock: u.clock, log: u.log})
	if s := dev.get(); s.Installable || s.Why == "" {
		t.Fatalf("%+v", s)
	}
}
