package desktop

import (
	"context"
	"encoding/json"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/edouardpagnier/greenhouse/internal/gardener"
)

// Gardener events.
const (
	// EventGardenerSay carries a GardenerSay for the main window.
	EventGardenerSay = "gardener:say"
	// EventGardenerShortcut tells the gardener's window that the shortcut was
	// pressed again while it shows: it sends what was said, or closes.
	EventGardenerShortcut = "gardener:shortcut"
)

// GardenerSay is a message the gardener sends to a topic's Claude session.
// It never goes to the logs.
type GardenerSay struct {
	TopicID string `json:"topicId"`
	Message string `json:"message"`
}

func init() {
	application.RegisterEvent[GardenerSay](EventGardenerSay)
	application.RegisterEvent[application.Void](EventGardenerShortcut)
}

// toolRouter runs the tool calls of the tool server.
type toolRouter func(ctx context.Context, topicID, name string, args json.RawMessage) (string, error)

func (f toolRouter) Call(ctx context.Context, topicID, name string, args json.RawMessage) (string, error) {
	return f(ctx, topicID, name, args)
}

// GardenerService lets the user ask the gardener. What is asked and answered
// is sent to Anthropic through the user's Claude Code, and never logged.
type GardenerService struct {
	gardener *gardener.Service
}

// Ask has the gardener do what the user said or typed.
func (s *GardenerService) Ask(ctx context.Context, request string) (gardener.Reply, error) {
	return s.gardener.Ask(context.WithoutCancel(ctx), request)
}

// Undo takes back what the gardener did for a reply.
func (s *GardenerService) Undo(ctx context.Context, replyID string) (gardener.Reply, error) {
	return s.gardener.Undo(ctx, replyID)
}

// Harvest harvests a topic that the gardener proposed to harvest.
func (s *GardenerService) Harvest(ctx context.Context, replyID, topicID string) (gardener.Reply, error) {
	return s.gardener.ConfirmHarvest(ctx, replyID, topicID)
}
