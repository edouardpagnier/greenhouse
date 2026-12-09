# Notes for Claude Code

- Read `docs/ROADMAP.md` first: it holds the MVP plan, the current step, the
  decisions taken and the security requirements.
- Work one step at a time. At the end of a step, report what works, how to
  test it and what remains, update `docs/ROADMAP.md` in the same commit, and
  wait for a go before starting the next step.
- Code, comments, README and commit messages are in English. Small, atomic
  commits. No machine-specific paths, names or secrets in the repository.
- Security is reviewed: anything listening stays on `127.0.0.1`, no
  telemetry, no secrets or prompt contents in logs, never modify the user's
  `~/.claude/settings.json`. Flag any security trade-off explicitly.
- Tests: `go test ./...` and `cd frontend && npm test && npm run check`.
  Time-dependent logic takes an injectable clock (`internal/clock`).
- `internal/desktop` is the only package importing Wails; keep the core
  platform-neutral (Windows port later).
