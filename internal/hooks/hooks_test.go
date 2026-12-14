package hooks

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/edouardpagnier/greenhouse/internal/claude"
	"github.com/edouardpagnier/greenhouse/internal/domain"
)

const topic = "0b9f3f0e-8a3c-4c3e-9d6a-2f1e5b7c9d01"

type got struct {
	topic string
	in    domain.ClaudeInput
}

type fakeBriefer struct{}

func (fakeBriefer) Start(_ context.Context, id, _ string, page int) string {
	return fmt.Sprintf("about %s, page %d", id, page)
}
func (fakeBriefer) Changes(context.Context, string, string) string { return "" }

var (
	last        domain.Helpers
	text        domain.LiveText
	lastSession string
)

func listen(t *testing.T) (*Server, chan got) {
	t.Helper()
	ch := make(chan got, 10)
	s, err := Listen(func(_ context.Context, id, session string, in domain.ClaudeInput, h domain.Helpers) {
		ch <- got{id, in}
		last, lastSession = h, session
	}, func(_, _ string, l domain.LiveText) { text = l }, nil, nil, fakeBriefer{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s, ch
}

func envOf(s *Server) func(string) string {
	m := map[string]string{claude.EnvTopicID: topic}
	for _, kv := range s.Env(topic) {
		k, v, _ := strings.Cut(kv, "=")
		m[k] = v
	}
	return func(k string) string { return m[k] }
}

func TestRelayToServer(t *testing.T) {
	s, ch := listen(t)
	big := strings.Repeat("x", 2*maxBody) // a long prompt must not get in the way
	for _, c := range []struct {
		stdin string
		want  domain.ClaudeInput // "" = ignored
	}{
		{`{"hook_event_name":"SessionStart","source":"startup"}`, domain.InputSessionStart},
		{`{"hook_event_name":"SessionStart","source":"compact"}`, ""},
		{`{"hook_event_name":"UserPromptSubmit","prompt":"` + big + `"}`, domain.InputPrompt},
		{`{"hook_event_name":"Stop","last_assistant_message":"hi"}`, domain.InputStop},
		{`{"hook_event_name":"StopFailure","error":"rate_limit"}`, domain.InputStop},
		{`{"hook_event_name":"PermissionRequest","tool_name":"Bash"}`, domain.InputNeedsAnswer},
		{`{"hook_event_name":"Notification","notification_type":"permission_prompt"}`, domain.InputNeedsAnswer},
		{`{"hook_event_name":"Notification","notification_type":"elicitation_dialog"}`, domain.InputNeedsAnswer},
		{`{"hook_event_name":"Notification","notification_type":"idle_prompt"}`, ""},
		{`{"hook_event_name":"SessionEnd","reason":"other"}`, domain.InputSessionEnd},
		{`{"hook_event_name":"PreToolUse"}`, ""},
		{`not json`, ""},
	} {
		Relay(nil, strings.NewReader(c.stdin), io.Discard, envOf(s), RelayTimeout)
		// The server handles the event before answering the relay.
		select {
		case g := <-ch:
			if g != (got{topic, c.want}) {
				t.Errorf("%.80s: got %v", c.stdin, g)
			}
		default:
			if c.want != "" {
				t.Errorf("%.80s: nothing received", c.stdin)
			}
		}
	}
}

// A session tells which of the topic's it is; one started before has the
// topic's id.
func TestRelayTellsTheSession(t *testing.T) {
	s, ch := listen(t)
	env := envOf(s)
	session := domain.NewID()
	for _, c := range []struct{ env, want string }{{session, session}, {"", topic}, {"../x", topic}} {
		Relay(nil, strings.NewReader(`{"hook_event_name":"Stop"}`), io.Discard, func(k string) string {
			if k == claude.EnvSessionID {
				return c.env
			}
			return env(k)
		}, RelayTimeout)
		<-ch
		if lastSession != c.want {
			t.Errorf("%q: %q", c.env, lastSession)
		}
	}
}

func TestRelayReportsWhatClaudeWrites(t *testing.T) {
	s, _ := listen(t)
	for stdin, want := range map[string]domain.LiveText{
		`{"hook_event_name":"MessageDisplay","message_id":"m","index":1,"delta":"Hello.\n"}`:                    {MessageID: "m", Index: 1, Text: "Hello.\n"},
		`{"hook_event_name":"MessageDisplay","message_id":"m","delta":"` + strings.Repeat("é", maxDelta) + `"}`: {MessageID: "m", Text: strings.Repeat("é", maxDelta/2)},
		`{"hook_event_name":"MessageDisplay","message_id":"m","agent_id":"a","delta":"From a helper"}`:          {},
		`{"hook_event_name":"Stop","message_id":"m","delta":"Not shown"}`:                                       {},
	} {
		text = domain.LiveText{}
		var out strings.Builder
		Relay(nil, strings.NewReader(stdin), &out, envOf(s), RelayTimeout)
		if text != want || out.Len() > 0 { // an output would replace the text on screen
			t.Errorf("%.90s: %.50v %q", stdin, text, out.String())
		}
	}
}

func TestRelayReportsHelpers(t *testing.T) {
	s, ch := listen(t)
	for _, c := range []struct {
		stdin string
		in    domain.ClaudeInput
		want  domain.Helpers
	}{
		{`{"hook_event_name":"SubagentStart","agent_id":"a","agent_type":"Explore"}`, "", domain.Helpers{Started: "a"}},
		{`{"hook_event_name":"SubagentStop","agent_id":"a","agent_type":"Explore"}`, "", domain.Helpers{Stopped: "a"}},
		{`{"hook_event_name":"Stop","background_tasks":[{"id":"a","type":"subagent","status":"running"},
			{"id":"b","type":"subagent","status":"completed"},{"id":"c","type":"shell","status":"running"}]}`,
			domain.InputStop, domain.Helpers{Known: true, Running: []string{"a"}}},
	} {
		Relay(nil, strings.NewReader(c.stdin), io.Discard, envOf(s), RelayTimeout)
		if g := <-ch; g.in != c.in || !reflect.DeepEqual(last, c.want) {
			t.Errorf("%s: %v %+v", c.stdin, g, last)
		}
	}
	// One of Claude Code's own.
	Relay(nil, strings.NewReader(`{"hook_event_name":"SubagentStart","agent_id":"a","agent_type":""}`), io.Discard, envOf(s), RelayTimeout)
	if len(ch) != 0 {
		t.Error("counted")
	}
}

func TestRelayNeverForwardsContents(t *testing.T) {
	var body string
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		body = string(b)
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	env := map[string]string{claude.EnvTopicID: topic, claude.EnvPort: u.Port(), claude.EnvToken: "t"}
	Relay(nil, strings.NewReader(`{"hook_event_name":"UserPromptSubmit","prompt":"secret","cwd":"/secret","transcript_path":"/secret"}`),
		io.Discard, func(k string) string { return env[k] }, RelayTimeout)
	if !strings.Contains(body, "UserPromptSubmit") || strings.Contains(body, "secret") {
		t.Fatalf("body %q", body)
	}
}

func TestRelayGivesUp(t *testing.T) {
	s, _ := listen(t)
	r, w := io.Pipe() // never closed, never written
	defer w.Close()
	start := time.Now()
	Relay(nil, r, io.Discard, envOf(s), 50*time.Millisecond)
	if d := time.Since(start); d > time.Second {
		t.Fatalf("relay took %v", d)
	}
	// Outside Greenhouse, or once the app is gone: nothing happens.
	Relay(nil, strings.NewReader(`{}`), io.Discard, func(string) string { return "" }, RelayTimeout)
	s.Close()
	Relay(nil, strings.NewReader(`{"hook_event_name":"Stop"}`), io.Discard, envOf(s), RelayTimeout)
}

func TestServerRejects(t *testing.T) {
	s, ch := listen(t)
	if !strings.HasPrefix(s.addr, "127.0.0.1:") {
		t.Fatalf("listening on %s", s.addr)
	}
	token := s.token(topic)
	ok := `{"topic_id":"` + topic + `","hook_event_name":"Stop"}`
	for _, c := range []struct {
		name, method, path, host, token, body string
		want                                  int
	}{
		{"valid", "POST", "/hook", s.addr, token, ok, 204},
		{"no token", "POST", "/hook", s.addr, "", ok, 403},
		{"wrong token", "POST", "/hook", s.addr, strings.Repeat("0", 64), ok, 403},
		{"token of another topic", "POST", "/hook", s.addr, s.token(strings.Replace(topic, "0b", "0c", 1)), ok, 403},
		{"rebinding host", "POST", "/hook", "evil.example", token, ok, 403},
		{"localhost", "POST", "/hook", strings.Replace(s.addr, "127.0.0.1", "localhost", 1), token, ok, 403},
		{"GET", "GET", "/hook", s.addr, token, "", 405},
		{"other path", "POST", "/", s.addr, token, ok, 404},
		{"another topic in the body", "POST", "/hook", s.addr, token, `{"topic_id":"` + strings.Replace(topic, "0b", "0c", 1) + `","hook_event_name":"Stop"}`, 400},
		{"bad json", "POST", "/hook", s.addr, token, `{`, 400},
		{"too big", "POST", "/hook", s.addr, token, `{"x":"` + strings.Repeat("x", maxBody) + `"}`, 413},
	} {
		req, _ := http.NewRequest(c.method, "http://"+s.addr+c.path, strings.NewReader(c.body))
		req.Host = c.host
		req.Header.Set(TopicHeader, topic)
		if c.token != "" {
			req.Header.Set(TokenHeader, c.token)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		resp.Body.Close()
		if resp.StatusCode != c.want {
			t.Errorf("%s: status %d, want %d", c.name, resp.StatusCode, c.want)
		}
	}
	if len(ch) != 1 {
		t.Errorf("%d events handled, want 1", len(ch))
	}
	other, _ := listen(t)
	if len(token) != 64 || other.token(topic) == token {
		t.Error("token is not random")
	}
}

func TestSettingsFile(t *testing.T) {
	dir := t.TempDir()
	env := []string{"GREENHOUSE_PORT=1", "GREENHOUSE_TOKEN=secret"}
	i := &Injector{Dir: dir, Executable: "/Apps/My App/greenhouse", Env: func(string) []string { return env }, Pages: 3}
	path, gotEnv, err := i.Settings(topic)
	if err != nil || !slices.Equal(gotEnv, env) {
		t.Fatalf("%v %v", gotEnv, err)
	}
	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", info.Mode().Perm())
	}
	b, _ := os.ReadFile(path)
	if strings.Contains(string(b), "secret") {
		t.Error("the settings file holds the token")
	}
	var s struct {
		Hooks map[string][]hookGroup `json:"hooks"`
	}
	if err := json.Unmarshal(b, &s); err != nil {
		t.Fatal(err)
	}
	for _, ev := range []string{"SessionStart", "UserPromptSubmit", "Stop", "StopFailure", "Notification", "SessionEnd", "SubagentStart", "SubagentStop", "MessageDisplay", "PermissionRequest"} {
		g := s.Hooks[ev]
		want := 1
		if ev == "SessionStart" {
			want = 3
		}
		if len(g) != 1 || len(g[0].Hooks) != want || g[0].Hooks[0].Command != i.Executable || !slices.Equal(g[0].Hooks[0].Args, []string{"hook"}) {
			t.Errorf("%s: %+v", ev, g)
		}
	}
	if _, _, err := i.Settings("../x"); err == nil {
		t.Error("invalid id accepted")
	}
	if err := i.Clean(); err != nil {
		t.Fatal(err)
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Errorf("left after Clean: %v", left)
	}
}

func TestRelayPrintsTheBriefing(t *testing.T) {
	s, ch := listen(t)
	ask := func(stdin string, args ...string) string {
		var out strings.Builder
		Relay(args, strings.NewReader(stdin), &out, envOf(s), RelayTimeout)
		return out.String()
	}
	start := `{"hook_event_name":"SessionStart","source":"resume"}`
	var got struct {
		Out struct {
			Event   string `json:"hookEventName"`
			Context string `json:"additionalContext"`
		} `json:"hookSpecificOutput"`
	}
	for page, args := range [][]string{nil, {"1"}} {
		if err := json.Unmarshal([]byte(ask(start, args...)), &got); err != nil ||
			got.Out.Event != "SessionStart" || got.Out.Context != fmt.Sprintf("about %s, page %d", topic, page) {
			t.Errorf("%+v %v", got, err)
		}
	}
	if len(ch) != 1 {
		t.Errorf("%d events, want one whatever the pages", len(ch))
	}
	if out := ask(`{"hook_event_name":"SessionStart","source":"compact"}`); out == "" {
		t.Error("a compacted conversation lost its briefing")
	}
	for _, stdin := range []string{`{"hook_event_name":"UserPromptSubmit"}`, `{"hook_event_name":"Stop"}`} {
		if out := ask(stdin); out != "" {
			t.Errorf("%s: %s", stdin, out)
		}
	}
	if ask(start, "x") != "" {
		t.Error("bad page")
	}
}

func TestRelayWaitsForTheUsersAnswer(t *testing.T) {
	var (
		asked  []domain.Permission
		answer = "allow"
		states = make(chan domain.ClaudeInput, 10)
		ended  = make(chan bool, 1)
	)
	s, err := Listen(func(_ context.Context, _, _ string, in domain.ClaudeInput, _ domain.Helpers) { states <- in }, nil,
		func(ctx context.Context, _, _ string, p domain.Permission, shown func()) string {
			asked = append(asked, p)
			shown()
			if answer == "wait" {
				<-ctx.Done() // the relay gave up, as when the user answers in the terminal
				ended <- true
				return ""
			}
			return answer
		}, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	relay := func(stdin string, timeout time.Duration) string {
		var out strings.Builder
		Relay(nil, strings.NewReader(stdin), &out, envOf(s), timeout)
		return out.String()
	}
	bash := `{"hook_event_name":"PermissionRequest","tool_name":"Bash","tool_input":{"command":"mkdir x"}}`
	if out := relay(bash, RelayTimeout); !strings.Contains(out, `"behavior":"allow"`) || len(asked) != 1 || asked[0].Tool != "Bash" || <-states != domain.InputNeedsAnswer {
		t.Fatalf("%q %v", out, asked)
	}
	answer = "deny"
	if out := relay(bash, RelayTimeout); !strings.Contains(out, `"behavior":"deny"`) || !strings.Contains(out, `"message"`) {
		t.Fatalf("%q", out)
	}
	<-states
	// Choices, and what is too large to show, stay in the terminal.
	for _, stdin := range []string{
		`{"hook_event_name":"PermissionRequest","tool_name":"AskUserQuestion","tool_input":{"questions":[]}}`,
		`{"hook_event_name":"PermissionRequest","tool_name":"Write","tool_input":{"content":"` + strings.Repeat("x", maxToolInput) + `"}}`,
	} {
		if out := relay(stdin, RelayTimeout); out != "" || len(asked) != 2 || <-states != domain.InputNeedsAnswer {
			t.Fatalf("%q %d", out, len(asked))
		}
	}
	answer = "wait"
	_ = relayWithin(t, func() { relayGivesUp(t, s, bash) })
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("the app kept waiting after the relay left")
	}
}

// relayGivesUp sends a permission and leaves before the answer.
func relayGivesUp(t *testing.T, s *Server, stdin string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	var p Payload
	json.Unmarshal([]byte(stdin), &p)
	if out := relay(ctx, 0, p, envOf(s)); out != nil {
		t.Errorf("%q", out)
	}
}

func relayWithin(t *testing.T, f func()) bool {
	t.Helper()
	done := make(chan struct{})
	go func() { f(); close(done) }()
	select {
	case <-done:
		return true
	case <-time.After(5 * time.Second):
		t.Fatal("too long")
		return false
	}
}

func TestToolsConfig(t *testing.T) {
	dir := t.TempDir()
	i := &Injector{Dir: dir, Executable: "/Applications/Greenhouse.app/Contents/MacOS/greenhouse", Env: func(string) []string { return nil }}
	id := domain.NewID()
	path, err := i.Tools(id)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	var cfg struct {
		MCPServers map[string]struct {
			Type, Command string
			Args          []string
		} `json:"mcpServers"`
	}
	if err := json.Unmarshal(b, &cfg); err != nil || cfg.MCPServers["greenhouse"].Command != i.Executable || cfg.MCPServers["greenhouse"].Args[0] != "mcp" || strings.Contains(string(b), "TOKEN") {
		t.Fatal(string(b), err)
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Fatal(info.Mode())
	}
	settings, _, err := i.Settings(id)
	if err != nil {
		t.Fatal(err)
	}
	s, _ := os.ReadFile(settings)
	if !strings.Contains(string(s), `"mcp__greenhouse__read_minutes"`) || strings.Contains(string(s), "edit_minutes") {
		t.Fatal(string(s))
	}
	if err := i.Clean(); err != nil {
		t.Fatal(err)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*")); len(left) != 0 {
		t.Fatal(left)
	}
	if _, err := i.Tools("../x"); err == nil {
		t.Fatal("bad id")
	}
}
