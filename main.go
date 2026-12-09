// Greenhouse is a menu bar app where each topic you work on is a plant,
// with its own Claude Code session.
package main

import (
	"embed"
	"log"

	"github.com/edouardpagnier/greenhouse/internal/desktop"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	// Subcommands (such as the Claude Code hook relay, added later) must be
	// dispatched here, before the desktop app starts: Wails takes the
	// single-instance lock in application.New.

	if err := desktop.Run(assets); err != nil {
		log.Fatal(err)
	}
}
