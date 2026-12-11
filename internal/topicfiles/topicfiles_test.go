package topicfiles

import (
	"context"
	"github.com/edouardpagnier/greenhouse/internal/conversation"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/edouardpagnier/greenhouse/internal/clock"
	"github.com/edouardpagnier/greenhouse/internal/domain"
	"github.com/edouardpagnier/greenhouse/internal/store"
)

type fixture struct {
	*Service
	topic, kept, temp, folder string
	opened                    []string
	changes                   int
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	ctx := context.Background()
	root := t.TempDir()
	st, err := store.Open(ctx, filepath.Join(root, "g.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	now := time.Date(2026, 12, 11, 9, 0, 0, 0, time.Local)
	topic := domain.Topic{ID: domain.NewID(), Title: "Team deck", Horizon: domain.HorizonToday, ClaudeState: domain.ClaudeNone,
		LastUserActivityAt: now, Status: domain.StatusActive, CreatedAt: now, UpdatedAt: now}
	if err := st.CreateTopic(ctx, topic); err != nil {
		t.Fatal(err)
	}
	f := &fixture{topic: topic.ID, kept: filepath.Join(root, "files"), temp: filepath.Join(root, "tmp"), folder: filepath.Join(root, "work")}
	for _, d := range []string{f.temp, f.folder} {
		os.MkdirAll(d, 0o700)
	}
	f.Service = &Service{
		Store: st, Clock: clock.NewFake(now),
		Dir:     func(id string) (string, error) { return filepath.Join(f.kept, id), nil },
		Temp:    func(p string) bool { return strings.HasPrefix(p, f.temp+"/") },
		Open:    func(p string, reveal bool) error { f.opened = append(f.opened, p); return nil },
		Changed: func(string) { f.changes++ },
	}
	return f
}

func write(t *testing.T, path, text string, at time.Time) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	os.Chtimes(path, at, at)
}

func (f *fixture) list(t *testing.T) map[string]File {
	t.Helper()
	files, err := f.List(context.Background(), f.topic)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]File{}
	for _, x := range files {
		out[x.Name] = x
	}
	return out
}

func TestKeepsTheFilesOfATopic(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	t0 := time.Now().Add(-time.Hour)
	deck, draft, notes := filepath.Join(f.temp, "deck.pptx"), filepath.Join(f.folder, "draft.docx"), filepath.Join(f.folder, "notes.md")
	write(t, deck, "slides v1", t0)
	write(t, draft, "draft", t0)
	f.Made(f.topic, made(time.Time{}, deck, draft, notes, filepath.Join(f.folder, "script.sh"))) // notes.md is not written yet; a script is no document
	f.Wait()
	got := f.list(t)
	if len(got) != 2 || !got["deck.pptx"].Copied || got["draft.docx"].Copied || got["deck.pptx"].Kind != "slides" || f.changes != 1 {
		t.Fatalf("%+v %d", got, f.changes)
	}
	// The system empties the temporary folder: the copy stays, and opens.
	os.Remove(deck)
	if got := f.list(t); got["deck.pptx"].Gone {
		t.Fatal("the copy went with the original")
	}
	if err := f.OpenFile(ctx, f.topic, deck, false); err != nil || len(f.opened) != 1 || !strings.HasPrefix(f.opened[0], filepath.Join(f.kept, f.topic)) {
		t.Fatal(err, f.opened)
	}
	if info, _ := os.Stat(f.opened[0]); info.Mode().Perm() != 0o600 {
		t.Fatal(info.Mode())
	}
	if b, _ := os.ReadFile(f.opened[0]); string(b) != "slides v1" {
		t.Fatal(string(b))
	}
	// A later session: what was kept stays, the new one is added.
	write(t, notes, "notes", t0)
	f.Made(f.topic, made(time.Time{}, notes))
	f.Wait()
	if got := f.list(t); len(got) != 3 {
		t.Fatalf("%+v", got)
	}
	// Removing takes it out and deletes the copy, never the user's file.
	copy := f.opened[0]
	if err := f.Remove(ctx, f.topic, deck); err != nil {
		t.Fatal(err)
	}
	if err := f.Remove(ctx, f.topic, draft); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(copy); !os.IsNotExist(err) {
		t.Fatal("the copy is still there")
	}
	if _, err := os.Stat(draft); err != nil {
		t.Fatal("the user's file was deleted")
	}
	if got := f.list(t); len(got) != 1 {
		t.Fatalf("%+v", got)
	}
	if err := f.OpenFile(ctx, f.topic, draft, false); err != ErrUnknown {
		t.Fatal(err)
	}
	// Unchanged, it stays out; changed by Claude, it comes back.
	f.Made(f.topic, made(time.Time{}, draft))
	f.Wait()
	if got := f.list(t); len(got) != 1 {
		t.Fatalf("%+v", got)
	}
	write(t, draft, "draft v2", t0.Add(time.Minute))
	f.Made(f.topic, made(time.Time{}, draft))
	f.Wait()
	if got := f.list(t); len(got) != 2 {
		t.Fatalf("%+v", got)
	}
	// The original went: it says so.
	os.Remove(notes)
	if got := f.list(t); !got["notes.md"].Gone {
		t.Fatalf("%+v", got)
	}
	if err := f.OpenFile(ctx, f.topic, notes, false); err == nil {
		t.Fatal("opened a file that is gone")
	}
	// Another topic has none of them.
	if err := f.OpenFile(ctx, domain.NewID(), draft, false); err != ErrUnknown {
		t.Fatal(err)
	}
}

