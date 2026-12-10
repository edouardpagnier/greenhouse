package claude

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestWriteLook(t *testing.T) {
	dir := t.TempDir()
	for range 2 { // again at each start
		root, err := WriteLook(dir)
		if err != nil {
			t.Fatal(err)
		}
		for file, name := range map[string]string{".claude-plugin/plugin.json": "greenhouse", "themes/greenhouse.json": "Greenhouse"} {
			b, err := os.ReadFile(filepath.Join(root, file))
			var got struct{ Name string }
			if err != nil || json.Unmarshal(b, &got) != nil || got.Name != name {
				t.Errorf("%s: %s %v", file, b, err)
			}
		}
	}
}
