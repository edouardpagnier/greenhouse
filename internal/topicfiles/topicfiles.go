// Package topicfiles keeps the documents that Claude made or presented in a
// topic's sessions, across sessions. Those of temporary folders, which the
// system empties, are copied into Greenhouse's data; the others stay where
// they are. Removing one that Claude made puts it in the Trash; a file of the
// user that Claude changed only leaves the list.
package topicfiles

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/edouardpagnier/greenhouse/internal/clock"
	"github.com/edouardpagnier/greenhouse/internal/conversation"
	"github.com/edouardpagnier/greenhouse/internal/domain"
	"github.com/edouardpagnier/greenhouse/internal/store"
)

// MaxCopy bounds a copy. A larger file is listed, and kept only while the
// system keeps it.
const MaxCopy = 50 << 20

// maxImage bounds an image shown in the list.
const maxImage = 20 << 20

// Store is where the list is kept.
type Store interface {
	SaveTopicFile(ctx context.Context, f store.TopicFile) error
	TopicFiles(ctx context.Context, topicID string) ([]store.TopicFile, error)
}

// Service keeps the documents of topics.
type Service struct {
	Store Store
	// Dir returns the folder of a topic's copies.
	Dir func(topicID string) (string, error)
	// Scratch returns the folder Claude works in for a topic without one of
	// its own: what is there, Claude made.
	Scratch func(topicID string) (string, error)
	// Trash moves a file to the Trash.
	Trash func(path string) error
	Clock clock.Clock
	// Open opens a document with its app, or shows it in the Finder.
	Open func(path string, reveal bool) error
	// Temp tells a path in a temporary folder; conversation.InTemp when nil.
	Temp func(path string) bool
	// Changed is told when a topic's list changes. It may be nil.
	Changed func(topicID string)
	Log     *slog.Logger

	mu      sync.Mutex
	pending map[string][]conversation.Made // the latest of each topic, not taken yet
	busy    map[string]bool
	idle    sync.Cond
}

// File is a document of a topic, as the topic shows it.
type File struct {
	// Path is where Claude made it, which identifies it.
	Path string `json:"path"`
	Name string `json:"name"`
	// Kind is pdf, doc, sheet, slides, image, text, web or media.
	Kind     string `json:"kind"`
	Size     int64  `json:"size"`
	Modified int64  `json:"modified"`
	AddedAt  int64  `json:"addedAt"`
	// Copied when Greenhouse keeps a copy: the original was temporary.
	Copied bool `json:"copied"`
	// TooLarge for a temporary file that was too large to copy.
	TooLarge bool `json:"tooLarge"`
	// Gone when it is no longer on disk.
	Gone bool `json:"gone"`
	// Created when Claude made it: removing it deletes it.
	Created bool `json:"created"`
}

// ErrUnknown means that the topic does not have this file.
var ErrUnknown = errors.New("this file is not one of the topic's")

// Made takes the documents that a session of the topic made or presented. It
// does not wait: they are looked at in the background, the latest list first.
func (s *Service) Made(topicID string, made []conversation.Made) {
	if !domain.IsID(topicID) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pending == nil {
		s.pending, s.busy, s.idle.L = map[string][]conversation.Made{}, map[string]bool{}, &s.mu
	}
	s.pending[topicID] = made
	if s.busy[topicID] {
		return
	}
	s.busy[topicID] = true
	go s.work(topicID)
}

func (s *Service) work(topicID string) {
	for {
		s.mu.Lock()
		made, ok := s.pending[topicID]
		delete(s.pending, topicID)
		if !ok {
			delete(s.busy, topicID)
			s.idle.Broadcast()
			s.mu.Unlock()
			return
		}
		s.mu.Unlock()
		changed, err := s.collect(context.Background(), topicID, made)
		if err != nil && s.Log != nil {
			s.Log.Warn("keep the files of a topic", "err", err) // no path: it may say what the topic is about
		}
		if changed && s.Changed != nil {
			s.Changed(topicID)
		}
	}
}

// Wait returns once nothing is left to look at.
func (s *Service) Wait() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for len(s.busy) > 0 {
		s.idle.Wait()
	}
}

// collect adds or updates the documents. It reports whether the list changed.
func (s *Service) collect(ctx context.Context, topicID string, made []conversation.Made) (bool, error) {
	rows, err := s.Store.TopicFiles(ctx, topicID)
	if err != nil {
		return false, err
	}
	known := map[string]store.TopicFile{}
	for _, r := range rows {
		known[r.Path] = r
	}
	dir, err := s.Dir(topicID)
	if err != nil {
		return false, err
	}
	scratch := ""
	if s.Scratch != nil {
		scratch, _ = s.Scratch(topicID)
	}
	changed := false
	var errs []error
	for _, m := range made {
		p := m.Path
		f, ok := conversation.Document(p)
		if !ok || within(p, dir) {
			continue // not there yet, or gone: what is known stays
		}
		row, had := known[p]
		if had && row.Modified == f.Modified && (row.Removed || row.Created) {
			continue // the same, or removed by the user and unchanged
		}
		real, err := filepath.EvalSymlinks(p)
		if err != nil {
			continue
		}
		info, err := os.Stat(real)
		if err != nil {
			continue
		}
		if had && row.Modified == f.Modified {
			// Kept before Greenhouse told what Claude made.
			if row.Created = (scratch != "" && within(real, scratch)) || s.temp(p) || s.temp(real) || madeSince(info, m.Since); row.Created {
				if err := s.Store.SaveTopicFile(ctx, row); err != nil {
					errs = append(errs, err)
				}
			}
			continue
		}
		if !had {
			row = store.TopicFile{TopicID: topicID, Path: p, AddedAt: s.Clock.Now()}
		}
		row.Kind, row.Size, row.Modified, row.Removed = f.Kind, info.Size(), f.Modified, false
		temp := s.temp(p) || s.temp(real)
		if !row.Created {
			row.Created = temp || (scratch != "" && within(real, scratch)) || madeSince(info, m.Since)
		}
		if temp {
			if row.Copy == "" {
				row.Copy = copyName(p)
			}
			if info.Size() > MaxCopy {
				_ = os.Remove(filepath.Join(dir, row.Copy))
				row.Copy = ""
			} else if err := copyFile(real, dir, row.Copy); err != nil {
				errs = append(errs, err)
				continue
			}
		}
		if err := s.Store.SaveTopicFile(ctx, row); err != nil {
			errs = append(errs, err)
			continue
		}
		changed = true
	}
	return changed, errors.Join(errs...)
}

