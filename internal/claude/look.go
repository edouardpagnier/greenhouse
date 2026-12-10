package claude

import (
	"embed"
	"io/fs"
	"os"
	"path/filepath"
)

// Theme is the name of the theme WriteLook installs, for the settings of a
// session. Its base takes the other colours from the palette of the terminal
// (terminals.svelte.ts).
const Theme = "custom:greenhouse:greenhouse"

//go:embed all:look
var look embed.FS

// WriteLook writes a Claude Code plugin that holds only the theme, and returns
// its folder. Sessions load it with --plugin-dir, so the user's own
// configuration is left alone.
func WriteLook(dir string) (string, error) {
	root := filepath.Join(dir, "look")
	if err := os.RemoveAll(root); err != nil {
		return "", err
	}
	return root, fs.WalkDir(look, "look", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		to := filepath.Join(dir, filepath.FromSlash(path))
		if d.IsDir() {
			return os.MkdirAll(to, 0o700)
		}
		b, err := look.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(to, b, 0o600)
	})
}
