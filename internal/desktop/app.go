// Package desktop wires Greenhouse's core to the Wails runtime: windows,
// menu bar icon, dialogs and the services the frontend calls. It is the only
// package that imports Wails.
package desktop

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/edouardpagnier/greenhouse/internal/clock"
	"github.com/edouardpagnier/greenhouse/internal/garden"
	"github.com/edouardpagnier/greenhouse/internal/paths"
	"github.com/edouardpagnier/greenhouse/internal/store"
)

// BundleID identifies the app (single-instance lock, notifications).
const BundleID = "io.github.edouardpagnier.greenhouse"

// lazyPublisher forwards to the shell once it exists: services must be
// registered before the windows are created.
type lazyPublisher struct{ shell *Shell }

func (p *lazyPublisher) TopicsChanged() {
	if p.shell != nil {
		p.shell.TopicsChanged()
	}
}

// Run starts the desktop application and blocks until it quits.
func Run(assets fs.FS) error {
	p, err := paths.Default()
	if err != nil {
		return err
	}
	if err := p.EnsureBase(); err != nil {
		return fmt.Errorf("create data directories: %w", err)
	}
	logOut, closeLog, err := openLog(p)
	if err != nil {
		return err
	}
	defer closeLog()
	logger := slog.New(slog.NewTextHandler(logOut, &slog.HandlerOptions{Level: slog.LevelInfo}))
	// Wails logs every asset request at Info: keep only its warnings.
	wailsLogger := slog.New(slog.NewTextHandler(logOut, &slog.HandlerOptions{Level: slog.LevelWarn})).
		With("component", "wails")
	slog.SetDefault(logger)

	ctx := context.Background()
	st, err := store.Open(ctx, p.Database())
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer st.Close()

	pub := &lazyPublisher{}
	g := garden.New(st, clock.Real{}, p, pub, logger)
	topics := &TopicService{garden: g}
	appSvc := &AppService{}

	var shell *Shell
	app := application.New(application.Options{
		Name:        "Greenhouse",
		Description: "A menu bar greenhouse where your topics grow, with Claude Code built in",
		Logger:      wailsLogger,
		Services: []application.Service{
			application.NewService(topics),
			application.NewService(appSvc),
		},
		Assets: application.AssetOptions{Handler: application.AssetFileServerFS(assets)},
		Mac: application.MacOptions{
			// Menu bar app: no Dock icon. Keep the default (false) for
			// ApplicationShouldTerminateAfterLastWindowClosed, otherwise
			// hiding the last window would quit the app.
			ActivationPolicy: application.ActivationPolicyAccessory,
		},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: BundleID,
			OnSecondInstanceLaunch: func(application.SecondInstanceData) {
				if shell != nil {
					shell.ShowMain()
				}
			},
		},
	})

	shell = newShell(app)
	pub.shell = shell
	topics.shell = shell
	appSvc.shell = shell

	logger.Info("greenhouse starting", "data_dir", p.Root)
	return app.Run()
}

// openLog returns a writer to <data>/logs/greenhouse.log (mode 0600) and
// stderr. Never log secrets (hook token) or prompt contents.
func openLog(p paths.Paths) (io.Writer, func(), error) {
	f, err := os.OpenFile(filepath.Join(p.LogDir(), "greenhouse.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, nil, fmt.Errorf("open log file: %w", err)
	}
	return io.MultiWriter(os.Stderr, f), func() { f.Close() }, nil
}
