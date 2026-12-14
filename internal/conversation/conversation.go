package conversation

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"
	"slices"
	"strings"
	"sync"

	"github.com/edouardpagnier/greenhouse/internal/domain"
)

// maxItems bounds what is shown of a long conversation.
const maxItems = 300

// View is a conversation as it is now.
type View struct {
	// Revision changes with the rest. Asked again with the same one, only
	// Revision is filled.
	Revision int64  `json:"revision"`
	Items    []Item `json:"items"`
	// Live is the message that Claude is writing, or "".
	Live string `json:"live"`
	// Cut when the beginning is left out.
	Cut bool `json:"cut"`
	// Unreadable when Claude Code's file is not understood.
	Unreadable bool `json:"unreadable"`
	// Asks are the permissions waiting for the user.
	Asks []Ask `json:"asks"`
}

// Service reads the conversations of sessions. A session is Greenhouse's: a
// topic may have several. Its id is the topic's for the first one.
type Service struct {
	// Session returns the id that Claude Code knows a session by, or "".
	Session func(ctx context.Context, sessionID string) (string, error)
	// File returns where Claude Code keeps a conversation, or "".
	File func(claudeID string) string
	// Home is the user's folder, for paths that start with ~.
	Home string
	// Open opens a document with its app, or shows it in the Finder.
	Open func(path string, reveal bool) error
	// Made receives the documents that Claude wrote or presented in a
	// session, all of them each time the conversation goes on. It must not
	// wait, and may be nil.
	Made func(sessionID string, made []Made)
	// Describe shows the permissions of Greenhouse's own tools. ok is false for
	// others. It may be nil.
	Describe func(ctx context.Context, topicID string, p domain.Permission) (a Ask, ok bool)

	mu     sync.Mutex
	last   int64
	topics map[string]*topic
}

type topic struct {
	session  string
	path     string
	offset   int64
	parser   *parser
	revision int64
	live     live
	offered  map[string]bool // documents shown, which may be opened
	asks     []*pending
	reported int64 // offset when the documents were last passed to Made
}

type live struct {
	id    string
	parts map[int]string
}

func (l live) text() string {
	var b strings.Builder
	for i := 0; ; i++ {
		part, ok := l.parts[i]
		if !ok { // the others wait for it
			return strings.TrimSpace(b.String())
		}
		b.WriteString(part)
	}
}

