package hooks

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/edouardpagnier/greenhouse/internal/claude"
	"github.com/edouardpagnier/greenhouse/internal/domain"
)

// maxBody bounds a request body. The relay sends a few hundred bytes, and at most
// maxDelta of text, which takes more once encoded.
const maxBody = 256 << 10

// Handler receives what sessions report. The input is "" when only the helpers
// changed.
type Handler func(ctx context.Context, topicID, sessionID string, in domain.ClaudeInput, h domain.Helpers)

// Briefer returns what Claude should know about a topic, or "".
type Briefer interface {
	// Start is for a session that starts, is resumed or lost its context.
	Start(ctx context.Context, topicID, sessionID string, page int) string
	// Changes is for a message of the user.
	Changes(ctx context.Context, topicID, sessionID string) string
}

// Asker shows a permission to the user and waits for the answer: allow, deny,
// or "" when it is answered elsewhere or the context ends. It calls asked once
// the permission shows.
type Asker func(ctx context.Context, topicID, sessionID string, p domain.Permission, asked func()) string

// Tools run the tools that Greenhouse gives a topic's session.
type Tools interface {
	Call(ctx context.Context, topicID, name string, args json.RawMessage) (string, error)
}

// ToolCall is what the tool server sends for a call.
type ToolCall struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

// ToolResult is the answer: text for Claude, or an error.
type ToolResult struct {
	Text  string `json:"text,omitempty"`
	Error string `json:"error,omitempty"`
}

// Server receives hook events on the loopback interface.
type Server struct {
	handle Handler
	live   func(topicID, sessionID string, t domain.LiveText)
	ask    Asker
	tools  Tools
	brief  Briefer
	log    *slog.Logger
	secret [32]byte
	addr   string // 127.0.0.1:port
	port   int
	http   *http.Server
}

// Listen starts a server on a free port of 127.0.0.1, with a new secret.
// live receives what Claude is writing, ask the permissions, tools the calls of
// the tool server. They and the briefer may be nil.
func Listen(h Handler, live func(topicID, sessionID string, t domain.LiveText), ask Asker, tools Tools, b Briefer, log *slog.Logger) (*Server, error) {
	if log == nil {
		log = slog.Default()
	}
	s := &Server{handle: h, live: live, ask: ask, tools: tools, brief: b, log: log}
	if _, err := rand.Read(s.secret[:]); err != nil {
		return nil, fmt.Errorf("generate hook token: %w", err)
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("listen for hooks: %w", err)
	}
	s.addr, s.port = ln.Addr().String(), ln.Addr().(*net.TCPAddr).Port
	s.http = &http.Server{
		Handler:           s,
		ReadHeaderTimeout: 2 * time.Second,
		ReadTimeout:       5 * time.Second,
		WriteTimeout:      5 * time.Second,
		IdleTimeout:       5 * time.Second,
		MaxHeaderBytes:    8 << 10,
	}
	go func() {
		if err := s.http.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
			log.Error("hook server stopped", "err", err)
		}
	}()
	return s, nil
}

// Close stops the server.
func (s *Server) Close() error { return s.http.Close() }

// token is different for each topic: answers hold notes and minutes, and a
// session must not read those of another topic.
func (s *Server) token(topicID string) string {
	mac := hmac.New(sha256.New, s.secret[:])
	mac.Write([]byte(topicID))
	return hex.EncodeToString(mac.Sum(nil))
}

// Env is what the relay of a topic needs to reach this server. It holds the
// token: never log it.
func (s *Server) Env(topicID string) []string {
	return []string{claude.EnvPort + "=" + strconv.Itoa(s.port), claude.EnvToken + "=" + s.token(topicID)}
}

// tool runs a call of the topic's tool server. What it says never goes to the
// logs: it may hold the minutes.
func (s *Server) tool(w http.ResponseWriter, r *http.Request, topicID string) {
	var c ToolCall
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(&c); err != nil || c.Name == "" {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	var res ToolResult
	if s.tools == nil {
		res.Error = "Greenhouse has no tools here"
	} else if text, err := s.tools.Call(r.Context(), topicID, c.Name, c.Arguments); err != nil {
		res.Error = err.Error()
	} else {
		res.Text = text
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(res)
}

// ServeHTTP accepts POST /hook and /tool from holders of the topic's token, nothing else.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// A web page can reach 127.0.0.1 through a domain it controls (DNS
	// rebinding): the Host header gives it away.
	if r.Host != s.addr {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	topicID := r.Header.Get(TopicHeader)
	if !domain.IsID(topicID) || !hmac.Equal([]byte(r.Header.Get(TokenHeader)), []byte(s.token(topicID))) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if r.URL.Path != "/hook" && r.URL.Path != "/tool" {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if r.URL.Path == "/tool" {
		s.tool(w, r, topicID)
		return
	}
	var p Payload
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(&p); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			http.Error(w, "body too large", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if p.TopicID != topicID {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	// The session must be one of the topic's: the handlers check it. Sessions
	// started before there were several have the topic's id.
	sessionID := p.SessionID
	if !domain.IsID(sessionID) {
		sessionID = topicID
	}
	if p.Event == "MessageDisplay" && p.AgentID == "" && p.MessageID != "" && p.Index >= 0 && s.live != nil {
		s.live(topicID, sessionID, domain.LiveText{MessageID: p.MessageID, Index: p.Index, Text: p.Delta})
	}
	in, ok := p.input()
	report := func() {
		if h := p.helpers(); p.Page == 0 && (ok || h.Started != "" || h.Stopped != "") {
			// The relay may give up waiting: the event still counts.
			s.handle(context.WithoutCancel(r.Context()), topicID, sessionID, in, h)
		}
	}
	if p.Page == 0 && p.asks() && s.ask != nil {
		// The answer may take minutes. The context ends when Claude Code stops
		// the relay, which it does when the user answers in the terminal.
		_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(AskTimeout + time.Minute))
		reported := false
		d := s.ask(r.Context(), topicID, sessionID, domain.Permission{Tool: p.ToolName, Input: p.ToolInput, Agent: p.AgentID != ""}, func() {
			report()
			reported = true
		})
		if !reported {
			report()
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(answer{Decision: d})
		return
	}
	report()
	text := ""
	if s.brief != nil {
		switch p.Event {
		case "SessionStart":
			text = s.brief.Start(r.Context(), topicID, sessionID, p.Page)
		case "UserPromptSubmit":
			text = s.brief.Changes(r.Context(), topicID, sessionID)
		}
	}
	if text == "" {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(answer{Context: text}) // the relay may be gone
}
