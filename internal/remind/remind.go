package remind

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/edouardpagnier/greenhouse/internal/domain"
	"github.com/edouardpagnier/greenhouse/internal/garden"
)

// Message is a notification about one or more topics.
type Message struct {
	// ID is stable for a given topic: a newer message replaces the older.
	ID       string
	Title    string
	Body     string
	TopicIDs []string
}

// ErrUnavailable means notifications cannot be shown (not allowed by the
// user, or the app is not packaged).
var ErrUnavailable = errors.New("notifications are not available")

// Notifier shows messages.
type Notifier interface {
	Send(Message) error
}

// Scheduler sends the reminders that are due.
type Scheduler struct {
	Garden   *garden.Garden
	Notifier Notifier
	// Foreground returns the topic the user is looking at, or "".
	Foreground func() string
	Log        *slog.Logger
}

// Run checks every minute until ctx ends.
func (s *Scheduler) Run(ctx context.Context) {
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			if err := s.Tick(ctx); err != nil && ctx.Err() == nil && !errors.Is(err, ErrUnavailable) {
				s.Log.Warn("send reminders", "err", err)
			}
		}
	}
}

// Tick sends at most one message, covering every topic that has something
// new to say. What could not be shown (quiet hours, notifications off) is not
// marked as sent: it comes up later if it still holds.
func (s *Scheduler) Tick(ctx context.Context) error {
	now := s.Garden.Clock().Now()
	p := s.Garden.Prefs(ctx)
	if !p.Reminders {
		return nil
	}
	hs, err := s.Garden.Greenhouses(ctx)
	if err != nil {
		return err
	}
	silent := map[string]bool{}
	for _, h := range hs {
		if h.Schedule != nil {
			silent[h.ID] = !h.Schedule.Allows(now)
		} else {
			silent[h.ID] = p.Quiet(now)
		}
	}
	ts, cuttings, err := s.Garden.Urgency(ctx) // a topic is as urgent as its cuttings
	if err != nil {
		return err
	}
	foreground := s.Foreground()
	var due []Reminder
	for _, t := range ts {
		if silent[t.GreenhouseID] {
			continue
		}
		r, ok := Check(t, now, foreground, p)
		if ok && r.Reason == Wilting {
			if c, urgent := domain.Urgent(cuttings[t.ID]); urgent && c.NeedsAttention(now) {
				r.Cutting = &c
			}
		}
		if ok && (t.LastNotifiedKey == nil || *t.LastNotifiedKey != r.Key) {
			due = append(due, r)
		}
	}
	if len(due) == 0 {
		return nil
	}
	if err := s.Notifier.Send(compose(due)); err != nil {
		return err
	}
	for _, r := range due {
		if err := s.Garden.MarkNotified(ctx, r.Topic.ID, r.Key, string(r.Reason)); err != nil {
			return err
		}
	}
	return nil
}

// TopicMessageID is the ID of the messages about a single topic.
func TopicMessageID(topicID string) string { return "topic-" + topicID }

// maxTitles bounds the topics named in a grouped message.
const maxTitles = 3

func compose(rs []Reminder) Message {
	if len(rs) == 1 {
		r := rs[0]
		return Message{ID: TopicMessageID(r.Topic.ID), Title: r.Topic.Title, Body: body(r), TopicIDs: []string{r.Topic.ID}}
	}
	m := Message{ID: "group", Title: fmt.Sprintf("%d plants need you", len(rs))}
	var titles []string
	for _, reason := range []Reason{Waiting, Done, Wilting} { // most urgent first
		for _, r := range rs {
			if r.Reason == reason {
				m.TopicIDs = append(m.TopicIDs, r.Topic.ID)
				titles = append(titles, r.Topic.Title)
			}
		}
	}
	if more := len(titles) - maxTitles; more > 0 {
		titles = append(titles[:maxTitles], fmt.Sprintf("%d more", more))
	}
	m.Body = strings.Join(titles, ", ")
	return m
}

func body(r Reminder) string {
	switch r.Reason {
	case Waiting:
		return "Claude is waiting for your answer."
	case Done:
		return "Claude has finished. Have a look when you can."
	}
	const nudge = "This plant would enjoy a little attention."
	it, c := "It", r.Cutting
	if c != nil && c.DueDate != nil && r.Topic.DueDate != nil && *c.DueDate == *r.Topic.DueDate {
		it = "“" + c.Title + "”"
	}
	switch r.Due {
	case DueOverdue:
		return it + " was due " + shortDate(*r.Topic.DueDate) + ". " + nudge
	case DueToday:
		return it + " is due today. " + nudge
	case DueSoon:
		return it + " is due " + shortDate(*r.Topic.DueDate) + ". " + nudge
	}
	if c != nil {
		return "“" + c.Title + "” is waiting to be done. " + nudge
	}
	return nudge
}

func shortDate(date string) string {
	t, err := time.Parse(domain.DateLayout, date)
	if err != nil {
		return date
	}
	return t.Format("2 Jan")
}

// Choices offered on notifications.
const (
	SnoozeHalfHour = "snooze-30m"
	SnoozeHour     = "snooze-1h"
	Tomorrow       = "tomorrow" // plans the topic for tomorrow
)

// SnoozeUntil returns when a snooze chosen at time now ends.
func SnoozeUntil(choice string, now time.Time) (time.Time, bool) {
	switch choice {
	case SnoozeHalfHour:
		return now.Add(30 * time.Minute), true
	case SnoozeHour:
		return now.Add(time.Hour), true
	}
	return time.Time{}, false
}
