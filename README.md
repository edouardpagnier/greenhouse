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
- **Dormant** topics are snoozed on purpose; **harvested** topics go to the
  **herbarium**.

> Status: early development. Step 1 of the MVP (app skeleton, menu bar,
> local storage, topic lifecycle) is in place. The Claude Code terminal, hooks,
> generated plants and reminders come next.

## Privacy and security

- Everything is stored locally (`~/Library/Application Support/Greenhouse`). No
  sync, no telemetry, no network service beyond `127.0.0.1`.
- Greenhouse never modifies your global Claude Code settings
  (`~/.claude/settings.json`); its hooks are injected per session.

## Requirements

- macOS 12 or later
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
wails3 package      # macOS .app bundle in bin/ (ad-hoc signed)
```

Native notifications need a signed (and, for distribution, notarized) app
bundle. Notes on signing will be added with the packaging step.

## Project layout

```
main.go               entry point (subcommands are dispatched before the app starts)
internal/clock        injectable time source
internal/domain       core types (topic, horizon, Claude state), pure
internal/garden       topic lifecycle: plant, tend, snooze, harvest, purge
internal/store        SQLite (modernc.org/sqlite) with versioned migrations
internal/paths        data, scratch and runtime directories
internal/desktop      Wails glue: windows, menu bar icon, services (the only package that imports Wails)
frontend/             Svelte 5 + TypeScript UI
```

Platform-specific code is confined to `internal/desktop` so that a Windows port
remains possible.

## License

[MIT](LICENSE)
