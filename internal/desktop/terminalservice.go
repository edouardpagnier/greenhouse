package desktop

import (
	"context"
	"encoding/base64"
	"errors"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/edouardpagnier/greenhouse/internal/claude"
	"github.com/edouardpagnier/greenhouse/internal/conversation"
	"github.com/edouardpagnier/greenhouse/internal/domain"
	"github.com/edouardpagnier/greenhouse/internal/garden"
	"github.com/edouardpagnier/greenhouse/internal/session"
	"github.com/edouardpagnier/greenhouse/internal/term"
)

// Terminal events. Output is streamed with Wails events: the webview only
// talks to the app through its runtime, no extra socket is opened.
const (
	EventTermData = "term:data"
	EventTermExit = "term:exit"
)

// TermData carries terminal output. Data is base64 in JSON.
type TermData struct {
	SessionID string `json:"sessionId"`
	// Offset is the absolute position of Data's first byte in the
	// terminal's output, so the frontend can drop what it already has.
	Offset int64  `json:"offset"`
	Data   []byte `json:"data"`
}

// TermExit reports that a session's Claude Code process ended.
type TermExit struct {
	SessionID string `json:"sessionId"`
	Code      int    `json:"code"`
}

// TermState lets the frontend (re)draw a terminal.
type TermState struct {
	// Exists is false when no session ran since the app started.
	Exists   bool   `json:"exists"`
	Running  bool   `json:"running"`
	ExitCode int    `json:"exitCode"`
	Offset   int64  `json:"offset"`
	Data     []byte `json:"data"`
}

// SessionInfo names a session for its tab.
type SessionInfo struct {
	ID string `json:"id"`
	// Title is the beginning of the user's first message, or "".
	Title string `json:"title"`
	// Resumable is true when Claude Code has a conversation to resume.
	Resumable bool `json:"resumable"`
}

func init() {
	application.RegisterEvent[TermData](EventTermData)
	application.RegisterEvent[TermExit](EventTermExit)
}

func toTermState(s term.Snapshot) TermState {
	return TermState{Exists: s.Exists, Running: s.Running, ExitCode: s.ExitCode, Offset: s.Offset, Data: s.Data}
}

// TerminalService exposes the Claude Code sessions of topics. A session is
// known by its id: the topic's for its first one.
type TerminalService struct {
	garden     *garden.Garden
	sessions   *session.Service
	talk       *conversation.Service
	transcript func(claudeID string) claude.Transcript
}

// maxTermSize bounds sizes sent by the frontend.
const maxTermSize = 1000

// Sessions names the sessions of a topic, oldest first.
func (s *TerminalService) Sessions(ctx context.Context, topicID string) ([]SessionInfo, error) {
	all, err := s.garden.Sessions(ctx, topicID)
	if err != nil {
		return nil, err
	}
	out := []SessionInfo{}
	for _, ss := range all {
		out = append(out, SessionInfo{ID: ss.ID, Title: s.talk.Title(ctx, ss.ID), Resumable: s.transcript(ss.ClaudeSessionID) == claude.TranscriptResumable})
	}
	return out, nil
}

// Add gives a topic one more session, which the frontend then starts.
func (s *TerminalService) Add(ctx context.Context, topicID string) (string, error) {
	ss, err := s.garden.AddSession(ctx, topicID)
	return ss.ID, err
}

// Close ends a session and removes it from its topic. Claude Code keeps the
// conversation in its own history.
func (s *TerminalService) Close(ctx context.Context, sessionID string) error {
	if err := s.sessions.Close(ctx, sessionID); err != nil {
		return err
	}
	s.talk.Drop(sessionID)
	return nil
}

// Open starts (or resumes) a session if it is not running, and returns the
// terminal's state.
func (s *TerminalService) Open(ctx context.Context, sessionID string, cols, rows int) (TermState, error) {
	if !validSize(cols, rows) {
		return TermState{}, errors.New("invalid terminal size")
	}
	snap, err := s.sessions.Open(ctx, sessionID, uint16(cols), uint16(rows))
	return toTermState(snap), err
}

// OpenNew starts a new conversation in a session instead of resuming its own.
func (s *TerminalService) OpenNew(ctx context.Context, sessionID string, cols, rows int) (TermState, error) {
	if !validSize(cols, rows) {
		return TermState{}, errors.New("invalid terminal size")
	}
	snap, err := s.sessions.OpenNew(ctx, sessionID, uint16(cols), uint16(rows))
	return toTermState(snap), err
}

// Conversation returns what was said in a session, if it changed since that
// revision.
func (s *TerminalService) Conversation(ctx context.Context, sessionID string, revision int64) (conversation.View, error) {
	return s.talk.View(ctx, sessionID, revision)
}

// OpenFile opens a document shown in a session's conversation with its app, or
// shows it in the Finder. Nothing else can be opened.
func (s *TerminalService) OpenFile(sessionID, path string, reveal bool) error {
	return s.talk.OpenFile(sessionID, path, reveal)
}

// Decide answers a permission that a session's conversation shows. Claude goes
// on working when it is allowed, and is told the user refused otherwise.
func (s *TerminalService) Decide(ctx context.Context, sessionID, id string, allow bool) error {
	if err := s.talk.Decide(sessionID, id, allow); err != nil {
		return err
	}
	// As answering in the terminal.
	s.sessions.HookEvent(ctx, s.sessions.TopicOf(sessionID), sessionID, domain.InputTyping, domain.Helpers{})
	return nil
}

// Image returns an image shown in a session's conversation, as a data URL.
func (s *TerminalService) Image(sessionID, path string) (string, error) {
	b, mime, err := s.talk.Image(sessionID, path)
	if err != nil {
		return "", err
	}
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(b), nil
}

// Attach returns the terminal's state without starting anything.
func (s *TerminalService) Attach(sessionID string) TermState {
	return toTermState(s.sessions.Snapshot(sessionID))
}

// Input sends typed text to the terminal.
func (s *TerminalService) Input(ctx context.Context, sessionID, text string) error {
	return s.sessions.Input(ctx, sessionID, []byte(text))
}

// InputBinary sends raw bytes (base64 in JSON), e.g. some mouse reports.
func (s *TerminalService) InputBinary(ctx context.Context, sessionID string, data []byte) error {
	return s.sessions.Input(ctx, sessionID, data)
}

// Resize sets the terminal size.
func (s *TerminalService) Resize(sessionID string, cols, rows int) error {
	if !validSize(cols, rows) {
		return errors.New("invalid terminal size")
	}
	return s.sessions.Resize(sessionID, uint16(cols), uint16(rows))
}

// Stop ends a session's Claude Code process; the conversation can be resumed
// later.
func (s *TerminalService) Stop(sessionID string) {
	s.sessions.Stop(sessionID)
}

func validSize(cols, rows int) bool {
	return cols > 0 && rows > 0 && cols <= maxTermSize && rows <= maxTermSize
}
