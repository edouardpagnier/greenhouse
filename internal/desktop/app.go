// Package desktop wires Greenhouse's core to the Wails runtime: windows,
// menu bar icon, dialogs and the services the frontend calls. It is the only
// package that imports Wails.
package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/edouardpagnier/greenhouse/internal/briefing"
	"github.com/edouardpagnier/greenhouse/internal/capture"
	"github.com/edouardpagnier/greenhouse/internal/claude"
	"github.com/edouardpagnier/greenhouse/internal/clock"
	"github.com/edouardpagnier/greenhouse/internal/conversation"
	"github.com/edouardpagnier/greenhouse/internal/domain"
	"github.com/edouardpagnier/greenhouse/internal/garden"
	"github.com/edouardpagnier/greenhouse/internal/gardener"
	"github.com/edouardpagnier/greenhouse/internal/hooks"
	"github.com/edouardpagnier/greenhouse/internal/meeting"
	"github.com/edouardpagnier/greenhouse/internal/minutes"
	"github.com/edouardpagnier/greenhouse/internal/morning"
	"github.com/edouardpagnier/greenhouse/internal/paths"
	"github.com/edouardpagnier/greenhouse/internal/remind"
	"github.com/edouardpagnier/greenhouse/internal/session"
	"github.com/edouardpagnier/greenhouse/internal/store"
	"github.com/edouardpagnier/greenhouse/internal/term"
	"github.com/edouardpagnier/greenhouse/internal/topicfiles"
	"github.com/edouardpagnier/greenhouse/internal/transcribe"
	"github.com/edouardpagnier/greenhouse/internal/update"
)

