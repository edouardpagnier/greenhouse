// Package toolserver is the MCP server that Claude Code starts for a topic's
// session: `greenhouse mcp`, over stdin and stdout. It lists Greenhouse's
// tools and passes each call to the running app, on 127.0.0.1 with the topic's
// token, which only reaches that topic.
package toolserver

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/edouardpagnier/greenhouse/internal/claude"
	"github.com/edouardpagnier/greenhouse/internal/domain"
	"github.com/edouardpagnier/greenhouse/internal/gardener"
	"github.com/edouardpagnier/greenhouse/internal/hooks"
	"github.com/edouardpagnier/greenhouse/internal/minutes"
)

// Subcommand starts the server.
const Subcommand = hooks.ToolServerCommand

// Name is the server's name in Claude Code: its tools are mcp__greenhouse__*.
const Name = hooks.ToolServerName

// maxMessage bounds a message from Claude Code.
const maxMessage = 1 << 20

// callTimeout bounds a call to the app.
const callTimeout = 30 * time.Second

type request struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// Serve answers Claude Code until stdin closes.
func Serve(stdin io.Reader, stdout io.Writer, getenv func(string) string) {
	in := bufio.NewReaderSize(stdin, 64<<10)
	out := json.NewEncoder(stdout)
	app := appFrom(getenv)
	defs := minutes.ToolDefs
	if getenv(claude.EnvTools) == gardener.Tools {
		defs = gardener.ToolDefs // the app only runs them for the gardener's id
	}
	for {
		line, err := readLine(in)
		if err != nil {
			return
		}
		var r request
		if json.Unmarshal(line, &r) != nil || len(r.ID) == 0 || string(r.ID) == "null" {
			continue // a notification, or not understood: nothing to answer
		}
		result, rerr := handle(r, app, defs)
		msg := map[string]any{"jsonrpc": "2.0", "id": r.ID}
		if rerr != nil {
			msg["error"] = rerr
		} else {
			msg["result"] = result
		}
		if out.Encode(msg) != nil {
			return
		}
	}
}

// readLine reads one message, and skips those that are too long.
func readLine(r *bufio.Reader) ([]byte, error) {
	var b []byte
	for {
		part, isPrefix, err := r.ReadLine()
		if err != nil {
			return nil, err
		}
		if len(b)+len(part) <= maxMessage {
			b = append(b, part...)
		} else {
			b = []byte{} // too long: answered as not understood
		}
		if !isPrefix {
			return b, nil
		}
	}
}

func handle(r request, app *app, defs []minutes.ToolDef) (any, *rpcError) {
	switch r.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(r.Params, &p)
		if p.ProtocolVersion == "" {
			p.ProtocolVersion = "2025-06-18"
		}
		return map[string]any{
			"protocolVersion": p.ProtocolVersion,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]string{"name": Name, "version": "1"},
			"instructions":    "Greenhouse, the app this session runs in, keeps the minutes of the topic's meetings. Use these tools when the user asks to read or change them.",
		}, nil
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		if app == nil {
			return map[string]any{"tools": []any{}}, nil
		}
		return map[string]any{"tools": defs}, nil
	case "tools/call":
		var p hooks.ToolCall
		if err := json.Unmarshal(r.Params, &p); err != nil || p.Name == "" {
			return nil, &rpcError{-32602, "invalid params"}
		}
		res := app.call(p)
		text, isError := res.Text, false
		if res.Error != "" {
			text, isError = res.Error, true
		}
		return map[string]any{"content": []map[string]string{{"type": "text", "text": text}}, "isError": isError}, nil
	}
	return nil, &rpcError{-32601, "method not found"}
}

// app is the running Greenhouse, as the session's environment gives it.
type app struct {
	url, token, topicID string
	client              *http.Client
}

func appFrom(getenv func(string) string) *app {
	port, err := strconv.ParseUint(getenv(claude.EnvPort), 10, 16)
	token, topicID := getenv(claude.EnvToken), getenv(claude.EnvTopicID)
	if err != nil || port == 0 || token == "" || !domain.IsID(topicID) {
		return nil // not started by Greenhouse
	}
	return &app{
		url: "http://127.0.0.1:" + strconv.FormatUint(port, 10) + "/tool", token: token, topicID: topicID,
		// No proxy and no redirect: the token only ever goes to 127.0.0.1.
		client: &http.Client{
			Transport:     &http.Transport{Proxy: nil, DisableKeepAlives: true},
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

func (a *app) call(c hooks.ToolCall) hooks.ToolResult {
	if a == nil {
		return hooks.ToolResult{Error: "Greenhouse is not running this session"}
	}
	body, err := json.Marshal(c)
	if err != nil {
		return hooks.ToolResult{Error: err.Error()}
	}
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.url, bytes.NewReader(body))
	if err != nil {
		return hooks.ToolResult{Error: err.Error()}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(hooks.TopicHeader, a.topicID)
	req.Header.Set(hooks.TokenHeader, a.token)
	resp, err := a.client.Do(req)
	if err != nil {
		return hooks.ToolResult{Error: "Greenhouse could not be reached: is it still open?"}
	}
	defer resp.Body.Close()
	var res hooks.ToolResult
	if resp.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(resp.Body, maxMessage)).Decode(&res) != nil {
		return hooks.ToolResult{Error: "Greenhouse did not answer as expected"}
	}
	return res
}
