# Greenhouse roadmap

The plan, what is done, what remains, and the decisions taken on
the way. Updated at the end of each step, in the same commit.

Steps 1 to 7 are the MVP. Each step ends with a stop: what works, how
to test it, what remains, and a go from the maintainer before the next one.

| Step | Scope | Status |
|---|---|---|
| 1 | Skeleton: Wails v3 + Svelte, menu bar icon, windows, SQLite + migrations, topic CRUD, herbarium | **Done** |
| 2 | Terminal: one PTY per topic + xterm.js, scratch vs chosen folder, `--session-id` / `--resume`, scrollback, resize | **Done** |
| 3 | Hooks: local server + token, generated `--settings` file, state machine, buds in the UI | **Done** |
| 4 | Plants: parameterised SVG (size, vigor, seed, bud, snoozed), list and greenhouse views, demo page | **Done** |
| 5 | Reminders: scheduler, wilting and due-date rules, grouped notifications, snooze, focus mode, quiet hours | **Done** |
| 6 | Quick plant (global shortcut) and settings screen | **Done** |
| 7 | Packaging: `.app`, signing and notarization notes | **Done** |
| 8 | Daily use: open at login, confirmation before quitting, interrupted sessions, CI | **Done** |
| 9 | Several greenhouses | **Done** |
| 10 | Meetings: recording | **Done** |
| 11 | Meetings: local transcription | **Done** |
| 12 | Meetings: minutes by Claude | **Done** |
| 13 | Search in topics, notes, transcripts and minutes | **Done** |
| 14 | Claude knows its topic: title, due date, notes, minutes | **Done** |
| 15 | Meetings: telling voices apart | Set aside: the minutes do well without it |
| 16 | Morning review | **Done**, before step 15 |
| 17 | New look and layout | **Done** |
| 18 | Claude looks after the topic | **Done** |
| 19 | The session as a conversation | **Done**, with push to talk, documents, images and permission buttons |
| 20 | Greenhouse of a topic: the coloured dot, clickable, instead of the list | **Done** |
| 21 | Files of a topic: kept from every session, in a tab of the topic | **Done** |
| 22 | Start of the day: what changed overnight, and the topic to tackle now | **Done** |
| 23 | Claude changes the minutes of a meeting, from the topic's session | **Done** |
| 24 | Several Claude sessions at once in a topic, in tabs | **Done** |
| 25 | The gardener: a general agent called from anywhere by voice, instead of quick plant | **Done** |
| 26 | Updates: check the GitHub releases, download and install a new version | **Done** |
| 27 | Cuttings: small tasks inside a topic, which make it as urgent as the most urgent one | **Done** |

What real meetings show to be wrong comes before new steps.

Set aside: telling voices apart (step 15), Developer ID certificate
and distribution. Not planned, but keep the architecture open to them: Windows,
sync, custom chat UI (Agent SDK), Jira integration.

## Concept recap

Each topic is a plant with its own Claude Code session.

- **Size = age**, from `created_at`: seed/sprout (< 1 day), young plant
  (< 1 week), plant (< 1 month), shrub (< 3 months), small tree (beyond).
  Thresholds must be easy to tune.
- **Vigor = recent attention**: time since `last_user_activity_at` relative to
  the horizon's delay. Continuous scale from upright and green to pale, then
  drooping, then dropping leaves. Floor at **0.15**: a plant never dies.
  Topics planned for a later day do not lose vigor.
- Size and vigor are computed by pure, tested functions, never stored.
- UI vocabulary: Plant, Water/Tend, Bud, Wilting, Next, Harvest, Herbarium.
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
  `<claude config>/projects/*/<uuid>.jsonl` holds a message. A session closed
  before the first prompt may leave a file with only a title: Claude Code then
  refuses both `--resume` and `--session-id`, so the topic gets a new id.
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

## Step 3: hooks (done)

What exists:

- `internal/hooks`, server: `127.0.0.1` on a free port, only `POST /hook`,
  32-byte random token generated at each start (header `X-Greenhouse-Token`,
  constant-time comparison), `Host` header check, body limited to 64 KB.
- `internal/hooks`, relay: `greenhouse hook`, dispatched in `main.go` before
  `desktop.Run`. 2 s for everything, always exits 0. It
  forwards only the event name, the `SessionStart` source and the
  notification type: prompts and answers never leave it. Since step 14 it prints
  the briefing of the topic.
- One `--settings` file per topic in `run/` (0600, no secret), rewritten at
  every launch and cleaned at startup. Port and token come from the
  environment.
- State machine in `domain.NextClaudeState` (pure). Every transition is
  logged in `events` as `claude_state`, with the input that caused it:

   | Input | New state |
   |---|---|
   | `SessionStart` | `idle` (unchanged after a compaction, which happens mid-turn) |
   | `UserPromptSubmit` | `running` |
   | `Stop`, `StopFailure` (API error) | `done_unread`, or `idle` if the topic is in the foreground |
   | `Notification` `permission_prompt` / `elicitation_dialog` / `elicitation_url_dialog` | `waiting_input` |
   | `Notification` `idle_prompt` | unchanged (not subscribed) |
   | typing while `waiting_input` | `running` |
   | typing while `running`, then Claude at rest | `idle` |
   | focusing a `done_unread` topic | `idle` |
   | `SessionEnd` or process exit | `none` |

- Foreground = the main window has the focus and displays the topic.
- Typing excludes what xterm.js sends by itself (focus and mouse reports,
  replies to queries): selecting a topic is not an answer.
