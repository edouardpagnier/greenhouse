package desktop

import (
	"context"
	"encoding/base64"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/edouardpagnier/greenhouse/internal/conversation"
	"github.com/edouardpagnier/greenhouse/internal/topicfiles"
)

// EventFilesChanged carries the id of a topic whose files changed.
const EventFilesChanged = "files:changed"

func init() {
	application.RegisterEvent[string](EventFilesChanged)
}

// FilesService exposes the documents kept for each topic.
type FilesService struct {
	files *topicfiles.Service
}

// List returns the documents of a topic, latest first.
func (s *FilesService) List(ctx context.Context, topicID string) ([]topicfiles.File, error) {
	return s.files.List(ctx, topicID)
}

// Open opens a document of the topic with its app, or shows it in the Finder.
func (s *FilesService) Open(ctx context.Context, topicID, path string, reveal bool) error {
	return s.files.OpenFile(ctx, topicID, path, reveal)
}

// Remove takes a document out of the topic. The user's file stays.
func (s *FilesService) Remove(ctx context.Context, topicID, path string) error {
	return s.files.Remove(ctx, topicID, path)
}

// Image returns an image of the topic as a data URL.
func (s *FilesService) Image(ctx context.Context, topicID, path string) (string, error) {
	b, err := s.files.Image(ctx, topicID, path)
	if err != nil {
		return "", err
	}
	return "data:" + conversation.ImageType(path) + ";base64," + base64.StdEncoding.EncodeToString(b), nil
}
