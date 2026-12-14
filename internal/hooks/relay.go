package hooks

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/edouardpagnier/greenhouse/internal/claude"
	"github.com/edouardpagnier/greenhouse/internal/domain"
)

// RelayTimeout bounds the whole relay, so that a stuck app never slows
// Claude Code down.
const RelayTimeout = 2 * time.Second

// maxInput bounds the hook input, which includes the prompt or the answer.
const maxInput = 32 << 20

// maxDelta bounds the text forwarded at once.
const maxDelta = 32 << 10

// AskTimeout bounds the wait for the user's answer to a permission. The hook's
// own timeout, in the settings, is a little longer.
const AskTimeout = 9*time.Minute + 30*time.Second

// maxToolInput bounds what a permission shows. A larger one is answered in the
// terminal.
const maxToolInput = 64 << 10

// maxAnswer bounds what the app returns.
const maxAnswer = 256 << 10

// Relay forwards one hook event, read from stdin, to the running app, and prints
// the briefing the app may return for Claude, or the user's answer to a
// permission. args may hold the page wanted. It is best effort: Claude Code
// reports failing hooks, so it has no error to return and prints all or nothing.
func Relay(args []string, stdin io.Reader, stdout io.Writer, getenv func(string) string, timeout time.Duration) {
	page := 0
	if len(args) > 0 {
		n, err := strconv.Atoi(args[0])
		if err != nil || n < 0 {
			return
		}
		page = n
	}
	read := make(chan []byte, 1)
	go func() {
		b, _ := io.ReadAll(io.LimitReader(stdin, maxInput))
		read <- b
	}()
	var raw []byte
	select {
	case raw = <-read:
	case <-time.After(timeout): // a stdin that never closes
		return
	}
	// Decoding into Payload keeps only the fields we need.
	var p Payload
	if json.Unmarshal(raw, &p) != nil {
		return
	}
	if p.asks() {
		timeout = AskTimeout // the user answers in the app, or in the terminal
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	done := make(chan []byte, 1)
	go func() { done <- relay(ctx, page, p, getenv) }()
	select {
	case out := <-done:
		_, _ = stdout.Write(out)
	case <-ctx.Done():
	}
}

// relay returns what to print.
func relay(ctx context.Context, page int, p Payload, getenv func(string) string) []byte {
	port, err := strconv.ParseUint(getenv(claude.EnvPort), 10, 16)
	token, topicID := getenv(claude.EnvToken), getenv(claude.EnvTopicID)
	if err != nil || port == 0 || token == "" || !domain.IsID(topicID) {
		return nil // not started by Greenhouse
	}
	p.TopicID, p.SessionID, p.Page = topicID, getenv(claude.EnvSessionID), page
	if !p.asks() {
		p.ToolName, p.ToolInput = "", nil
	}
	if p.Event != "MessageDisplay" || p.AgentID != "" {
		p.Delta = ""
	} else if len(p.Delta) > maxDelta {
		p.Delta = strings.ToValidUTF8(p.Delta[:maxDelta], "")
	}
	body, err := json.Marshal(p)
	if err != nil {
		return nil
	}
	url := "http://127.0.0.1:" + strconv.FormatUint(port, 10) + "/hook"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(TopicHeader, topicID)
	req.Header.Set(TokenHeader, token)
	// No proxy and no redirect: the token only ever goes to 127.0.0.1.
	client := &http.Client{
		Transport:     &http.Transport{Proxy: nil, DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	var got answer
	if resp.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(resp.Body, maxAnswer)).Decode(&got) != nil {
		return nil
	}
	if p.asks() {
		return decision(got.Decision)
	}
	if (p.Event != "SessionStart" && p.Event != "UserPromptSubmit") || got.Context == "" {
		return nil
	}
	out, err := json.Marshal(map[string]any{"hookSpecificOutput": map[string]string{
		"hookEventName": p.Event, "additionalContext": got.Context,
	}})
	if err != nil {
		return nil
	}
	return out
}

// decision returns what tells Claude Code the user's answer: nothing leaves the
// question to its own dialog.
func decision(d string) []byte {
	if d != "allow" && d != "deny" {
		return nil
	}
	dec := map[string]string{"behavior": d}
	if d == "deny" {
		dec["message"] = "The user refused."
	}
	out, err := json.Marshal(map[string]any{"hookSpecificOutput": map[string]any{
		"hookEventName": "PermissionRequest", "decision": dec,
	}})
	if err != nil {
		return nil
	}
	return out
}
