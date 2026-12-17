# Greenhouse

A macOS menu bar app where the topics you juggle grow like plants, each with its
own [Claude Code](https://code.claude.com) session.

When you work on many things in parallel it is easy to lose threads: a Claude
conversation started and forgotten, a topic left aside for too long. Greenhouse
keeps every open thread **visible** and **nudges you at the right time**, without
becoming noise you learn to ignore.

Each topic is a plant:

- **Size is age.** A seed grows into a sprout, a plant, a shrub and a small tree
  as the topic gets older, whatever you do with it.
- **Vigor is attention.** A topic you tend stays green and upright; a topic left
  aside slowly pales and droops. It perks up again as soon as you come back to it.
  It never dies.
- **A bud** appears when Claude has finished or is waiting for your answer.
- **Harvested** topics go to the **herbarium**.

> Status: early development. The app skeleton (menu bar, local storage, topic
> lifecycle), the per-topic Claude Code terminal, the buds, the generated
> plants and the reminders are in place, as well as the gardener and
> settings.

## Next and due

A topic has two dates that do not mix:

- **Next** is the next time you work on it: a day, or someday. This is what
  places the topic. It rests until that day.
- **Due** is its deadline.

*Done for today*, on the topics of the day, proposes the next one: half of the
time left before the deadline, so more and more often, or a week later without
one. It avoids weekends, or follows the days of the greenhouse. You can change it. Whatever you planned, a topic comes
back two days before its deadline, and when Claude has something new for you.

## Day, week and month

The main window shows the topics of the day and what each one waits for. What is
further away is in the green tray. Zoom out to the week or the month with ⌘2 and
⌘3, and come back with ⌘1. Plants stand on the day you work on them, flags on
deadlines. Drag a plant to another day, or to the tray, to plan it:
*This week* and *Within a month* ask which day.

The first time you open the window each day, it goes back to the topics of the
day. This can be turned off in the settings.

## Claude Code sessions

Each topic has its own Claude Code session, run in a terminal inside the app.
The **+** next to *Claude* opens another one in the same topic, at the same time:
each then has a tab, named after your first message in it, with a dot when
Claude works, waits for you or finished there. A topic has at most 6.
Closing a tab ends that session; Claude Code keeps the conversation in its own
history. Every session gets the topic's briefing.


- the first start runs `claude --session-id <uuid>` in the topic's folder
  (a folder you choose, or the topic's own scratch folder under
  `~/Library/Application Support/Greenhouse/scratch/<topic-id>/`);
- later starts run `claude --resume <uuid>` in the same folder. Claude Code
  stores sessions per working directory, so changing a topic's folder starts a
  new session for each tab. Once a session has ended, *New session…* also starts
  afresh in its tab;
- the process keeps running when you switch topics or close the window; *End
  session* stops it, and quitting Greenhouse hangs up every session;
- `claude` and your `PATH` are resolved once from your login shell, so tools
  installed through your shell profile are available to Claude Code;
- a new scratch folder is a new workspace for Claude Code, which asks once
  whether you trust it.

### Conversation

The session is shown as a conversation, with a place to write to Claude. The terminal is
still there, underneath: *Terminal* shows it. When Claude asks permission to run a
command, edit a file or use a tool, the conversation shows what it wants, with *Allow
once* and *Refuse*; other choices, such as allowing for good, stay in the terminal. The
terminal comes by itself for questions with choices. Click *Answer Claude*, or the
terminal, to answer. Commands
that start with `/` or `!` also show the terminal.

Documents that Claude reads, writes or names (PDF, Word, Excel, slides, images, text,
web pages, audio and video) show as small cards: a click opens one with its app, the
folder shows it in the Finder. Programs and scripts are never offered.
Images that Claude makes, looks at or names show in the conversation, large on a click:
ask it for a preview, a chart or a diagram and you see it there.

To talk instead, hold ⌥ Space (or the microphone button) while Greenhouse is in front,
and release: what you said lands in the box, to read before sending. It is transcribed on
this Mac, in the language and with the engine chosen for meetings; the audio is deleted
at once.

The conversation is read from the file where Claude Code keeps the session. Its format
may change with a new version: the terminal always works.

### Buds

Greenhouse starts each session with a few extra
[hooks](https://code.claude.com/docs/en/hooks), through a generated
`--settings` file that adds to your own. They run `greenhouse hook`, which
tells the app when Claude starts working, finishes or needs an answer, and the
text Claude is writing and what it asks permission to do, to show them. That text stays on this Mac, in
memory; your prompts and what tools are used on are not sent. If your Claude Code
settings disable hooks, sessions still work, without buds.

### Helpers

Claude looks after the topic: it does short work itself, and hands long work to
subagents while you keep talking to it. The topic counts as finished only once they
are done. They use your Claude plan too; a setting turns this off.

### What Claude knows

A session knows its topic from the start: title, due date, notes and the minutes
of its meetings. It is also told when they change. They go to Anthropic with the
conversation, and stay in Claude Code's history. The settings can turn this off.

## Start of the day

In the morning, the Day screen opens with a few lines from Claude: what it finished, what
asks for you, minutes to read, what is due or left aside. *Focus*, next to the summary of
the day, asks Claude for the one topic to tackle now; *Something else* asks for another.
Claude gets the titles of the topics and what each waits for, never their notes.

## Cuttings

A cutting is a small task inside a topic: add one under *Cuttings*, at the top
of the topic's notes, then click it to give it a day or a due date. The topic
is as urgent as its most urgent open cutting: on the day of a cutting, or two
days before it is due, the topic comes back for today, its plant wilts if left
aside, and the reminder names the cutting. Once you plan the topic again, your
choice stands. The home screen shows the most urgent cutting under the topic's
title. *Plant* on an action of minutes adds it as a cutting of the meeting's
topic (*New topic* makes it a topic of its own). Claude in the topic's sessions
knows its cuttings, and the gardener can add, change and tick them.

## Files of a topic

The *Files* tab of a topic keeps the documents Claude made or presented there, from every
session: decks, PDFs, spreadsheets, images… Those it made in a temporary folder are copied
into Greenhouse's data (50 MB at most each), since the system empties those folders. A
click opens one. The cross deletes a file Claude made, to the Trash, and Claude is told;
a file of yours that Claude only changed leaves the list and stays on disk.

## Greenhouses

Sort your topics into several greenhouses (work, personal…), and show one or
all of them. Each can have its own days and hours for reminders. On a topic, click
its greenhouse, under the title, to move it to another one.

## Meetings

Record a call (your microphone and the sound of the Mac, macOS 14.2 or
later) or a meeting in a room, from a topic or from the menu bar. The audio
stays on your Mac, in Greenhouse's data folder. Tell the participants first:
recording without their agreement is illegal in many countries.

When you stop, the recording is transcribed on your Mac, in French or English,
then the audio is deleted, unless you choose to keep it. The settings choose the language and the engine:
Whisper, which first downloads its model (574 MB), or the speech recognition of
macOS 26. The arrow next to *Stop* chooses another language for one meeting.

Claude then writes the minutes: participants, summary, decisions, and actions you
can plant as topics. They call you by your name, set in the settings, so that you
can share them. **This sends the transcript to Anthropic**, through your own Claude Code,
which runs without tools and saves no conversation. Turn it off in the settings
to ask for minutes one meeting at a time, or never.

To touch them up, ask the topic's Claude session, such as "add that prices go up in
March". It reads the minutes with Greenhouse's tools, and shows its change for you to
allow; the minutes then say so, with *Undo*.

## Search

Press ⌘F in the main window to search topics, notes, transcripts and minutes,
harvested topics included. Everything happens on your Mac.

## Gardener

Press ⌥⇧Space in any app and say what to do: "plant a topic to call the bank,
due Friday", "move the taxes to tomorrow", "where is the DNS topic?", "tell the
session of the report to run the tests again". Press the shortcut again, or
Enter, to send; you can also type. The gardener acts at once with your Claude
Code and says what it did, with *Undo*. To harvest a topic it asks first, and it
never deletes anything. *Ask the Gardener…* (⌘N) opens it without the
microphone. The shortcut can be changed in the settings.

What you say and the list of your topics are sent to Anthropic with each
request.

## Reminders

Greenhouse notifies you when Claude waits for an answer, when its work has
been sitting unseen for 10 minutes, and when an urgent topic wilts (planned
for today, or with a due date that is close or past). Several topics make one
notification, the same state is never notified twice, and nothing is sent
between 22:00 and 08:00. Delays and quiet hours can be changed
in the settings. From a notification, you can ask for another reminder later or
leave the topic for tomorrow.

## Updates

Settings › Version shows the version installed. *Check for updates* (also in
the Greenhouse menu) asks GitHub for the latest release, and Greenhouse does it
once a day unless you turn it off. When a newer one is out, a dot shows on
*Settings*; *Install and restart* downloads it, checks that it is signed with
the same certificate as the app you run, backs up the database, puts the new
app in place and restarts. The previous app is kept in
`~/Library/Application Support/Greenhouse/previous`. Nothing is installed while
Claude works or waits for you, or while a meeting is recorded or written up.

## Privacy and security

- Everything is stored locally (`~/Library/Application Support/Greenhouse`). No
  sync, no telemetry, no network service beyond `127.0.0.1`.
- What you tell Claude goes to Anthropic, and so do the transcripts of meetings
  when Claude writes their minutes.
- Greenhouse itself only goes on the internet to download a transcription
  model you chose, and to ask GitHub for its latest release (once a day, can
  be turned off). That request carries nothing about you.
- Greenhouse never modifies your global Claude Code settings
  (`~/.claude/settings.json`); its hooks are injected per session.
- Hook events are only accepted on `127.0.0.1`, with a random token generated
  at each start. The token is in the environment of the session's processes.

## Requirements

- macOS 13 or later
- [Go](https://go.dev/dl/) 1.26 or later
- [Node.js](https://nodejs.org/) 20 or later with npm
- [Wails v3 CLI](https://v3.wails.io): `go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0`
  (make sure `$(go env GOPATH)/bin` is on your `PATH`)
- [Claude Code](https://code.claude.com) installed and signed in (`claude` on your `PATH`)

## Development

```sh
wails3 dev          # run with hot reload
go test ./...       # backend tests
cd frontend && npm test   # frontend unit tests
```

Set `GREENHOUSE_DATA_DIR=/some/dir` to use a separate data directory (handy to
keep development data away from your real greenhouse).

## Build

```sh
wails3 build        # binary in bin/
wails3 package      # bin/Greenhouse.app, ad-hoc signed: drag it to Applications
```

Native notifications need the app bundle (`wails3 package` or `wails3 dev`),
notarized for distribution: see
[docs/RELEASING.md](docs/RELEASING.md).

## Project layout

```
main.go               entry point (subcommands are dispatched before the app starts)
internal/clock        injectable time source
internal/domain       core types (topic, horizon, Claude state), pure
internal/garden       topic lifecycle: plant, tend, plan, harvest, purge
internal/plant        size (age) and vigor (attention) of a topic's plant, pure
internal/prefs        user preferences and their defaults
internal/remind       when to send a reminder, and the scheduler
internal/search       finds words in topics and meetings
internal/store        SQLite (modernc.org/sqlite) with versioned migrations
internal/paths        data, scratch and runtime directories
internal/term         pseudo-terminals (creack/pty) with a bounded scrollback
internal/briefing     what a session is told about its topic
internal/claude       Claude Code command line, environment and session lookup
internal/conversation reads a session's file, and what Claude is writing
internal/hooks        hook settings, `greenhouse hook` relay and local server
internal/session      starts or resumes a topic's session; typing tends the topic
internal/gardener     the agent called by the shortcut, and its tools
internal/update       finds and downloads a newer version in the GitHub releases
internal/toolserver   `greenhouse mcp`, the MCP server of Greenhouse's tools
internal/desktop      Wails glue: windows, menu bar icon, services (the only package that imports Wails)
frontend/             Svelte 5 + TypeScript UI
```

Platform-specific code is confined to `internal/desktop` and to the
`_unix.go` files of `internal/term`, so that a Windows port (ConPTY) remains
possible.

## License

[MIT](LICENSE)
