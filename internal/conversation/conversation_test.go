package conversation

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/edouardpagnier/greenhouse/internal/domain"
)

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