// List returns the documents of a topic, latest first.
func (s *Service) List(ctx context.Context, topicID string) ([]File, error) {
	if !domain.IsID(topicID) {
		return nil, errors.New("invalid topic id")
	}
	rows, err := s.Store.TopicFiles(ctx, topicID)
	if err != nil {
		return nil, err
	}
	out := []File{}
	for _, r := range rows {
		if r.Removed {
			continue
		}
		f := File{Path: r.Path, Name: filepath.Base(r.Path), Kind: r.Kind, Size: r.Size, Modified: r.Modified, AddedAt: r.AddedAt.UnixMilli(), Copied: r.Copy != "", Created: r.Created}
		f.TooLarge = !f.Copied && s.temp(r.Path)
		where, err := s.where(topicID, r)
		_, there := conversation.Document(where)
		f.Gone = err != nil || !there
		out = append(out, f)
	}
	return out, nil
}

// Remove takes a document out of the topic, and deletes Greenhouse's copy. One
// that Claude made goes to the Trash; a file of the user stays, and comes back
// if Claude changes it.
func (s *Service) Remove(ctx context.Context, topicID, path string) error {
	r, err := s.find(ctx, topicID, path)
	if err != nil {
		return err
	}
	if r.Created {
		if _, err := os.Lstat(r.Path); err == nil {
			if s.Trash == nil {
				return errors.New("files cannot be put in the Trash here")
			}
			if err := s.Trash(r.Path); err != nil {
				return err
			}
		}
	}
	if r.Copy != "" {
		dir, err := s.Dir(topicID)
		if err != nil {
			return err
		}
		if err := os.Remove(filepath.Join(dir, r.Copy)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		r.Copy = ""
	}
	r.Removed = true
	return s.Store.SaveTopicFile(ctx, r)
}

// OpenFile opens a document of the topic with its app, or shows it in the
// Finder. A copied one opens from its copy.
func (s *Service) OpenFile(ctx context.Context, topicID, path string, reveal bool) error {
	r, err := s.find(ctx, topicID, path)
	if err != nil {
		return err
	}
	where, err := s.where(topicID, r)
	if err != nil {
		return err
	}
	if _, ok := conversation.Document(where); !ok {
		return errors.New("the file is no longer there")
	}
	return s.Open(where, reveal)
}

// Image returns an image of the topic, to show it in the list.
func (s *Service) Image(ctx context.Context, topicID, path string) ([]byte, error) {
	r, err := s.find(ctx, topicID, path)
	if err != nil || r.Kind != "image" {
		return nil, ErrUnknown
	}
	where, err := s.where(topicID, r)
	if err != nil {
		return nil, err
	}
	if _, ok := conversation.Document(where); !ok {
		return nil, errors.New("the image is no longer there")
	}
	real, err := filepath.EvalSymlinks(where)
	if err != nil {
		return nil, err
	}
	if info, err := os.Stat(real); err != nil || info.Size() > maxImage {
		return nil, errors.New("the image is too large to show")
	}
	return os.ReadFile(real)
}

func (s *Service) find(ctx context.Context, topicID, path string) (store.TopicFile, error) {
	if !domain.IsID(topicID) {
		return store.TopicFile{}, errors.New("invalid topic id")
	}
	rows, err := s.Store.TopicFiles(ctx, topicID)
	if err != nil {
		return store.TopicFile{}, err
	}
	for _, r := range rows {
		if r.Path == path && !r.Removed {
			return r, nil
		}
	}
	return store.TopicFile{}, ErrUnknown
}

// where returns the file to open: the copy, if there is one.
func (s *Service) where(topicID string, r store.TopicFile) (string, error) {
	if r.Copy == "" {
		return r.Path, nil
	}
	dir, err := s.Dir(topicID)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, r.Copy), nil
}

func (s *Service) temp(path string) bool {
	if s.Temp != nil {
		return s.Temp(path)
	}
	return conversation.InTemp(path)
}

// madeSince tells a file created after the user's message that Claude
// answered with it: Claude made it.
func madeSince(info os.FileInfo, since time.Time) bool {
	if since.IsZero() {
		return false
	}
	at, ok := born(info)
	return ok && !at.Before(since.Add(-time.Second))
}

// copyName is the name of a copy: the file's own, after a part that tells
// apart files of the same name.
func copyName(path string) string {
	sum := sha256.Sum256([]byte(path))
	return hex.EncodeToString(sum[:6]) + "-" + filepath.Base(path)
}

// copyFile replaces dir/name with a private copy of src.
func copyFile(src, dir, name string) (err error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.CreateTemp(dir, ".copy-*") // created 0600
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = os.Remove(out.Name())
		}
	}()
	_, err = io.Copy(out, io.LimitReader(in, MaxCopy+1))
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(out.Name(), filepath.Join(dir, name))
}

// within tells a path inside dir.
func within(path, dir string) bool {
	return strings.HasPrefix(filepath.Clean(path)+"/", filepath.Clean(dir)+"/")
}
