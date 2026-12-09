# Greenhouse roadmap

The plan for the MVP, what is done, what remains, and the decisions taken on
the way. Updated at the end of each step, in the same commit.

The MVP is built in seven steps. Each step ends with a stop: what works, how
to test it, what remains, and a go from the maintainer before the next one.

| Step | Scope | Status |
|---|---|---|
| 1 | Skeleton: Wails v3 + Svelte, menu bar icon, windows, SQLite + migrations, topic CRUD, herbarium | **Done** |
| 2 | Terminal: one PTY per topic + xterm.js, scratch vs chosen folder, `--session-id` / `--resume`, scrollback, resize | **Done** |
| 3 | Hooks: local server + token, generated `--settings` file, state machine, buds in the UI | Next |
| 4 | Plants: parameterised SVG (size, vigor, seed, bud, dormant), list and greenhouse views, demo page | To do |
| 5 | Reminders: scheduler, wilting and due-date rules, grouped notifications, snooze, focus mode, quiet hours | To do |
| 6 | Quick plant (global shortcut) and settings screen | To do |
| 7 | Packaging: `.app`, signing and notarization notes | To do |

Out of scope for the MVP (keep the architecture open to them): Windows, sync,
custom chat UI (Agent SDK), Jira integration, morning review, cuttings
(deriving a topic from another).

## Concept recap

Each topic is a plant with its own Claude Code session.

- **Size = age**, from `created_at`: seed/sprout (< 1 day), young plant
  (< 1 week), plant (< 1 month), shrub (< 3 months), small tree (beyond).
  Thresholds must be easy to tune.
- **Vigor = recent attention**: time since `last_user_activity_at` relative to
  the horizon's delay. Continuous scale from upright and green to pale, then
  drooping, then dropping leaves. Floor at **0.15**: a plant never dies.
  Dormant (snoozed) topics do not lose vigor.
- Size and vigor are computed by pure, tested functions, never stored.
- UI vocabulary: Plant, Water/Tend, Bud, Wilting, Dormant, Harvest, Herbarium.
- Tone: never guilt-inducing. No alarming red, no dead plant.

## Step 1: skeleton (done)

What exists:

- Menu bar icon (template leaf drawn in Go, bud variant ready) with an
  attached compact window; main window hidden on close; no Dock icon.
- SQLite (`modernc.org/sqlite`, WAL, one connection) with embedded,
  versioned migrations. Tables `topics`, `events`, `settings`.
- `garden` package: plant, update, tend, snooze, harvest, replant, purge. A
  folder change resets the Claude session. Purge only ever deletes the
  topic's own scratch folder, never a chosen folder.
- UI: list grouped by horizon and sorted by urgency, topic panel (title,
  horizon, due date, folder, notes, snooze, harvest), herbarium (replant,
  purge with confirmation).

Left for later steps:

- `Sprout.svelte` is a placeholder plant (step 4).
- Urgency does not include wilting yet (step 4/5).
- `Shell.SetBud` exists but is not wired (step 3).
- The bundle is named `greenhouse.app` in lowercase (step 7).

## Step 2: terminal (done)

What exists:

- `internal/term`: PTY manager (creack/pty), ~2 MB ring buffer per terminal,
  output addressed by absolute offset, resize (SIGWINCH), exit detection,
  restart, stop = SIGHUP to the process group then SIGKILL after a grace
  period.
- `internal/claude`: builds the command line. First start
  `claude --session-id <uuid>`, later `claude --resume <uuid>`, always in the
  topic's folder. Resume is chosen only if
  `<claude config>/projects/*/<uuid>.jsonl` exists, because Claude Code writes
  the transcript only once the conversation starts.
- `internal/session`: starts or resumes a topic's session, serialises opens,
  typing tends the topic (debounced, 30 s).
- UI: one xterm.js instance per topic kept alive across topic switches,
  rebuilt from the backend snapshot after a reload; input serialised in
  order; Cmd+C/V through the native clipboard; Shift+Enter sends a newline
  (`ESC CR`); WebGL renderer with fallback to DOM; light/dark themes.
- Changing a topic's folder drops the old terminal and, if Claude was
  running, starts the new session in the new folder.
- Quitting the app hangs up every session.

Left to check visually: WebGL rendering quality in WKWebView.

## Step 3: hooks (next)

Plan:

1. Local HTTP server in the app: listens on `127.0.0.1:0`, only `POST /hook`,
   32-byte random token generated at each start (header
   `X-Greenhouse-Token`, constant-time comparison), `Host` header check, body
   limited to 64 KB.
2. Subcommand `greenhouse hook` (dispatched in `main.go` **before**
   `desktop.Run`, because Wails takes the single-instance lock inside
   `application.New`): reads the hook JSON on stdin and posts it with the
   token and `GREENHOUSE_TOPIC_ID`. 2 s timeout, writes nothing to stdout,
   always exits 0.