func TestCopiesAreUpdatedAndBounded(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	t0 := time.Now().Add(-time.Hour)
	pic, big := filepath.Join(f.temp, "chart.png"), filepath.Join(f.temp, "film.mov")
	write(t, pic, "v1", t0)
	if err := os.WriteFile(big, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	os.Truncate(big, MaxCopy+1)
	f.Made(f.topic, made(time.Time{}, pic, big))
	f.Wait()
	got := f.list(t)
	if !got["film.mov"].TooLarge || got["film.mov"].Copied || !got["chart.png"].Copied {
		t.Fatalf("%+v", got)
	}
	write(t, pic, "v2", t0.Add(time.Minute))
	f.Made(f.topic, made(time.Time{}, pic))
	f.Wait()
	if b, err := f.Image(ctx, f.topic, pic); err != nil || string(b) != "v2" {
		t.Fatal(string(b), err)
	}
	if _, err := f.Image(ctx, f.topic, big); err != ErrUnknown {
		t.Fatal("a film shown as an image")
	}
	entries, _ := os.ReadDir(filepath.Join(f.kept, f.topic))
	if len(entries) != 1 {
		t.Fatalf("%d files kept", len(entries))
	}
}

func made(since time.Time, paths ...string) []conversation.Made {
	var out []conversation.Made
	for _, p := range paths {
		out = append(out, conversation.Made{Path: p, Since: since})
	}
	return out
}

func TestRemovingWhatClaudeMadeDeletesIt(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	scratch := filepath.Join(filepath.Dir(f.folder), "scratch")
	os.MkdirAll(scratch, 0o700)
	f.Scratch = func(string) (string, error) { return scratch, nil }
	var trashed []string
	f.Trash = func(p string) error { trashed = append(trashed, p); return os.Remove(p) }
	old := filepath.Join(f.folder, "budget.xlsx") // the user's, edited by Claude
	write(t, old, "mine", time.Now().Add(-time.Hour))
	time.Sleep(20 * time.Millisecond)
	asked := time.Now()
	time.Sleep(20 * time.Millisecond)
	report, own, temp := filepath.Join(f.folder, "report.pdf"), filepath.Join(scratch, "notes.md"), filepath.Join(f.temp, "deck.pptx")
	for _, p := range []string{report, own, temp} {
		write(t, p, "made", time.Now())
	}
	f.Made(f.topic, made(asked, old, report, own, temp))
	f.Wait()
	got := f.list(t)
	if got["budget.xlsx"].Created || !got["report.pdf"].Created || !got["notes.md"].Created || !got["deck.pptx"].Created {
		t.Fatalf("%+v", got)
	}
	for _, p := range []string{old, report, own, temp} {
		if err := f.Remove(ctx, f.topic, p); err != nil {
			t.Fatal(err)
		}
	}
	if !reflect.DeepEqual(trashed, []string{report, own, temp}) {
		t.Fatalf("%q", trashed)
	}
	if _, err := os.Stat(old); err != nil {
		t.Fatal("the user's file was deleted")
	}
	entries, _ := os.ReadDir(filepath.Join(f.kept, f.topic))
	if len(f.list(t)) != 0 || len(entries) != 0 {
		t.Fatalf("%+v %d", f.list(t), len(entries))
	}
	// Gone, it does not come back.
	f.Made(f.topic, made(asked, report, own, temp))
	f.Wait()
	if len(f.list(t)) != 0 {
		t.Fatal("came back")
	}
	// A failed Trash keeps it listed.
	write(t, report, "again", time.Now())
	f.Made(f.topic, made(asked, report))
	f.Wait()
	f.Trash = func(string) error { return os.ErrPermission }
	if err := f.Remove(ctx, f.topic, report); err == nil || len(f.list(t)) != 1 {
		t.Fatal("removed without deleting")
	}
}
