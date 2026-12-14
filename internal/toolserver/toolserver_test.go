package toolserver

import (
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"

	"github.com/edouardpagnier/greenhouse/internal/claude"
	"github.com/edouardpagnier/greenhouse/internal/domain"
	"github.com/edouardpagnier/greenhouse/internal/hooks"
	"github.com/edouardpagnier/greenhouse/internal/minutes"
)

type fakeTools struct{ topics []string }

func (f *fakeTools) Call(_ context.Context, topicID, name string, args json.RawMessage) (string, error) {
	f.topics = append(f.topics, topicID)
	if name == "fail" {
		return "", minutes.ErrUnknownTool
	}
	return name + " " + string(args), nil
}

func TestServe(t *testing.T) {
	tools := &fakeTools{}
	s, err := hooks.Listen(func(context.Context, string, string, domain.ClaudeInput, domain.Helpers) {}, nil, nil, tools, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	topic := domain.NewID()
	env := map[string]string{claude.EnvTopicID: topic}
	for _, kv := range s.Env(topic) {
		k, v, _ := strings.Cut(kv, "=")
		env[k] = v
	}
	in := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"read_minutes","arguments":{"meeting_id":"m"}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"fail","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":"x","method":"server/discover"}`,
		`not json`,
	}, "\n") + "\n"
	var out strings.Builder
	Serve(strings.NewReader(in), &out, func(k string) string { return env[k] })
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 5 {
		t.Fatalf("%d answers:\n%s", len(lines), out.String())
	}
	for i, want := range []string{
		`"protocolVersion":"2025-11-25"`, `"name":"edit_minutes"`,
		`"text":"read_minutes {\"meeting_id\":\"m\"}"`, `"isError":true`, `"code":-32601`,
	} {
		if !strings.Contains(lines[i], want) {
			t.Errorf("answer %d: no %s in %s", i, want, lines[i])
		}
	}
	if len(tools.topics) != 2 || tools.topics[0] != topic {
		t.Fatal(tools.topics)
	}
	// Without Greenhouse, no tool.
	out.Reset()
	Serve(strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`+"\n"), &out, func(string) string { return "" })
	if !strings.Contains(out.String(), `"tools":[]`) {
		t.Fatal(out.String())
	}
	// Another token reaches nothing.
	env[claude.EnvToken] = strings.Repeat("0", 64)
	out.Reset()
	Serve(strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"read_minutes","arguments":{}}}`+"\n"), &out, func(k string) string { return env[k] })
	if !strings.Contains(out.String(), `"isError":true`) || len(tools.topics) != 2 {
		t.Fatal(out.String())
	}
}

func TestLongMessagesAreSkipped(t *testing.T) {
	in := `{"id":1,"method":"ping","params":"` + strings.Repeat("x", maxMessage) + `"}` + "\n" + `{"jsonrpc":"2.0","id":2,"method":"ping"}` + "\n"
	var out strings.Builder
	Serve(io.MultiReader(strings.NewReader(in)), &out, func(string) string { return "" })
	if strings.Count(out.String(), "\n") != 1 || !strings.Contains(out.String(), `"id":2`) {
		t.Fatal(out.String())
	}
}
