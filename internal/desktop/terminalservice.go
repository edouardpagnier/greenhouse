package desktop

import (
	"context"
	"encoding/base64"
	"errors"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/edouardpagnier/greenhouse/internal/conversation"
	"github.com/edouardpagnier/greenhouse/internal/domain"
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
	TopicID string `json:"topicId"`
	// Offset is the absolute position of Data's first byte in the
	// terminal's output, so the frontend can drop what it already has.
	Offset int64  `json:"offset"`
	Data   []byte `json:"data"`
}

// TermExit reports that a topic's Claude Code process ended.
type TermExit struct {
	TopicID string `json:"topicId"`
	Code    int    `json:"code"`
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

func init() {
	application.RegisterEvent[TermData](EventTermData)
	application.RegisterEvent[TermExit](EventTermExit)
}

func toTermState(s term.Snapshot) TermState {
	return TermState{Exists: s.Exists, Running: s.Running, ExitCode: s.ExitCode, Offset: s.Offset, Data: s.Data}
}

// TerminalService exposes the topics' Claude Code terminals.
type TerminalService struct {
	sessions *session.Service
	talk     *conversation.Service
}

// maxTermSize bounds sizes sent by the frontend.
const maxTermSize = 1000

// Open starts (or resumes) the topic's Claude Code session if it is not
// running, and returns the terminal's state.
func (s *TerminalService) Open(ctx context.Context, topicID string, cols, rows int) (TermState, error) {
	if !validSize(cols, rows) {
		return TermState{}, errors.New("invalid terminal size")
	}
	snap, err := s.sessions.Open(ctx, topicID, uint16(cols), uint16(rows))
	return toTermState(snap), err
}

// OpenNew starts a new conversation instead of resuming the topic's.
func (s *TerminalService) OpenNew(ctx context.Context, topicID string, cols, rows int) (TermState, error) {
	if !validSize(cols, rows) {
		return TermState{}, errors.New("invalid terminal size")
	}
	snap, err := s.sessions.OpenNew(ctx, topicID, uint16(cols), uint16(rows))
	return toTermState(snap), err
}

// Conversation returns what was said in the topic's session, if it changed since
// that revision.
func (s *TerminalService) Conversation(ctx context.Context, topicID string, revision int64) (conversation.View, error) {
	return s.talk.View(ctx, topicID, revision)
}

// OpenFile opens a document shown in the topic's conversation with its app, or
// shows it in the Finder. Nothing else can be opened.
func (s *TerminalService) OpenFile(topicID, path string, reveal bool) error {
	return s.talk.OpenFile(topicID, path, reveal)
}

// Decide answers a permission that the topic's conversation shows. Claude goes
// on working when it is allowed, and is told the user refused otherwise.
func (s *TerminalService) Decide(ctx context.Context, topicID, id string, allow bool) error {
	if err := s.talk.Decide(topicID, id, allow); err != nil {
		return err
	}
	s.sessions.HookEvent(ctx, topicID, domain.InputTyping, domain.Helpers{}) // as answering in the terminal
	return nil
}

// Image returns an image shown in the topic's conversation, as a data URL.
func (s *TerminalService) Image(topicID, path string) (string, error) {
	b, mime, err := s.talk.Image(topicID, path)
	if err != nil {
		return "", err
	}
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(b), nil
}

// Attach returns the terminal's state without starting anything.
func (s *TerminalService) Attach(topicID string) TermState {
	return toTermState(s.sessions.Snapshot(topicID))
}

// Input sends typed text to the terminal.
func (s *TerminalService) Input(ctx context.Context, topicID, text string) error {
	return s.sessions.Input(ctx, topicID, []byte(text))
}

// InputBinary sends raw bytes (base64 in JSON), e.g. some mouse reports.
func (s *TerminalService) InputBinary(ctx context.Context, topicID string, data []byte) error {
	return s.sessions.Input(ctx, topicID, data)
}

// Resize sets the terminal size.
func (s *TerminalService) Resize(topicID string, cols, rows int) error {
	if !validSize(cols, rows) {
		return errors.New("invalid terminal size")
	}
	return s.sessions.Resize(topicID, uint16(cols), uint16(rows))
}

// Stop ends the topic's Claude Code process; the conversation can be
// resumed later.
func (s *TerminalService) Stop(topicID string) {
	s.sessions.Stop(topicID)
}

func validSize(cols, rows int) bool {
	return cols > 0 && rows > 0 && cols <= maxTermSize && rows <= maxTermSize
}
