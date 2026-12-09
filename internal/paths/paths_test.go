package paths

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/edouardpagnier/greenhouse/internal/domain"
)

func TestScratchDirLifecycle(t *testing.T) {
	p := Paths{Root: t.TempDir()}
	if err := p.EnsureBase(); err != nil {
		t.Fatal(err)
	}
	id := domain.NewID()
	dir, err := p.EnsureScratchDir(id)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(p.Root, "scratch", id); dir != want {
		t.Fatalf("dir = %q, want %q", dir, want)
	}
	again, _ := p.ScratchDir(id)
	if again != dir {
		t.Fatal("scratch dir is not stable")
	}
	info, err := os.Stat(dir)
	if err != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("scratch dir mode = %v, %v", info.Mode().Perm(), err)
	}
	if err := os.WriteFile(filepath.Join(dir, "f"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := p.RemoveScratchDir(id); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("scratch dir not removed")
	}
}

func TestScratchDirRejectsInvalidID(t *testing.T) {
	p := Paths{Root: t.TempDir()}
	for _, id := range []string{"", "..", "../../x"} {
		if _, err := p.ScratchDir(id); err == nil {
			t.Errorf("ScratchDir(%q) accepted", id)
		}
		if err := p.RemoveScratchDir(id); err == nil {
			t.Errorf("RemoveScratchDir(%q) accepted", id)
		}
	}
}

func TestDefaultHonoursEnv(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(EnvDataDir, dir)
	p, err := Default()
	if err != nil || p.Root != dir {
		t.Fatalf("Default() = %q, %v", p.Root, err)
	}
}
