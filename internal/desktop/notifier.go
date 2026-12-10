package desktop

import (
	"context"
	"log/slog"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"

	"github.com/edouardpagnier/greenhouse/internal/domain"
	"github.com/edouardpagnier/greenhouse/internal/garden"
	"github.com/edouardpagnier/greenhouse/internal/remind"
)

const (
	reminderCategory = "reminder"
	dataTopics       = "topics"
)

// notifier shows reminders as native notifications. The Wails service is
// driven directly instead of being registered with the app: it refuses to
// start outside an app bundle, which would keep the bare binary from running.
type notifier struct {
	svc    *notifications.NotificationService
	shell  *Shell
	garden *garden.Garden
	log    *slog.Logger
	ready  atomic.Bool
}

func newNotifier(shell *Shell, g *garden.Garden, log *slog.Logger) *notifier {
	return &notifier{svc: notifications.New(), shell: shell, garden: g, log: log}
}

// start asks for permission (macOS prompts the first time only). It waits for
// the user's answer: call it from its own goroutine, once the app runs.
func (n *notifier) start(ctx context.Context) {
	if err := n.svc.ServiceStartup(ctx, application.ServiceOptions{}); err != nil {
		n.log.Warn("reminders are off", "err", err)
		return
	}
	n.svc.OnNotificationResponse(func(r notifications.NotificationResult) {
		if r.Error != nil {
			n.log.Warn("notification response", "err", r.Error)
			return
		}
		go n.respond(r.Response) // called on the main thread, which windows need
	})
	err := n.svc.RegisterNotificationCategory(notifications.NotificationCategory{
		ID: reminderCategory,
		Actions: []notifications.NotificationAction{
			{ID: remind.SnoozeHalfHour, Title: "Remind me in 30 min"},
			{ID: remind.SnoozeHour, Title: "Remind me in 1 hour"},
			{ID: remind.Tomorrow, Title: "Tomorrow"},
		},
	})
	if err != nil {
		n.log.Warn("register notification buttons", "err", err)
	}
	n.ready.Store(true)
	ok, err := n.svc.RequestNotificationAuthorization()
	n.log.Info("notification permission", "granted", ok, "err", err)
}

// allowed reports whether macOS shows our notifications. It is checked every
// time: the user can change it in System Settings.
func (n *notifier) allowed() bool {
	if !n.ready.Load() {
		return false
	}
	ok, err := n.svc.CheckNotificationAuthorization()
	return ok && err == nil
}

// Send implements remind.Notifier.
func (n *notifier) Send(m remind.Message) error {
	if !n.allowed() {
		return remind.ErrUnavailable
	}
	return n.svc.SendNotificationWithActions(notifications.NotificationOptions{
		ID: m.ID, Title: m.Title, Body: m.Body, CategoryID: reminderCategory,
		Data: map[string]any{dataTopics: m.TopicIDs},
	})
}

// recordingFailed tells at once: the user believes the meeting is recorded.
func (n *notifier) recordingFailed(text string) {
	if !n.allowed() {
		return
	}
	err := n.svc.SendNotification(notifications.NotificationOptions{
		ID: "recording-failed", Title: "Meeting no longer recorded", Body: text,
	})
	if err != nil {
		n.log.Warn("notify about the recording", "err", err)
	}
}

// clear withdraws the notification about a topic the user is now looking at.
func (n *notifier) clear(topicID string) {
	if n.ready.Load() {
		_ = n.svc.RemoveDeliveredNotification(remind.TopicMessageID(topicID))
	}
}

// respond handles a click on a notification or on one of its buttons.
func (n *notifier) respond(r notifications.NotificationResponse) {
	ids := topicIDs(r.UserInfo)
	if r.ActionIdentifier == notifications.DefaultActionIdentifier {
		if len(ids) == 1 {
			n.shell.OpenTopic(ids[0])
		} else {
			n.shell.ShowMain()
		}
		return
	}
	if r.ActionIdentifier == remind.Tomorrow {
		for _, id := range ids {
			if _, err := n.garden.PlanNext(context.Background(), id, "tomorrow"); err != nil {
				n.log.Warn("plan from notification", "topic", id, "err", err)
			}
		}
		return
	}
	until, ok := remind.SnoozeUntil(r.ActionIdentifier, n.garden.Clock().Now())
	if !ok {
		return // dismissed
	}
	for _, id := range ids {
		if _, err := n.garden.Snooze(context.Background(), id, until); err != nil {
			n.log.Warn("snooze from notification", "topic", id, "err", err)
		}
	}
}

func topicIDs(data map[string]any) []string {
	var ids []string
	list, _ := data[dataTopics].([]any)
	for _, v := range list {
		if id, ok := v.(string); ok && domain.IsID(id) {
			ids = append(ids, id)
		}
	}
	return ids
}
