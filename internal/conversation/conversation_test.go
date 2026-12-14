package conversation

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/edouardpagnier/greenhouse/internal/domain"
)

func init() { tempDirs = []string{"/tmp/"} } // the tests work in the system's temporary folder

type fixture struct {
	*Service
	t       *testing.T
	topic   string
	path    string
	session string
}

func newFixture(t *testing.T) *fixture {
	f := &fixture{t: t, topic: domain.NewID(), path: filepath.Join(t.TempDir(), "s.jsonl"), session: "s1"}
	f.Service = &Service{
		Session: func(context.Context, string) (string, error) { return f.session, nil },
		File: func(id string) string {
			if _, err := os.Stat(f.path); err != nil || id != "s1" {
				return ""
			}
			return f.path
		},
	}
	return f
}

func (f *fixture) write(s string) {
	f.t.Helper()
	file, err := os.OpenFile(f.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		f.t.Fatal(err)
	}
	defer file.Close()
	if _, err := file.WriteString(s); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) view(revision int64) View {
	f.t.Helper()
	v, err := f.View(context.Background(), f.topic, revision)
	if err != nil {
		f.t.Fatal(err)
	}
	return v
}

const talk = `{"type":"mode","mode":"default"}
{"type":"attachment","uuid":"a0","attachment":{"x":1}}
{"type":"user","uuid":"u1","parentUuid":null,"origin":{"kind":"human"},"message":{"role":"user","content":"Why?\nTell me."}}
{"type":"user","uuid":"u1b","isMeta":true,"message":{"content":"hidden"}}
{"type":"assistant","uuid":"a1","parentUuid":"u1","message":{"content":[{"type":"thinking","thinking":"secret"}]}}
{"type":"assistant","uuid":"a2","parentUuid":"a1","message":{"content":[{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"ls","description":"List"}}]}}
{"type":"assistant","uuid":"a3","parentUuid":"a2","message":{"content":[{"type":"tool_use","id":"t2","name":"Read","input":{"file_path":"/a/b.txt","limit":3}}]}}
{"type":"user","uuid":"r1","parentUuid":"a2","message":{"content":[{"type":"tool_result","tool_use_id":"t1","is_error":true,"content":"no"}]}}
{"type":"assistant","uuid":"x1","isSidechain":true,"message":{"content":[{"type":"text","text":"from a helper"}]}}
not json
{"type":"assistant","uuid":"a4","parentUuid":"r1","message":{"content":[{"type":"text","text":"Because **so**."}]}}
{"type":"system","uuid":"s1","parentUuid":"a4","subtype":"turn_duration"}
`

var said = []Item{
	{Kind: You, Text: "Why?\nTell me."},
	{Kind: Steps, Steps: []Step{{Tool: "Bash", Detail: "ls", Done: true, Failed: true}, {Tool: "Read", Detail: "/a/b.txt"}}},
	{Kind: Claude, Text: "Because **so**."},
}

func TestReadsTheConversationAsItGrows(t *testing.T) {
	f := newFixture(t)
	v := f.view(0)
	if v.Revision == 0 || len(v.Items) != 0 {
		t.Fatalf("%+v", v)
	}
	f.write(talk)
	v = f.view(v.Revision)
	if !reflect.DeepEqual(v.Items, said) || v.Unreadable || v.Cut {
		t.Fatalf("%+v", v)
	}
	if again := f.view(v.Revision); again.Items != nil || again.Revision != v.Revision {
		t.Fatalf("%+v", again)
	}
	// A line is read once complete.
	f.write(`{"type":"user","uuid":"r2","message":{"content":[{"type":"tool_result",`)
	if again := f.view(v.Revision); again.Items != nil {
		t.Fatalf("%+v", again)
	}
	f.write(`"tool_use_id":"t2"}]}}` + "\n")
	if v = f.view(v.Revision); !v.Items[1].Steps[1].Done || len(v.Items) != 3 {
		t.Fatalf("%+v", v)
	}
	// A new conversation.
	f.session = "s2"
	if v = f.view(v.Revision); len(v.Items) != 0 {
		t.Fatalf("%+v", v)
	}
}