3. Per-session settings file passed with `--settings` (must be passed on
   every launch, it is not remembered by `--resume`). The file holds no
   secret (mode 0600 in `run/`, mode 0700); port and token come from the
   environment (`GREENHOUSE_PORT`, `GREENHOUSE_TOKEN`). Plug it in through the
   `session.Hooks` interface, which already exists.
4. State machine (pure, tested with the fake clock), every transition logged
   in `events` without prompt contents:

   | Input | New state |
   |---|---|
   | `SessionStart` | `idle` |
   | `UserPromptSubmit` | `running` |
   | `Stop` | `done_unread`, or `idle` if the topic is in the foreground |
   | `Notification` `permission_prompt` / `elicitation_dialog` | `waiting_input` |
   | `Notification` `idle_prompt` | unchanged |
   | typing while `waiting_input` | `running` |
   | focusing a `done_unread` topic | `idle` |
   | `SessionEnd` or process exit | `none` |

5. UI: bud on the topic, bud indicator on the menu bar icon, urgency sort
   `waiting_input` > `done_unread` > overdue > wilting > rest.

To verify with a real Claude Code run: hooks from `--settings` add to the
user's own hooks instead of replacing them (check with `/hooks`).

## Step 4: plants

- SVG component parameterised by size and vigor, per-topic variation from a
  seed derived from the id (leaf shape, hue), bud, dormant (cool tint).
- Pure geometry in `geometry.ts`, tested with vitest; Go `plant` package for
  size/vigor computations, tested with the fake clock.
- List view and greenhouse view (grid). Internal demo page showing the full
  size × vigor grid to tune the rendering.

## Step 5: reminders

- Scheduler ticking every minute (injectable clock).
- Bud notifications only for `waiting_input`, or `done_unread` unseen for
  more than N minutes (configurable). Clicking opens the topic.
- Wilting delays by horizon: today 2 h, week 1 day, month 3 days, someday
  2 weeks (configurable). Visual first; a notification only for `today`
  topics or when the due date is past or near.
- Grouping ("3 plants need you"), snooze from the notification and the plant
  (30 min / 1 h / tomorrow morning / date), focus mode (wilting reminders
  muted while a topic is in the foreground), quiet hours, never notify twice
  for the same unchanged state (`last_notified_key`).
- Wails notifications service (`pkg/services/notifications`) needs a bundle
  id: test with the packaged `.app`.

## Step 6: quick plant and settings

- Global shortcut (default ⌥⌘Space, configurable) via
  `app.GlobalShortcut.Register`: small field, Enter plants a `today` topic in
  under 3 seconds.
- Settings screen: shortcut, delays, quiet hours, claude binary override.

## Step 7: packaging

- `wails3 package`, proper bundle name, notes on signing and notarization
  (needed for reliable notifications).

## Decisions

- **Terminal transport**: output goes through Wails events (base64 chunks
  with absolute offsets), input through binding calls. No extra socket.
- **Launching claude**: `PATH` and the `claude` path are resolved once from
  the user's login shell (`$SHELL -l -i -c`, with markers and a 10 s
  timeout), then `claude` is executed directly. Inherited variables of a
  parent terminal or parent Claude Code session (`CLAUDECODE`,
  `CLAUDE_CODE_SESSION_*`, `TERM_PROGRAM`…) are dropped.
- **Option key** is not Meta in the terminal, so that `| [ ] { } ~` can be
  typed on French and other layouts.
- **Sessions start on demand** (button), not when a topic is selected, to
  avoid one process per clicked topic.
- **Scratch folders** (`~/Library/Application Support/Greenhouse/scratch/<id>/`)
  are trusted once by the user in Claude Code's own dialog. Greenhouse never
  writes to Claude Code's global configuration to skip it.
- **Accepted risk**: the hook token is visible in the environment of the
  session's processes, i.e. to processes of the same user. It only protects
  the local endpoint from other local origins (browsers, other users).
- Never pass `--bare` or `--safe-mode` (they disable hooks).

## Security requirements

- No service outside `127.0.0.1`; hooks endpoint protected by a random token
  generated at start.
- No telemetry. No secrets or prompt contents in logs or in `events`.
- Never modify `~/.claude/settings.json`; hooks are injected per session.
- Data files: database 0600, directories 0700.

## Working on a new machine

- Go 1.26+, Node 20+, Claude Code installed.
- `go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0` and put
  `$(go env GOPATH)/bin` on `PATH`.
- `cd frontend && npm install`. npm 10.9 may crash on vitest's optional
  peers ("reading 'edgesOut'") when the lockfile has to be re-resolved; use
  `npx -y npm@11 install` in that case.
- Commits use the GitHub noreply address of the maintainer:
  `git config user.email "1946370+edouardpagnier@users.noreply.github.com"`.
- Develop with a separate data directory:
  `GREENHOUSE_DATA_DIR=/tmp/gh-dev wails3 dev`.
- `ld: warning ... built for newer macOS version` during Go builds is
  harmless.