// View returns the session's conversation, if it is not at that revision.
func (s *Service) View(ctx context.Context, sessionID string, revision int64) (View, error) {
	if !domain.IsID(sessionID) {
		return View{}, errors.New("invalid topic id")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	t, err := s.sync(ctx, sessionID)
	if err != nil {
		return View{}, err
	}
	if t.revision == revision {
		return View{Revision: revision}, nil
	}
	v := View{Revision: t.revision, Live: t.writing(), Items: []Item{}, Asks: []Ask{}, Unreadable: t.parser.messages > 3 && len(t.parser.items) == 0}
	for _, w := range t.asks {
		v.Asks = append(v.Asks, w.Ask)
	}
	items := t.parser.items
	if len(items) > maxItems {
		items, v.Cut = items[len(items)-maxItems:], true
	}
	for _, i := range items {
		i.Steps = slices.Clone(i.Steps)
		for _, p := range i.paths {
			if f, ok := document(p); ok && len(i.Files) < maxFiles {
				i.Files = append(i.Files, f)
				t.offered[p] = true
			}
		}
		i.paths = nil
		v.Items = append(v.Items, i)
	}
	return v, nil
}

// sync reads what was added to a session's conversation. s.mu must be held.
func (s *Service) sync(ctx context.Context, sessionID string) (*topic, error) {
	id, err := s.Session(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	t := s.topic(sessionID)
	if t.session != id {
		if t.session != "" {
			t.live = live{}
		}
		t.session, t.path = id, ""
		s.reset(t)
	}
	if err := s.read(t); err != nil {
		return nil, err
	}
	s.report(sessionID, t)
	return t, nil
}

// maxTitle bounds a session's title, in characters.
const maxTitle = 40

// Title returns the beginning of the user's first message in a session, or "".
func (s *Service) Title(ctx context.Context, sessionID string) string {
	if !domain.IsID(sessionID) {
		return ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	t, err := s.sync(ctx, sessionID)
	if err != nil {
		return ""
	}
	for _, i := range t.parser.items {
		if i.Kind == You {
			title := strings.Join(strings.Fields(i.Text), " ")
			if r := []rune(title); len(r) > maxTitle {
				title = strings.TrimSpace(string(r[:maxTitle-1])) + "…"
			}
			return title
		}
	}
	return ""
}

// Drop forgets a session that was closed.
func (s *Service) Drop(sessionID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.topics, sessionID)
}

// OpenFile opens a document that the conversation of the topic shows, with its
// app or in the Finder. Nothing else is opened.
func (s *Service) OpenFile(sessionID, path string, reveal bool) error {
	s.mu.Lock()
	ok := s.topic(sessionID).offered[path]
	s.mu.Unlock()
	if !ok {
		return ErrNotOffered
	}
	if _, ok := document(path); !ok {
		return errors.New("the file is no longer there")
	}
	return s.Open(path, reveal)
}

// Writing adds a part of the message that Claude is writing. Parts may come in
// any order.
func (s *Service) Writing(sessionID string, m domain.LiveText) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t := s.topic(sessionID)
	if t.live.id != m.MessageID {
		t.live = live{id: m.MessageID, parts: map[int]string{}}
	}
	t.live.parts[m.Index] = m.Text
	s.changed(t)
}

// Quiet forgets the message being written: another turn starts, or the session
// ended.
func (s *Service) Quiet(sessionID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if t := s.topic(sessionID); t.live.id != "" {
		t.live = live{}
		s.changed(t)
	}
}

// topic returns what is known of a topic. s.mu must be held, as below.
func (s *Service) topic(id string) *topic {
	if s.topics == nil {
		s.topics = map[string]*topic{}
	}
	if s.topics[id] == nil {
		s.topics[id] = &topic{}
		s.reset(s.topics[id])
	}
	return s.topics[id]
}

func (s *Service) changed(t *topic) {
	s.last++
	t.revision = s.last
}

func (s *Service) reset(t *topic) {
	t.offset, t.parser, t.offered, t.reported = 0, newParser(s.Home), map[string]bool{}, 0
	s.changed(t)
}

// read takes in the lines added to the file.
func (s *Service) read(t *topic) error {
	if t.session == "" {
		return nil
	}
	if t.path == "" {
		if t.path = s.File(t.session); t.path == "" {
			return nil // nothing said yet
		}
	}
	f, err := os.Open(t.path)
	if errors.Is(err, os.ErrNotExist) {
		t.path = ""
		s.reset(t)
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.Size() == t.offset {
		return err
	}
	if info.Size() < t.offset {
		s.reset(t)
	}
	if _, err := f.Seek(t.offset, io.SeekStart); err != nil {
		return err
	}
	r := bufio.NewReaderSize(f, 1<<16)
	for {
		line, err := r.ReadBytes('\n')
		if err == io.EOF {
			break // a line being written is read next time
		}
		if err != nil {
			return err
		}
		t.offset += int64(len(line))
		t.parser.line(line)
		s.changed(t)
	}
	return nil
}

// Refresh reads what was added to the session's conversation, so that the
// documents in it are kept even when nobody looks at it.
func (s *Service) Refresh(ctx context.Context, sessionID string) error {
	_, err := s.View(ctx, sessionID, -1)
	return err
}

// report passes the documents to Made when the conversation went on: a file
// may only be there once the tool ran. s.mu must be held.
func (s *Service) report(sessionID string, t *topic) {
	if s.Made == nil || t.reported == t.offset || len(t.parser.made) == 0 {
		return
	}
	t.reported = t.offset
	s.Made(sessionID, slices.Clone(t.parser.made)) // it must not wait
}

// writing returns the message being written, unless it is already in the file.
func (t *topic) writing() string {
	text, seen := t.live.text(), 0
	for _, i := range slices.Backward(t.parser.items) {
		if i.Kind != Claude {
			continue
		}
		if strings.HasPrefix(i.Text, text) {
			return ""
		}
		if seen++; seen == 3 {
			break
		}
	}
	return text
}