func TestMessagesThatNobodyTyped(t *testing.T) {
	f := newFixture(t)
	f.write(talk + `{"type":"user","uuid":"n1","parentUuid":"s1","origin":{"kind":"task-notification"},"message":{"content":"<task-notification>done</task-notification>"}}
{"type":"user","uuid":"n2","parentUuid":"n1","message":{"content":"<command-name>/model</command-name>\n<command-args>opus</command-args>"}}
{"type":"user","uuid":"n3","parentUuid":"n2","message":{"content":"<local-command-stdout>ok</local-command-stdout>"}}
{"type":"user","uuid":"n4","parentUuid":"n3","message":{"content":[{"type":"text","text":"[Request interrupted by user]"}]}}
{"type":"user","uuid":"n5","parentUuid":"n4","message":{"content":"<pasted_content id=\"1\">\n<b>is this bold?</b>\n</pasted_content>"}}
`)
	want := []Item{{Kind: Note, Text: "/model opus"}, {Kind: Note, Text: "Interrupted"}, {Kind: You, Text: "<b>is this bold?</b>"}}
	if v := f.view(0); !reflect.DeepEqual(v.Items[3:], want) {
		t.Fatalf("%+v", v.Items)
	}
}

func TestGoingBackDropsWhatFollowed(t *testing.T) {
	f := newFixture(t)
	f.write(talk + `{"type":"user","uuid":"u2","parentUuid":"s1","message":{"content":"Second"}}
{"type":"assistant","uuid":"a5","parentUuid":"u2","message":{"content":[{"type":"text","text":"Answer"}]}}
{"type":"user","uuid":"u3","parentUuid":"s1","message":{"content":"Second, better"}}
`)
	if v := f.view(0); !reflect.DeepEqual(v.Items, append(append([]Item{}, said...), Item{Kind: You, Text: "Second, better"})) {
		t.Fatalf("%+v", v.Items)
	}
}

func TestWhatClaudeIsWriting(t *testing.T) {
	f := newFixture(t)
	f.Writing(f.topic, domain.LiveText{MessageID: "m", Index: 1, Text: "Second line.\n"})
	if v := f.view(0); v.Live != "" {
		t.Fatal("out of order")
	}
	f.Writing(f.topic, domain.LiveText{MessageID: "m", Index: 0, Text: "First line.\n"})
	v := f.view(0)
	if v.Live != "First line.\nSecond line." {
		t.Fatalf("%q", v.Live)
	}
	// Shown once when the file has it, whichever comes first.
	f.write(`{"type":"assistant","uuid":"a","message":{"content":[{"type":"text","text":"First line.\nSecond line.\nThird."}]}}` + "\n")
	f.Writing(f.topic, domain.LiveText{MessageID: "m", Index: 2, Text: "Third."})
	if v = f.view(v.Revision); v.Live != "" || len(v.Items) != 1 {
		t.Fatalf("%+v", v)
	}
	f.Writing(f.topic, domain.LiveText{MessageID: "n", Text: "Something else"})
	if v = f.view(v.Revision); v.Live != "Something else" {
		t.Fatalf("%+v", v)
	}
	f.Quiet(f.topic)
	if v = f.view(v.Revision); v.Live != "" || v.Items == nil {
		t.Fatalf("%+v", v)
	}
}

func TestAnUnknownFormatIsReported(t *testing.T) {
	f := newFixture(t)
	for range 5 {
		f.write(`{"type":"assistant","uuid":"a","message":{"content":{"new":"shape"}}}` + "\n")
	}
	if v := f.view(0); !v.Unreadable {
		t.Fatalf("%+v", v)
	}
}

