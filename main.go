// Greenhouse is a menu bar app where each topic you work on is a plant,
// with its own Claude Code session.
package main

import (
	"embed"
	"log"
	"os"

	"github.com/edouardpagnier/greenhouse/internal/desktop"
	"github.com/edouardpagnier/greenhouse/internal/hooks"
	"github.com/edouardpagnier/greenhouse/internal/toolserver"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	// Subcommands are dispatched before the desktop app starts: Wails takes
	// the single-instance lock in application.New.
	if len(os.Args) > 1 && os.Args[1] == hooks.Subcommand {
		hooks.Relay(os.Args[2:], os.Stdin, os.Stdout, os.Getenv, hooks.RelayTimeout)
		return // always exit 0: a failing hook would disturb Claude Code
	}
	if len(os.Args) > 1 && os.Args[1] == toolserver.Subcommand {
		toolserver.Serve(os.Stdin, os.Stdout, os.Getenv)
		return
	}

	if err := desktop.Run(assets); err != nil {
		log.Fatal(err)
	}
}