// scrollbackBytes is the output kept per terminal to redraw it.
const scrollbackBytes = 2 << 20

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
	useEnglish()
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

	var (
		shell    *Shell
		sessions *session.Service
	)
	name := func(ctx context.Context) string { return userName(g.Prefs(ctx)) }
	brief := &briefing.Service{Store: st, Enabled: func(ctx context.Context) bool { return g.Prefs(ctx).Briefing }, Name: name, Log: logger}
	claudeDir := claude.ConfigDir(os.Environ())
	home, _ := os.UserHomeDir()
	talk := &conversation.Service{
		Session: func(ctx context.Context, sessionID string) (string, error) {
			ss, err := st.Session(ctx, sessionID)
			if errors.Is(err, store.ErrNoSession) {
				return "", nil
			}
			return ss.ClaudeSessionID, err
		},
		File: func(id string) string { return claude.TranscriptFile(claudeDir, id) },
		Home: home,
		Open: openFile,
	}
	kept := &topicfiles.Service{Store: st, Dir: p.FilesDir, Scratch: p.ScratchDir, Trash: trashFile, Clock: clock.Real{}, Open: openFile, Log: logger,
		Changed: func(topicID string) {
			if shell != nil {
				shell.app.Event.Emit(EventFilesChanged, topicID)
			}
		},
	}
	talk.Made = func(sessionID string, made []conversation.Made) {
		go func() { // it must not wait
			if ss, err := st.Session(context.Background(), sessionID); err == nil {
				kept.Made(ss.TopicID, made)
			}
		}()
	}
	minutesTools := &minutes.Tools{Store: st, Changed: func(meetingID string) {
		if shell != nil {
			shell.app.Event.Emit(EventMinutesEdited, meetingID)
		}
	}}
	talk.Describe = func(ctx context.Context, topicID string, p domain.Permission) (conversation.Ask, bool) {
		return describeMinutes(ctx, minutesTools, topicID, p)
	}
	// The gardener's tool calls come with its own id; a topic's, with the topic's.
	gardenerID := domain.NewID()
	var gard *gardener.Service
	toolsFor := toolRouter(func(ctx context.Context, topicID, name string, args json.RawMessage) (string, error) {
		if topicID == gardenerID {
			return gard.Call(ctx, name, args)
		}
		return minutesTools.Call(ctx, topicID, name, args)
	})
	// A session is reached only through its topic's token.
	ours := func(topicID, sessionID string) bool { return sessions != nil && sessions.TopicOf(sessionID) == topicID }
	hookServer, err := hooks.Listen(func(ctx context.Context, topicID, sessionID string, in domain.ClaudeInput, h domain.Helpers) {
		if !ours(topicID, sessionID) {
			return
		}
		if in == domain.InputPrompt || in == domain.InputSessionStart {
			talk.Quiet(sessionID)
		}
		if in == domain.InputStop {
			// What Claude made is kept even when nobody looks at the topic.
			go func() { _ = talk.Refresh(context.WithoutCancel(ctx), sessionID) }()
		}
		sessions.HookEvent(ctx, topicID, sessionID, in, h)
	}, func(topicID, sessionID string, t domain.LiveText) {
		if ours(topicID, sessionID) {
			talk.Writing(sessionID, t)
		}
	}, func(ctx context.Context, topicID, sessionID string, p domain.Permission, asked func()) string {
		if !ours(topicID, sessionID) {
			return ""
		}
		return talk.Ask(ctx, topicID, sessionID, p, asked)
	}, toolsFor, brief, logger)
	if err != nil {
		return err
	}
	defer hookServer.Close()
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("locate the greenhouse binary: %w", err)
	}
	injector := &hooks.Injector{Dir: p.RunDir(), Executable: exe, Env: hookServer.Env, Pages: briefing.Pages}

	terms := term.NewManager(scrollbackBytes, term.Callbacks{
		Output: func(key string, offset int64, data []byte) {
			if shell != nil {
				shell.app.Event.Emit(EventTermData, TermData{SessionID: key, Offset: offset, Data: data})
			}
		},
		Exit: func(key string, code int) {
			sessions.Exited(ctx, key)
			talk.Quiet(key)
			go func() { _ = talk.Refresh(ctx, key) }()
			if shell != nil {
				shell.app.Event.Emit(EventTermExit, TermExit{SessionID: key, Code: code})
			}
		},
	}, logger)
	launcher := claude.NewLauncher()
	launcher.Binary = func() string { return g.Prefs(ctx).ClaudeBinary }
	if launcher.PluginDir, err = claude.WriteLook(p.RunDir()); err != nil {
		logger.Warn("write the theme of the sessions", "err", err)
		launcher.PluginDir = ""
	}
	sessions = session.New(session.Config{
		Garden:    g,
		Terminals: terms,
		Launcher:  launcher,
		Hooks:     injector,
		SystemPrompt: func(ctx context.Context) string {
			if g.Prefs(ctx).Manager {
				return claude.Manager + "\n\n" + claude.Display
			}
			return claude.Display
		},
		HelpersChanged: pub.TopicsChanged,
		Transcript:     func(id string) claude.Transcript { return claude.FindTranscript(claudeDir, id) },
		Log:            logger,
	})

	recorder := &meeting.Recorder{
		Garden: g, Store: st, Paths: p, Clock: clock.Real{}, Audio: capture.Audio{}, Log: logger,
		Changed: func() {
			if shell != nil {
				shell.RecordingChanged()
			}
		},
	}

	// The speech recognition programs are next to this one.
	models := &transcribe.Models{Dir: p.ModelsDir(), List: []transcribe.Model{transcribe.VoiceModel, transcribe.WhisperModel}}
	transcriber := transcribe.New(st, p, map[string]transcribe.Engine{
		transcribe.Whisper: &transcribe.WhisperEngine{Dir: filepath.Dir(exe), Models: models},
		transcribe.System:  &transcribe.SystemEngine{Dir: filepath.Dir(exe)},
	}, models, logger)
	transcriber.Changed = func() {
		if shell != nil {
			shell.app.Event.Emit(EventTranscription, toTranscriptionState(transcriber.State()))
		}
	}

	writer := minutes.New(st, &minutes.Claude{Launcher: launcher, Dir: p.RunDir(), Name: name}, logger)
	writer.Changed = func() {
		if shell != nil {
			shell.app.Event.Emit(EventMinutes, MinutesState(writer.State()))
			shell.TopicsChanged() // new minutes make a bud
		}
	}
	transcriber.Transcribed = func(meetingID string) {
		if !g.Prefs(ctx).Minutes {
			return
		}
		if err := writer.Queue(ctx, meetingID); err != nil {
			logger.Error("queue the minutes", "err", err)
		}
	}

	recorder.Recorded = func(m domain.Meeting, language string) {
		if err := transcriber.Queue(ctx, m, language); err != nil {
			logger.Error("queue the transcription", "err", err)
		}
	}
	working, stopWorking := context.WithCancel(ctx)
	var background sync.WaitGroup

	var updating atomic.Bool // quits without asking, to restart on the new version
	upd := newUpdater(&updater{
		checker: update.New(runtime.GOARCH), paths: p, store: st, prefs: g.Prefs, clock: clock.Real{}, log: logger,
		emit: func(s UpdateStatus) {
			if shell != nil {
				shell.app.Event.Emit(EventUpdate, s)
			}
		},
		restart: func(path string) {
			if err := relaunch(path); err != nil {
				logger.Warn("relaunch after update", "err", err)
			}
			updating.Store(true)
			application.InvokeAsync(func() { shell.app.Quit() })
		},
	})
	updates := &UpdateService{updater: upd}
	topics := &TopicService{garden: g, sessions: sessions, recorder: recorder, transcriber: transcriber, minutes: writer, talk: talk}
	gard = &gardener.Service{
		Garden: g, Store: st, Minutes: minutesTools, Launcher: launcher, Dir: p.RunDir(), Env: hookServer.Env, ID: gardenerID, Clock: clock.Real{}, Name: name,
		MCPConfig: func() (string, error) { return injector.Tools(gardenerID) },
		Harvest: func(ctx context.Context, id string) error {
			_, err := topics.Harvest(ctx, id)
			return err
		},
		Open: func(id string) {
			if shell != nil {
				shell.OpenTopic(id)
			}
		},
		Say: func(id, message string) {
			if shell != nil {
				shell.OpenTopic(id)
				shell.app.Event.Emit(EventGardenerSay, GardenerSay{TopicID: id, Message: message})
			}
		},
	}
	meetings := &MeetingService{garden: g, recorder: recorder, transcriber: transcriber, minutes: writer, pub: pub}
	terminals := &TerminalService{garden: g, sessions: sessions, talk: talk, transcript: func(id string) claude.Transcript { return claude.FindTranscript(claudeDir, id) }}
	start := &MorningService{topics: topics, morning: &morning.Service{
		Writer: &morning.Claude{Launcher: launcher, Dir: p.RunDir()}, Settings: st, Clock: clock.Real{},
	}}
	dictation := &DictationService{dictation: &meeting.Dictation{Audio: capture.Audio{}}, transcriber: transcriber}
	appSvc := &AppService{}
	settings := &SettingsService{garden: g, log: logger}

	watchLaunch()
	app := application.New(application.Options{
		Name:        "Greenhouse",
		Description: "A menu bar greenhouse where your topics grow, with Claude Code built in",
		Logger:      wailsLogger,
		Services: []application.Service{
			application.NewService(topics),
			application.NewService(terminals),
			application.NewService(appSvc),
			application.NewService(settings),
			application.NewService(&GreenhouseService{garden: g, sessions: sessions, recorder: recorder, transcriber: transcriber, minutes: writer}),
			application.NewService(meetings),
			application.NewService(&SearchService{store: st}),
			application.NewService(&MinutesService{store: st, writer: writer, pub: pub}),
			application.NewService(dictation),
			application.NewService(updates),
			application.NewService(&GardenerService{gardener: gard}),
			application.NewService(&FilesService{files: kept}),
			application.NewService(start),
			application.NewService(&TranscriptService{recorder: recorder, transcriber: transcriber}),
		},
		Assets: application.AssetOptions{Handler: application.AssetFileServerFS(assets)},
		Mac: application.MacOptions{
			// The app starts with its main window, so in the Dock; it leaves it
			// when that window closes (see setDockIcon). Keep the default
			// (false) for ApplicationShouldTerminateAfterLastWindowClosed,
			// otherwise hiding the last window would quit the app.
			ActivationPolicy: application.ActivationPolicyRegular,
		},
		// Save the recording, then hang up every Claude Code session on quit; conversations are
		// stored by Claude Code and resume on the next open.
		OnShutdown: func() {
			recorder.Close()
			stopWorking() // goes on with the next launch
			background.Wait()
			terms.StopAll(2 * time.Second)
		},
		ShouldQuit: func() bool {
			return updating.Load() || confirmQuit(terms.RunningCount(), recorder.State().Recording)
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

	// From here on this is the only instance (a second one exits in
	// application.New): what a previous run left can be cleared.
	if err := injector.Clean(); err != nil {
		logger.Warn("remove old settings files", "err", err)
	}
	if err := g.ResetClaudeStates(ctx); err != nil {
		return fmt.Errorf("reset claude states: %w", err)
	}

	if err := recorder.Recover(ctx); err != nil {
		logger.Error("recover meetings", "err", err)
	}
	if err := transcriber.Clean(ctx); err != nil {
		logger.Warn("remove audio left behind", "err", err)
	}

	shell = newShell(app, g, sessions, recorder, logger)
	pub.shell = shell
	topics.shell = shell
	appSvc.shell = shell
	settings.shell = shell
	updates.shell = shell
	shell.updates = upd

	background.Go(func() { transcriber.Run(working) })
	background.Go(func() { writer.Run(working) })

	reminders := &remind.Scheduler{Garden: g, Notifier: shell.notifier, Foreground: sessions.Foreground, Log: logger}
	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		go shell.start()
		go shell.notifier.start(app.Context())
		go reminders.Run(app.Context())
		go upd.run(app.Context())
		go func() {
			if err := shell.gardener.setShortcut(g.Prefs(ctx).Shortcut); err != nil {
				logger.Warn("gardener shortcut is off", "err", err)
			}
		}()
	})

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