func TestDocuments(t *testing.T) {
	f := newFixture(t)
	dir := t.TempDir()
	home := filepath.Join(dir, "home")
	f.Home = home
	for _, name := range []string{"work/report.pdf", "work/out/My notes.md", "home/Downloads/brief.docx", "work/run.sh", "work/script.pdf.command"} {
		os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o700)
		os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o600)
	}
	os.Mkdir(filepath.Join(dir, "work", "folder.pdf"), 0o700)
	os.Symlink(filepath.Join(dir, "work", "run.sh"), filepath.Join(dir, "work", "disguised.pdf"))
	work := filepath.Join(dir, "work")
	var opened []string
	f.Open = func(p string, reveal bool) error { opened = append(opened, p); return nil }
	line := func(uuid, kind, content string) string {
		return `{"type":"` + kind + `","uuid":"` + uuid + `","cwd":"` + work + `","message":{"content":` + content + `}}` + "\n"
	}
	f.write(line("u1", "user", `"Read ~/Downloads/brief.docx, please."`) +
		line("a1", "assistant", `[{"type":"tool_use","id":"t1","name":"Write","input":{"file_path":"`+work+`/report.pdf"}},{"type":"tool_use","id":"t2","name":"Bash","input":{"command":"open run.sh"}},{"type":"tool_use","id":"t3","name":"Read","input":{"file_path":"`+work+`/run.sh"}}]`) +
		line("a2", "assistant", `[{"type":"text","text":"Done: report.pdf, and `+"`out/My notes.md`"+`. Not run.sh, folder.pdf, gone.pdf, disguised.pdf, script.pdf.command or https://example.com/x.pdf."}]`))
	v := f.view(0)
	names := func(i Item) (n []string) {
		for _, f := range i.Files {
			n = append(n, f.Name+" "+f.Kind)
		}
		return n
	}
	if got := [][]string{names(v.Items[0]), names(v.Items[1]), names(v.Items[2])}; !reflect.DeepEqual(got, [][]string{{"brief.docx doc"}, {"report.pdf pdf"}, {"report.pdf pdf", "My notes.md text"}}) {
		t.Fatalf("%q", got)
	}
	if err := f.OpenFile(f.topic, filepath.Join(work, "report.pdf"), false); err != nil || len(opened) != 1 {
		t.Fatal(err, opened)
	}
	for _, p := range []string{filepath.Join(work, "run.sh"), filepath.Join(work, "disguised.pdf"), "/etc/hosts"} {
		if err := f.OpenFile(f.topic, p, false); err == nil {
			t.Errorf("opened %s", p)
		}
	}
	if err := f.OpenFile(domain.NewID(), filepath.Join(work, "report.pdf"), true); err == nil {
		t.Error("opened from another topic")
	}
	os.Remove(filepath.Join(work, "report.pdf"))
	if err := f.OpenFile(f.topic, filepath.Join(work, "report.pdf"), false); err == nil || len(opened) != 1 {
		t.Error("opened a file that is gone")
	}
}

func TestDocumentsAsClaudeWritesThem(t *testing.T) {
	f := newFixture(t)
	work := filepath.Join(t.TempDir(), "Application Support", "my topic")
	f.Home = t.TempDir()
	os.MkdirAll(filepath.Join(work, "ql"), 0o700)
	for _, name := range []string{"team deck.pptx", "ql/team deck.pptx.png", "chart.png"} {
		os.WriteFile(filepath.Join(work, name), []byte("x"), 0o600)
	}
	line := func(uuid, content string) string {
		return `{"type":"assistant","uuid":"` + uuid + `","cwd":"` + work + `","message":{"content":` + content + `}}` + "\n"
	}
	f.write(line("a1", `[{"type":"tool_use","id":"t1","name":"Read","input":{"file_path":"`+work+`/ql/team deck.pptx.png"}},{"type":"tool_use","id":"t2","name":"Write","input":{"file_path":"`+work+`/chart.png"}},{"type":"tool_use","id":"t3","name":"Write","input":{"file_path":"/tmp/draft.pdf"}}]`) +
		line("a2", `[{"type":"text","text":"Ready.\n\nFichier : `+work+`/team deck.pptx"}]`))
	v := f.view(0)
	var got []string
	for _, i := range v.Items {
		for _, d := range i.Files {
			got = append(got, d.Name)
		}
	}
	if !reflect.DeepEqual(got, []string{"team deck.pptx.png", "chart.png", "team deck.pptx"}) {
		t.Fatalf("%q", got)
	}
}