- States left by a crash are reset at startup; events of a session that
  ended are ignored.
- UI: bud on the topic and on the menu bar icon, urgency sort
  `waiting_input` > `done_unread` > overdue > due today > wilting > rest.

Checked with real Claude Code sessions: hooks from `--settings` add to those
of a project's settings; permission prompts and Claude's own questions
(`AskUserQuestion`) both lead to `waiting_input`, about 6 s after they appear
(Claude Code's own delay).

Known limits:

- Claude Code runs no `Stop` hook when the user interrupts it or refuses a
  permission with Esc (handled in step 8).
- `disableAllHooks` or a managed `allowManagedHooksOnly` in the user's Claude
  Code settings means no buds.

## Step 4: plants (done)

What exists:

- `internal/plant` (pure, tested with the fake clock): size from the age,
  vigor from the time left aside relative to the wilting delay (the topic's
  own, or today 2 h, week 1 day, month 3 days, someday 2 weeks). Full vigor
  up to a quarter of the delay, 0.5 at the delay (wilting starts), floor of
  0.15 at three times the delay. Thresholds are tables at the top of the file.
- `geometry.ts` (pure, tested with vitest): stems, leaves, fallen leaves and
  bud from the topic's id, size and vigor. The id sets the leaf shape (4), the
  hue and the posture. A plant pales first, then droops, then drops a few
  leaves, never more than half.
- `Plant.svelte`: potted (greenhouse, topic panel) or as a small icon (lists),
  where the bud is a plain dot.
- Greenhouse view: one shelf per horizon, shown when no topic is open; the
  *Greenhouse* tab goes back to it.
- Wilting joins the urgency sort, after topics due today. The UI refreshes
  every minute, since plants change with time alone.
- Demo page with the full size × vigor grid and both views, left out of
  production builds: run `wails3 dev` and open
  `http://127.0.0.1:9245/#/demo` in a browser.

## Step 5: reminders (done)

What exists:

- `internal/remind`, rules (pure, tested with the fake clock):

   | Situation | Reminder |
   |---|---|
   | Claude is waiting for an answer | at the next check |
   | Claude finished, unseen for 10 min | yes |
   | wilting, horizon `today` | yes |
   | wilting, due within two days, today or overdue | yes, and again when the due date moves to the next of these |
   | any other wilting topic | none, it only shows on the plant |
   | snoozed topic, or topic in the foreground | none |
   | wilting while a topic is in the foreground (focus mode) | postponed |
   | quiet hours (22:00 to 08:00) | postponed |

- `internal/remind`, scheduler: checks every minute and sends at most one
  notification, grouped when several topics are concerned ("3 plants need
  you"). `last_notified_key` identifies the state that was notified: the same
  state is never notified twice, except after a snooze ends. What could not
  be shown is not marked as sent.
- Native notifications (`internal/desktop/notifier.go`): a click opens the
  topic, buttons snooze it (30 min, 1 hour, tomorrow 9:00). Opening a topic
  withdraws its notification.
- *Pick a date…* next to the snooze buttons of the topic panel.
- `internal/prefs`: delays, quiet hours and an on/off switch, stored as JSON
  under `prefs` in `settings`.
- Component test of the topic panel (jsdom, development only): type checks do
  not catch a component that fails when it opens.

Notifications need an app bundle: use `wails3 package` or `wails3 dev`. The
bare binary runs without them. With the ad-hoc signature, macOS accepts and
files them; a macOS Focus mode hides the banners as for any app.

## Step 6: quick plant and settings (done)

What exists:

- Quick plant window (`internal/desktop/quick.go`): a global shortcut opens a
  small field over any app, Enter plants a `today` topic. It is a
  non-activating panel, so the user goes back to what they were doing. Also in
  the menu bar icon's menu.
- Settings screen, saved at each change: shortcut (recorded from the
  keyboard, or off), reminders, quiet hours, wilting delays, claude program.
  It tells when macOS blocks notifications or the shortcut is taken.
- `prefs.Validate` refuses unusable values; `prefs.Sanitized` repairs stored
  ones. Preferences added later get their default.
- Component tests that open the main and quick windows with a fake backend.

## Step 7: packaging (done)

What exists:

- `wails3 package` builds `bin/Greenhouse.app` (ad-hoc signed), with its own
  icon.
- Greenhouse is in the Dock and the app switcher only while the main window
  is open, with its own menus. Closing the window leaves the menu bar icon.
- `wails3 task darwin:package:dmg` makes the disk image;
  `wails3 task darwin:release` makes a universal one, signed and notarized.
- [RELEASING.md](RELEASING.md): signing and notarization.

Not tried yet: `darwin:release` up to the end, which needs a Developer ID
certificate.

## Step 8: daily use (done)

What exists:

- *Open at login* in the settings, off by default. The system keeps the
  choice (`SMAppService`). Opened that way, Greenhouse stays in the menu bar.
- Confirmation before quitting while a Claude session is open.
- A topic no longer stays "Claude is working" after Esc or a refused
  permission. No hook tells, and the transcript not always, but the terminal
  title does: it starts with `✳` when Claude is at rest. It is read 2 s after
  the last key typed while Claude works (`claude.AtRest`).
- Voice dictation (`/voice`) in the sessions. macOS attributes the microphone
  to Greenhouse, which must declare it (`NSMicrophoneUsageDescription`) or is
  refused without a question. Once granted, any program run in a session can
  use the microphone, as in a terminal app.
- Tests on GitHub Actions, for pull requests and `main`.

Known limit: without the title (`CLAUDE_CODE_DISABLE_TERMINAL_TITLE`, or if a
later Claude Code changes its mark), an interrupted topic stays `running`
until the next prompt, as before.

## Step 9: several greenhouses (done)

What exists:

- Table `greenhouses` (name, colour, position, schedule) and
  `topics.greenhouse_id`. The migration puts existing topics in a first
  greenhouse. The foreign key prevents deleting one that still has topics.
- `garden/greenhouses.go`: add, edit, sort, remove. Removing moves every
  topic, harvested ones included, to another greenhouse, in one transaction;
  or, if the user chooses so, deletes them with their scratch folders, never
  the folders they chose. One greenhouse always remains.
- Switcher in the main and menu bar windows: one greenhouse, or all, where a
  dot gives each topic's greenhouse. It also filters the herbarium, and marks
  the greenhouses where Claude has something for the user.
- New topics go to the greenhouse on screen. Otherwise, as in quick plant, to
  the last one chosen, changed with the up and down arrows.
- Opening a topic of another greenhouse (from a reminder) switches to it.
- Reminders: the app's settings, or the greenhouse's own days and quiet hours
  (`domain.Schedule`). The switch of the app settings turns everything off.
  What falls outside the schedule is postponed, as with quiet hours.

The menu bar icon shows buds of every greenhouse, whatever the schedule.

## Steps 10 to 12: meetings

A meeting always belongs to a topic, and a topic can have several. A
*Meetings* section in the topic panel lists them (date, length, state) and
opens the minutes and the transcript. Recording without choosing a topic
plants one. Mostly calls, in French or English; meetings in a room work
too, without telling the voices apart.

### Step 10: recording (done)

Settled by a prototype on macOS 27: an ad-hoc signed build gets the microphone
and system audio, but loses both at each update. With a self-signed
certificate (`build/darwin/local-signing.sh`) it keeps them.

What exists:

- `internal/capture`: Core Audio, the only native part. The microphone, and a
  process tap for the system audio (macOS 14.2 or later, no screen recording
  permission). The real-time thread only fills a ring buffer.
- `internal/meeting`: one recording at a time, in two files, `me.wav` and
  `others.wav` (16 kHz, mono, about 2 MB a minute each), under
  `meetings/<topic>/<meeting>/`. A room is recorded with the microphone only.
- When the device changes (headphones plugged in), recording goes on with the
  new one. Silence fills the gap, so the tracks stay aligned.
- After a crash the next launch repairs the files: at most the last moments
  are lost. A disk error stops the recording, keeps the rest and notifies.
- Elapsed time next to the menu bar icon, levels and Stop button in both
  windows. Never starts by itself; reminds that everyone must agree.
- Warnings when the microphone gives no signal, or when nothing was heard from
  the Mac after 20 s: macOS may refuse without an error.
- Recording from the menu bar window plants a topic. Deleting a topic deletes
  its recordings. A topic being recorded cannot be harvested.

Audio is not encrypted beyond what FileVault does, and is kept until deleted;
step 11 deletes it once transcribed.

### Step 11: transcription (done)

Engines compared on two one-minute recordings, French and English:

- **Whisper large-v3-turbo** (whisper.cpp, quantized, 574 MB): the best in
  English, detects the language. 30 minutes of audio in 2 min 20 on an M2 Pro,
  with 1.3 GB of memory.
- **SpeechAnalyzer** (macOS 26): as good in French, weaker in English. Same
  audio in 23 s. The language must be chosen.
- **Parakeet v3** (sherpa-onnx) was dropped: it switched to English in the
  middle of French sentences.

The settings hold the language used by default and the engine of each language:
at first macOS for French, Whisper for English and to detect the language.

What exists:

- Stopping a recording transcribes it, in the default language or in the one
  chosen with the arrow next to *Stop*. No other step, and no access to the
  audio files from the app. A button only remains to try again after a failure.
- `internal/transcribe`: one meeting at a time, in the background. The queue is
  in the database: it goes on after a restart or a crash. Engines are
  separate programs next to the app, built by `build/darwin/helpers.sh` from a
  pinned revision of whisper.cpp and from `build/darwin/speech`.
- The Whisper model is downloaded on request from a fixed revision, and its
  checksum verified. This is the only network request Greenhouse makes itself;
  macOS fetches its own model.
- `echo.go`: without headphones the microphone also hears the others. What the
  other track explains is removed. Both talking at once remains imperfect.
- Whisper invents text in silence: a voice detection model prevents it. An
  example sentence makes it punctuate French.
- Timestamped paragraphs, *You* and *Others* (or *Room*), editable, copied in
  one click. Kept in the database.
- Audio is deleted once the transcript is saved. A setting, off by default, keeps
  it (added to try step 15); turning it off deletes what was kept. Audio is also kept when the
  transcription fails, is cancelled or finds nothing. A meeting transcribed in
  the wrong language cannot be transcribed again.

### Step 12: minutes (done)

- Once a meeting is transcribed, Claude writes its minutes in the background. A
  setting turns this off; each meeting then has a button. First planned on a
  click only, made automatic at the user's request.
- **Trade-off**: each transcript is sent to Anthropic without another click,
  with the user's own Claude Code account. The settings say so.
- `internal/minutes`: one meeting at a time, apart from the topic's own
  conversation. The queue is in the database and goes on after a restart. A
  failure is shown and waits for the user, who can try again.
- A transcript is untrusted text. `claude --print` runs in an empty folder with
  no tools (`--tools ""`), without the user's hooks, MCP servers, skills or
  CLAUDE.md (`--safe-mode`), and saves no conversation. The transcript goes
  through standard input: arguments are visible to other processes.
- Summary, decisions, actions with their owner and due date, in the language of
  the meeting. A JSON schema gives the structure. Editable, copied as Markdown.
- A bud until they are opened. An action can be planted as a topic.

## Steps 13 to 17

### Step 13: search (done)

- *Search* at the bottom of the list, ⌘F, or the menu of the menu bar icon. One
  field for titles, notes, transcripts and minutes, in every greenhouse and in
  the herbarium. Enter opens the first result, arrows go through them.
- A result opens the right place: notes, minutes, or the paragraph of the
  transcript. Coming back to the search shows the same results.
- `internal/search`: every word of the query must start a word of the text or of
  the topic's title. Case and accents do not matter.
- No index: the texts are read each time, so what is deleted is gone. 500
  one-hour meetings take about 0.25 s. Queries are neither stored nor logged.
- Harvested topics can now be opened, from the search or the herbarium, to read
  their notes and meetings.

### Step 14: Claude knows its topic (done)

- `internal/briefing`: title, due date, notes and minutes, latest meeting first.
  Never the transcripts. A setting turns it off.
- Given by the `SessionStart` hook: when a session starts, is resumed, cleared or
  compacted. Nothing is written in the topic's folder, nor in a system prompt,
  which Claude Code would not refresh on resume.
- While a session is open, `UserPromptSubmit` gives what changed since: new
  minutes, edited notes, something deleted. Nothing when nothing changed.
- Claude Code keeps 10,000 characters per hook. Three hooks share the briefing,
  about 15 to 20 meetings; Claude is told how many older ones are missing.
- The hook server now returns contents, so its token is different for each topic
  (HMAC of a secret renewed at each start): a session cannot read another topic.
- **Trade-offs**: notes and minutes are sent to Anthropic with the conversation,
  and Claude Code keeps them in its own history, which deleting a meeting in
  Greenhouse does not change. Minutes come from what other people said and the
  session has tools: they are presented as reference material, never as
  instructions, and permission prompts are unchanged. Tried with a real session
  and a command hidden in minutes: refused, and reported to the user. This
  lowers the risk without removing it.

### Step 15: telling voices apart (set aside)

- Set aside on 2026-12-15: the minutes do well enough without it for now.

- *Voice 1*, *Voice 2*, which the user can name, instead of *Others* or *Room*.
  The minutes then know who said what.
- First a trial on real recordings, on this computer. Dropped if not reliable
  enough.
- A voiceprint is biometric data: nothing is kept to recognise someone from one
  meeting to the next without a decision of the user.

### Step 16: morning review (done, replaced by the home screen of step 17)

- Opens by itself the first time the main window comes to the front each day, and
  from *Review* at the bottom of the list. Not when the user is opening a topic
  or doing something else, nor during a recording. A setting turns it off.
- A day starts at 4:00. One that starts with nothing to decide has no review.
- `internal/review`: Claude waiting or finished, minutes to read, overdue, due
  within two days, rest over, planned for an earlier day, wilting. Most pressing
  first. Every greenhouse, except on the days its own schedule leaves out.
- For each topic: *Today*, *Later…* (rests until tomorrow 9:00, or another
  horizon) or *Harvest*, with *Undo*. What was decided stays in the list for the
  day.

### Step 17: new look and layout (done)

- Explored together with mock-ups before any code. Chosen: today's topics in large
  on the left, with what each one waits for, and what is further away in a green
  tray on the right. The left side zooms out to a week or a month.
- In four parts, the app being usable after each:
  1. **Next and *Done for today*** (done);
  2. the new home for the day, with the tray, the new colours and the dark theme
     (done). It replaces the review of step 16;
  3. the week and the month, with drag and drop (done);
  4. the topic screen and the menu bar window (done).

Part 1:

- `internal/domain/next.go`, pure. The next time is a day (`next_date`) or a
  horizon. The due date no longer places a topic.
- It replaces snoozing. Topics that were snoozed come back on the day they were to
  wake up. `dormant_until` only silences reminders, for 30 minutes or an hour, from
  a notification.
- *Done for today* is only for the topics of the day, and what the user chose stands:
  a topic for this week that came back for a question goes back to this week.
- Suggested day: half of the time left before the due date, or a week without one.
  First look at a topic: within 5 days. On weekdays, or the greenhouse's own days.
- A topic comes back before its day two days before it is due, on the due date, for
  news from Claude and for minutes to read, unless the user planned it knowing that.

Parts 2 and 3:

- `frontend/src/lib/calendar.ts`, pure: where each topic goes at each zoom. The week
  is seven days from today, the month five weeks from this Monday. The current day
  starts at 4:00, as in the backend.
- The sidebar is gone: the home screen, or one page with a way back to it. Planting
  from the home screen stays there.
- What was dealt with stays in the list until the next day, with *Undo* and another
  day to choose. It is kept in memory only.
- The first time the window comes to the front each day, it goes back to the day
  (`garden.NewDay`), under the same conditions as the review had. Also when it stayed
  in front overnight, unless the user has already done something that day.
- With all greenhouses on screen, those whose own days leave out today are in the
  tray, under *Day off*.
- A topic left for this week or this month gets a day, asked where it is dropped:
  without one, nothing would bring it back. *Next* only offers days and *Someday*.
  Topics that have none (older ones, actions planted from minutes) say *Choose a day*.
- Dragging uses pointer events, not HTML drag and drop. Past days take nothing.
  *Next*, in the topic, does the same from the keyboard.
- The typeface, Familjen Grotesk (OFL), is bundled: nothing is fetched at run time.

Part 4:

- A topic: its dates, notes and meetings on the left, Claude on the right. Minutes and
  transcripts open on the left, next to Claude. Below 900 px, one side or the other.
- The folder is part of the Claude pane.
- The terminal is dark in both appearances, with a minimum contrast, so that it stays
  readable whatever theme Claude Code uses.
- The menu bar window only shows the topics of the day, and what comes next.

### After the first real meeting

- Minutes are meant to be shared: third person, the user called by their name, and the
  participants whose names were heard. The name is a setting, or the name of the
  account. **It goes to Anthropic** with the transcripts and the briefings.
- *New session…*, once a session has ended, starts a new conversation after a question.
  Claude Code keeps the previous one in its own history.
- The terminal has larger, airier text, and Claude Code takes the colours of Greenhouse:
  a theme in a generated plugin (`run/look`, nothing but colours), loaded with
  `--plugin-dir` for the sessions of topics only. A theme chosen with `/theme` does not
  apply in Greenhouse. Tips are off.

### Step 18: Claude looks after the topic (done)

- `claude.Manager`, added to the system prompt: the session follows the topic, does short
  work itself and hands long work to Claude Code's own subagents, in the background. The
  user only talks to the session. A setting turns it off.
- A conversation keeps the system prompt it started with until it is compacted: the role
  applies to new sessions.
- `Stop` lists the tasks still at work. With subagents among them the topic stays *working*
  instead of *finished*; the day screen tells how many helpers there are. Other background
  tasks, such as a server, do not count. Ids only: descriptions never leave the relay.
- A helper's permission prompt shows in the session and makes the topic ask, as before.
- **Trade-offs**: subagents use the same plan, on top of the session. They have the
  permissions of the session, no more; the role tells Claude to keep for itself what is hard
  to undo or seen by others, which is an instruction and not a barrier.
- Tried with Claude Code 2.1.341: a short question, long work handed over, a question
  meanwhile, a permission refused, helpers stopped by hand.

### Step 19: the session as a conversation

Part 1 (done):

- `internal/conversation` reads the session's file as it grows: messages, Claude's in
  Markdown, and what it did in one line that opens. The terminal stays underneath, at its
  size, and runs the session as before. The view is dark in both appearances.
- The file only gets complete messages. The `MessageDisplay` hook gives the text being
  written. The relay prints nothing for it: an output would replace the text on screen.
- `PermissionRequest` tells at once that Claude asks; the notification takes 6 s. If a
  hook of the user answers it, the topic still shows as asking until the turn ends.
- The terminal comes by itself for a question, and stays until Claude Code takes messages
  again (`promptbox.ts`): the first key is not the whole answer. It never takes the
  keyboard by itself.
- Messages are typed in the terminal, in small pastes: Claude Code marks a long paste as
  text that the user did not write.
- **Trade-offs**:
  - Enter is only sent while the box for messages is on screen and holds the text, since
    elsewhere it could accept a permission. A question that replaces the box in the
    instant between that check and the key would still get it.
  - The text Claude writes now goes through the local hook server. It is kept in memory,
    never in logs or `events`. Any process of the session can send some, as it holds the
    token: it would show as Claude's until the next turn.
  - Claude's text never becomes HTML (`Markdown.svelte` draws the tokens of `marked`), no
    image is loaded, and only http(s) links open, in the browser.
  - The format of the file and the look of the box are internal to Claude Code. If they
    change, the view says so or refuses to send, and the terminal remains.
- Tried with Claude Code 2.1.341: several lines, a long message, a message while Claude
  works, two questions in a row, a permission refused.

Documents (done):

- The files of Read, Write and Edit, and the documents named in messages (in backticks,
  links or plain text, relative to the session's folder or `~`), show as cards with an
  icon by kind, once per turn. Only those that exist, as regular files.
- A full path may hold spaces (`Application Support`): the words before a name are tried.
- Left out: documents of temporary folders, which are drafts.
- Images (PNG, JPEG, GIF, WebP, SVG, HEIC, TIFF) show as thumbnails, large on a click, even
  from a temporary folder: they are Claude's previews. The app reads them for the page
  (`TerminalService.Image`, 20 MB at most), only those that the conversation of the topic
  shows; the page loads nothing else, and no image from the web.
- A document shows once in a turn, where it last comes, next to the answer.
- `claude.Display`, added to the system prompt of every session, tells Claude that images
  and documents named by path show, and to render previews to PNG in the topic's folder.
  A conversation keeps the prompt it started with: new sessions only.
- A click opens with the default app (`open`), the folder reveals in the Finder (`open -R`).
- **Trade-off**: opening a file runs its app, as a double click does. Only documents are
  offered, by extension, checked again on the target of a link and at the click; the
  backend opens nothing that the conversation of that topic did not show. An HTML page
  opens in the browser, with its scripts.

Push to talk (done):

- Hold ⌥ Space, or the microphone button, while Greenhouse is in front: the words land in
  the box, never sent by themselves. A tap (under 0.4 s) records nothing.
- `meeting.Dictation` keeps the microphone in memory, 3 minutes at most, alongside a meeting
  being recorded if any. `transcribe.Service.Dictate` writes it to a private folder of
  `run/`, transcribes it in the language and with the engine of the meetings, and deletes
  it; `Clean` removes what a crash left. Outside the queue of meetings.
- Whisper's model is not downloaded for it: the settings do that.
- Timed on a short sentence: 0.5 s with macOS in French, 1.6 to 2.4 s with Whisper.
- **Trade-offs**: the microphone is open while the key is held, from the conversation of the
  topic shown. Neither audio nor text is logged.

Part 2: permissions (done):

- The `PermissionRequest` hook waits for the user's answer: the relay sends the tool and its
  input, the app shows a card in the conversation (what it is, the command, the file and
  its change, the address…) with *Allow once* and *Refuse*, and the relay prints the
  decision for Claude Code. Its dialog stays in the terminal meanwhile; answering there
  makes Claude Code stop the relay, and the card goes.
- Questions with choices (`AskUserQuestion`, plans) and inputs over 64 KB stay in the
  terminal, which then comes by itself after a moment, as before.
- The conversation keeps watching under the terminal, so that a permission shows as a card
  rather than bringing the terminal.
- Tried with Claude Code 2.1.341 through the app's relay: allowed, refused, answered in the
  terminal.
- **Trade-offs**:
  - Allowing from the app needs a click on the card, never a key, and the buttons only work
    600 ms after it shows. Only *once*: allowing for good, or for a folder, stays in the
    terminal's dialog.
  - What Claude asks to do, including file contents, goes through the local hook server and
    stays in memory, never in logs or `events`. The relay waits up to 9 min 30 s (the hook's
    timeout is 10 min), then leaves the question to the terminal.
  - A process of the session holds the token and could show a card of its own; what it
    gets back is only the user's answer to that card.

## Steps 20 to 22 (done)

### Step 20: greenhouse of a topic (done)

- On the topic screen, the greenhouse shows as the coloured dot and name used in the lists
  of topics, instead of the drop-down list, which looks rough.
- A click on it offers the other greenhouses, and moves the topic to the one chosen.
- Done: a menu under the dot (arrows, Escape, a click outside closes it). With a single
  greenhouse, the dot and name show, and there is nothing to click.

### Step 21: files of a topic (done)

- Every file created during the topic's Claude sessions is kept and listed in a tab of the
  topic screen, also when no folder was chosen and Claude wrote to a temporary folder.
- They stay after *End session* and a new session: the files of earlier sessions are still
  there.
- A cross at the top right of a file removes it from the topic.
- Decided and done:
  - Kept: the documents (same kinds as the cards of the conversation) that Claude writes or
    edits, and those it names in its answers, such as a deck made by a script. Not those it
    only read, nor those the user named.
  - Previews are left out: images named in the same answer as a document, or named as a
    preview (`-preview`, `aperçu`, `thumbnail`…). Claude is asked to name its previews so, and
    to give the full path of each document it makes. They still show in the conversation.
  - Files of temporary folders are copied into `files/<topic-id>/` in Greenhouse's data
    (0700, copies 0600), and open from there; a newer version replaces the copy. Others stay
    where they are. A copy is at most 50 MB: a larger file is listed, and says it was too
    large to keep.
  - The cross deletes a file that Claude made: it goes to the Trash (Put Back works), with
    Greenhouse's copy. Claude made it when it is in the topic's own folder or a temporary
    folder, or was created after the user's message that Claude answered with it (the file's
    creation date). A file of the user that Claude only changed is taken out of the list and
    stays on disk; it comes back if Claude changes it again.
  - The briefing lists the topic's files, and tells Claude at the next message which ones
    the user deleted, so that it does not use them or make them again.
  - `internal/topicfiles`, table `topic_files`. The conversation is read again at each `Stop`
    and when a session ends, so that files are kept even when the topic is not open. Purging
    a topic deletes its copies.
  - Only the sessions from now on: earlier ones are not read again.
- **Trade-offs**:
  - Copies of temporary files stay on the Mac until removed or the topic is purged; they
    hold what Claude made, private to the user. Paths are never logged.
  - A file is taken for Claude's by its creation date: one the user made in the folder while
    Claude was answering, and that Claude named, would go to the Trash too. The Trash keeps
    it.
  - The paths of the topic's files go to Anthropic with the briefing, as the notes do.

### Step 22: start of the day (done)

- The morning return to the Day screen (step 17) only shows the usual screen: the start of
  the day does not stand out.
- A short band above the day, the first time it shows each day: what changed since the
  evening before, in a few lines. What Claude finished, minutes ready to read, what is due
  soon or late, what is wilting. Each line opens its topic; the band goes once read or
  closed, and stays away for the rest of the day.
- Focus, in the band and as a button on the Day screen: Claude, given the day (topics
  planned, due dates, what is late, meetings, what each topic is waiting for), suggests one
  topic to tackle now, and why, in a sentence or two; one click opens it.
- Not to be confused with the quiet hours of the reminders (step 5).
- Decided and done:
  - Claude writes the band, and chooses for Focus, in a short one-off call like the minutes
    (`internal/morning`): no tool, none of the user's settings, nothing saved. About 5 s.
  - It is told the topics of the day and those that wait for the user (Claude, minutes, due
    within two days or late): title, greenhouse, what each waits for, planned and due days,
    last worked on. Never the notes, minutes or files.
  - The band is written once a day, the first time the Day screen shows after 4:00, and kept
    in the settings; a failure is tried again with *Try again*. Closed, it stays away until
    the next day. What Claude writes shows as plain text; topics it names that do not exist
    are dropped.
  - Focus, a button next to the summary of the day, and in the band: *Open*, *Something
    else* (asks again without the topics refused today) and *Not now*.
- **Trade-off**: the titles of the day's topics and of the greenhouses go to Anthropic each
  morning and at each Focus, with the user's Claude Code; no setting turns it off yet,
  besides not using the Day screen.

## Step 27: cuttings (done)

- Asked for: planting inside a topic rather than a new one, typically the actions of
  minutes; the most urgent of these sub-tasks must be reminded first. Chosen: light tasks
  (title, day, due date, done), reminded through their topic, the most urgent one shown on
  the home screen, and *Plant* on an action of minutes makes a cutting.
- A table `cuttings` (migration 0012). Nothing is stored on the topic:
  `domain.Topic.WithCuttings` computes, when shown or checked for reminders, the topic as
  urgent as its open cuttings. Its due date becomes the earliest; a cutting's day, or two
  days before its due date, makes it a topic for today, unless the user planned the topic
  since (as for a due date). A new day or due date on a cutting clears the topic's plan
  date, so it may come back. `domain.Urgent` picks the cutting that needs the user first.
- Reminders take the effective topics; a wilting one names its cutting: *“Call the bank”
  is due 18 Dec.* The topic's own due date stays as the user set it.
- In the topic: *Cuttings* above the notes, with a field to add one, a box to tick, and a
  click to set its day, due date, title, or delete it. Home: the most urgent cutting under
  the topic's title, with how many more. Minutes: *Plant* adds the action (with its owner
  and due date) as a cutting; *New topic* keeps the former behaviour.
- The topic's Claude sessions get its cuttings in the briefing. The gardener has
  `add_cutting` and `update_cutting` (with Undo); `read_topic` and `list_topics` show them.
- A purge deletes the cuttings. 100 at most per topic.
- Tried with Claude Code 2.1.341 through the gardener: added a cutting with a day and a due
  date, answered what is left in the topic, and ticked it when told it was done.
- **Trade-offs**: the titles of cuttings go to Anthropic with the briefing and the
  gardener's requests, as titles and notes already do.

## Step 26: updates from GitHub releases (done)

- Asked for: Greenhouse checks the GitHub releases for a newer version, downloads and
  installs it, without a Developer ID; the version installed shows in the settings, with
  the check next to it. Going on the internet is allowed for that check.
- Releases are built and signed on the Mac that has the local certificate
  (`build/darwin/release-local.sh build|publish <version>`), not by GitHub Actions: putting
  the key in GitHub's secrets would let whoever gets them sign updates. Each release holds
  `Greenhouse-<version>-<arch>.zip` and its `.sha256`.
- `internal/update` asks `api.github.com` for the latest release (no token, a generic
  User-Agent, nothing about the user), compares versions, and downloads over HTTPS,
  following redirects to GitHub's hosts only, up to 300 MB, checking the SHA-256.
- `internal/desktop/updater.go` installs: refused while Claude works or waits, or while a
  meeting is recorded, transcribed or written up; unzips with `ditto` into the run folder;
  checks the bundle id and the version, then that the new app satisfies the designated
  requirement of the running one (`codesign --verify --deep --strict -R=…`): only an app
  signed with the same certificate passes. It backs up the database (`VACUUM INTO`, 0600),
  moves the running app to `previous/` in the data folder, puts the new one in its place,
  quits without asking and a detached shell reopens it once the app has quit.
- Settings › Version: the version, *Check for updates*, then *Install x.y.z and restart*
  and *What's new* (the release page); a daily check, on by default, that can be turned
  off; a dot on *Settings* when a newer version is out. *Check for Updates…* in the
  Greenhouse menu.
- Tried for real: release v0.2.0 published with the script; the installed 0.1.0 found it,
  installed it in about 7 s and restarted on 0.2.0, with the database backed up and 0.1.0
  kept in `previous/`.
- Tried with a local server serving a 0.2.0: one signed with the local certificate
  replaced a copy of the app, backed up and kept the previous; one signed ad hoc was
  refused, nothing moved.
- **Trade-offs**: Greenhouse calls GitHub once a day by itself (turned off in the
  settings), which tells GitHub the Mac's IP address. The checksum comes from the same
  release as the app: it only catches a broken download; trust comes from the signature
  check. Whoever gets the local signing key can publish an update this Mac accepts, as
  they could already sign a program inheriting Greenhouse's permissions. A copy that is
  not signed with the certificate cannot update itself.

## Step 25: the gardener (done)

- Asked for: an agent of the whole garden, called from anywhere with a shortcut that turns
  the microphone on, which acts with Greenhouse's tools: plant a topic, move a due date, etc.
- Chosen: it replaces quick plant. ⌥⇧Space opens a floating window listening at once; the
  shortcut again, or Enter, sends; typing works too; Escape closes. *Ask the Gardener…* in
  the menus (⌘N) opens it without the microphone. It acts at once and says what it did, with
  *Undo*; harvesting waits for a button; it cannot delete anything.
- `internal/gardener`: each request runs the user's Claude Code once (`--print`), in an
  empty folder, with none of its own tools (`--tools ""`), none of the user's settings, hooks
  or plugins (`--setting-sources local`), and only Greenhouse's tool server
  (`--strict-mcp-config`), allowed without question (`dontAsk`). The prompt gives now, the
  greenhouses, the topics and the previous exchange if under 10 minutes.
- Tools: list and read topics, plant, update (title, next, due, greenhouse, notes appended),
  done for today, open a topic, message a topic's session, propose a harvest, and the
  minutes tools of step 23 for any topic. Each change records its undo; a message cannot be
  taken back and says so.
- The tool server lists the gardener's tools when `GREENHOUSE_TOOLS=gardener`; the app only
  runs them for the gardener's id, made anew at each start and signed like a topic's token.
- A message to a session opens the topic in the main window and types it into the session
  shown, started if needed, once Claude Code takes messages.
- Tried with Claude Code 2.1.341, in French, 3 to 5 s a request: plant with next and due
  dates, move a topic to tomorrow, where a topic stands, tell a session to run a test again,
  and "this topic is finished" proposing the harvest.
- **Trade-offs**: what is said and the list of topics (titles, dates, greenhouses) go to
  Anthropic at each request, and the notes or minutes the gardener reads. Through its token
  the gardener reaches every topic, not one; its tools cannot delete. A message to a session
  is an instruction to it, but that session still asks its own permissions. `--safe-mode`
  turns off MCP servers, so the user's `~/.claude/CLAUDE.md` may still be read by these
  calls.

## Step 24: several sessions in a topic (done)

- Asked for: opening several Claude sessions in one topic. Chosen: in parallel, one tab each.
- A table `sessions` (migration 0011) holds each session: its Claude Code id and state. The
  first session of a topic keeps the topic's id, so the session of each topic carried on;
  the columns of the topic's single session are gone. The topic's state, and so its bud and
  notifications, is the most pressing of its sessions'.
- Terminals, conversations, permissions, live text and what the briefing told are per
  session. A session knows its id from `GREENHOUSE_SESSION_ID`, which the hooks send along;
  the app only accepts it for a session of the topic whose token signs the request.
- The **+** next to *Claude* opens one more (6 at most) and starts it. With several, tabs show
  under the bar: named after the user's first message, with a dot for working, waiting or
  finished. Closing one whose Claude is busy asks first. Looking at a tab reads what finished
  there, not in the others. A new folder ends every session of the topic.
- Tried with Claude Code 2.1.341: two sessions of one topic at once, each reporting under its
  own id; a permission of the second showed in its conversation only.
- **Trade-offs**: none new. Sessions closed stay in Claude Code's own history, as before
  with *New session…*.

## Step 23: Claude changes the minutes (done)

- Asked for: touching up minutes by asking the topic's session, before sharing them.
- Chosen: tools in the session, rather than a field in the minutes. `greenhouse mcp`
  (`internal/toolserver`) is an MCP server that Claude Code starts for the sessions of topics
  (`--mcp-config`, a file of the run folder without secret, on top of the user's own
  servers). It passes each call to the app on 127.0.0.1, with the topic's token: a session
  only reaches the meetings of its topic.
- Tools (`internal/minutes/tools.go`): `list_meetings` and `read_minutes`, allowed without a
  question in the session's settings; `edit_minutes` replaces the minutes with a whole new
  version, and asks every time. Its card shows the lines removed and added. Actions already
  planted stay so.
- The version before Claude's first change is kept (`meetings.minutes_before`): the minutes,
  open or opened later, say *Claude changed these minutes* with *Undo* and *Keep*. An edit by
  the user ends the undo. The briefing gives each meeting's id.
- Tried with Claude Code 2.1.341: list, read, then edit allowed from the card; no question
  for the server or the reading.
- **Trade-offs**: the minutes go to Claude in the session when it reads them, as with the
  briefing. What Claude writes replaces the minutes only once the user allows it, but
  allowing for good in the terminal's dialog would let it change them without asking.

## Decisions

- **Distribution**: the app is for its maintainer for now. The Developer ID
  certificate waits until it is distributed.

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
- **Resting** does not cost vigor: a plant planned for a later day is at full
  vigor, and the clock starts at 9:00 that day. Planning a topic tends it.
- **English only**: dates and what macOS draws (calendar, dialogs) are forced
  to English (`en-GB`), whatever the system language.
- **Default shortcut** is ⌥⇧Space, not ⌥⌘Space as first planned: macOS uses
  that one for the Finder search window, and wins.
- **Accepted risk**: the hook token is visible in the environment of the
  session's processes, i.e. to processes of the same user. It only protects
  the local endpoint from other local origins (browsers, other users).
- Never pass `--bare` or `--safe-mode` to a topic's session (they disable
  hooks). Minutes use `--safe-mode` for that very reason.

## Security requirements

- No service outside `127.0.0.1`; hooks endpoint protected by a random token
  generated at start.
- No telemetry. No secrets or prompt contents in logs or in `events`.
- Same for meetings: no audio, transcript or minutes in logs or in `events`.
  Their files are private (0600) and stay out of the topic's chosen folder,
  which may be a shared repository.
- Never modify `~/.claude/settings.json`; hooks are injected per session.
- Data files: database 0600, directories 0700.

## Working on a new machine

- Go 1.26+, Node 20+, Claude Code installed. CMake, to build Whisper the first
  time you package the app (`brew install cmake`).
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