func TestImages(t *testing.T) {
	f := newFixture(t)
	work := t.TempDir()
	png := filepath.Join(work, "preview.png")
	os.WriteFile(png, []byte("\x89PNG"), 0o600)
	os.WriteFile(filepath.Join(work, "notes.md"), []byte("x"), 0o600)
	f.write(`{"type":"assistant","uuid":"a1","cwd":"` + work + `","message":{"content":[{"type":"text","text":"See ![the slide](preview.png) and notes.md"}]}}` + "\n")
	v := f.view(0)
	if len(v.Items) != 1 || len(v.Items[0].Files) != 2 || v.Items[0].Files[0].Modified == 0 {
		t.Fatalf("%+v", v.Items)
	}
	if b, mime, err := f.Image(f.topic, png); string(b) != "\x89PNG" || mime != "image/png" || err != nil {
		t.Fatal(mime, err)
	}
	for _, p := range []string{filepath.Join(work, "notes.md"), filepath.Join(work, "other.png")} {
		if _, _, err := f.Image(f.topic, p); err == nil {
			t.Errorf("gave %s", p)
		}
	}
	if _, _, err := f.Image(domain.NewID(), png); err == nil {
		t.Error("gave it to another topic")
	}
}

func TestPermissions(t *testing.T) {
	f := newFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	answers := make(chan string, 2)
	ask := func(tool, input string, agent bool) {
		go func() {
			answers <- f.Ask(ctx, f.topic, f.topic, domain.Permission{Tool: tool, Input: json.RawMessage(input), Agent: agent}, func() {})
		}()
	}
	shown := func(n int) []Ask {
		t.Helper()
		for range 200 {
			if v := f.view(0); len(v.Asks) == n {
				return v.Asks
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatalf("not %d asks", n)
		return nil
	}
	ask("Edit", `{"file_path":"/w/a.conf","old_string":"ttl 86400\n","new_string":"ttl 300\nnew line"}`, false)
	a := shown(1)[0]
	want := Ask{ID: a.ID, Title: "Claude wants to edit a file", Subject: "/w/a.conf", Lines: []Line{{false, "ttl 86400"}, {true, "ttl 300"}, {true, "new line"}}}
	if !reflect.DeepEqual(a, want) || len(a.ID) != 24 {
		t.Fatalf("%+v", a)
	}
	if err := f.Decide(f.topic, "nope", true); err == nil {
		t.Fatal("answered what was not asked")
	}
	if err := f.Decide(domain.NewID(), a.ID, true); err == nil {
		t.Fatal("answered from another topic")
	}
	if err := f.Decide(f.topic, a.ID, true); err != nil || <-answers != "allow" {
		t.Fatal(err)
	}
	shown(0)
	if err := f.Decide(f.topic, a.ID, false); err == nil {
		t.Fatal("answered twice")
	}

	ask("Bash", `{"command":"rm -rf build","description":"Clean"}`, true)
	if a := shown(1)[0]; a.Title != "A helper wants to run a command" || a.Subject != "rm -rf build" || a.Detail != "Clean" {
		t.Fatalf("%+v", a)
	}
	cancel() // answered in the terminal
	if d := <-answers; d != "" {
		t.Fatal(d)
	}
	shown(0)
	for _, input := range []string{`{"questions":[]}`, `not json`} {
		if d := f.Ask(context.Background(), f.topic, f.topic, domain.Permission{Tool: "Bash", Input: json.RawMessage(input)}, func() { t.Error("shown") }); d != "" {
			t.Error(d)
		}
	}
	if a, ok := describe(domain.Permission{Tool: "mcp__drive__delete_file", Input: json.RawMessage(`{"id":"42"}`)}); !ok || a.Title != "Claude wants to use delete_file of drive" || !strings.Contains(a.Detail, `"id": "42"`) {
		t.Fatalf("%+v", a)
	}
}

func TestMade(t *testing.T) {
	f := newFixture(t)
	var got [][]string
	f.Made = func(_ string, made []Made) { got = append(got, pathsOf(made)) }
	line := func(kind, uuid, content string) string {
		return `{"type":"` + kind + `","uuid":"` + uuid + `","cwd":"/w","message":{"content":` + content + `}}` + "\n"
	}
	f.write(line("user", "u1", `"Look at ~/in.pdf and make a deck"`) +
		line("assistant", "a1", `[{"type":"tool_use","id":"t1","name":"Read","input":{"file_path":"/w/in.pdf"}},{"type":"tool_use","id":"t2","name":"Write","input":{"file_path":"/tmp/make.py"}},{"type":"tool_use","id":"t3","name":"Edit","input":{"file_path":"notes.md"}}]`) +
		line("assistant", "a2", `[{"type":"text","text":"The deck is in `+"`/tmp/out/deck.pptx`"+`, and notes.md is updated."}]`))
	f.view(0)
	want := []string{"/w/notes.md", "/tmp/out/deck.pptx"} // not what was read, said by the user, or a script
	if len(got) != 1 || !reflect.DeepEqual(got[0], want) {
		t.Fatalf("%q", got)
	}
	f.view(0)
	if len(got) != 1 {
		t.Fatal("told again with nothing new")
	}
	f.write(line("assistant", "a3", `[{"type":"text","text":"Done."}]`))
	f.view(0)
	if len(got) != 2 || !reflect.DeepEqual(got[1], want) { // the deck may only be there now
		t.Fatalf("%q", got)
	}
}

func TestMadeLeavesPreviewsOut(t *testing.T) {
	f := newFixture(t)
	var got []string
	f.Made = func(_ string, made []Made) { got = pathsOf(made) }
	line := func(uuid, content string) string {
		return `{"type":"assistant","uuid":"` + uuid + `","cwd":"/w","message":{"content":` + content + `}}` + "\n"
	}
	f.write(line("a1", `[{"type":"text","text":"I made a small PDF:\n\n/Users/me/Library/Application Support/Greenhouse/scratch/x/test.pdf\n\nIt shows well:\n\n![Preview](/Users/me/Library/Application Support/Greenhouse/scratch/x/test.png)"}]`) +
		line("a2", `[{"type":"tool_use","id":"t1","name":"Write","input":{"file_path":"/w/deck-preview.png"}}]`) +
		line("a3", `[{"type":"text","text":"Here is the chart you asked for: `+"`chart.png`"+`"}]`))
	f.view(0)
	// A path with spaces also gives its end alone, which is no file: only
	// existing ones are kept.
	want := []string{"/Users/me/Library/Application Support/Greenhouse/scratch/x/test.pdf", "/w/Support/Greenhouse/scratch/x/test.pdf", "/w/chart.png"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%q", got)
	}
}

func pathsOf(made []Made) []string {
	var out []string
	for _, m := range made {
		out = append(out, m.Path)
	}
	return out
}

func TestMadeSince(t *testing.T) {
	f := newFixture(t)
	var got []Made
	f.Made = func(_ string, made []Made) { got = made }
	f.write(`{"type":"assistant","uuid":"a0","message":{"content":[{"type":"text","text":"Earlier: /w/old.pdf"}]}}` + "\n" +
		`{"type":"user","uuid":"u1","timestamp":"2026-12-11T21:28:40.123Z","message":{"content":"Make a PDF"}}` + "\n" +
		`{"type":"assistant","uuid":"a1","timestamp":"2026-12-11T21:29:00Z","message":{"content":[{"type":"text","text":"Here: /w/test.pdf and again /w/old.pdf"}]}}` + "\n")
	f.view(0)
	at := time.Date(2026, 12, 11, 21, 28, 40, 123e6, time.UTC)
	if len(got) < 2 || got[0].Path != "/w/old.pdf" || !got[0].Since.IsZero() || got[1].Path != "/w/test.pdf" || !got[1].Since.Equal(at) {
		t.Fatalf("%+v", got)
	}
}
