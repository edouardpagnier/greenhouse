// Package remind decides when a topic deserves a notification, and sends
// them. The rules are pure: the fewer reminders, the more they are heeded.
package remind

import (
	"fmt"
	"time"

	"github.com/edouardpagnier/greenhouse/internal/domain"
	"github.com/edouardpagnier/greenhouse/internal/plant"
	"github.com/edouardpagnier/greenhouse/internal/prefs"
)

// Reason is why a topic deserves a reminder.
type Reason string

const (
	Waiting Reason = "waiting" // Claude needs an answer
	Done    Reason = "done"    // Claude finished a while ago, still unseen
	Wilting Reason = "wilting" // left aside, and urgent enough to say so
)

// Reminder is one topic's reason to notify.
type Reminder struct {
	Topic  domain.Topic
	Reason Reason
	// Key identifies the state being notified. As long as it does not
	// change, the user is not told again.
	Key string
	// Due is how the due date stands; it only matters for Wilting.
	Due Due
	// Cutting is the most urgent cutting of a wilting topic, when it is the
	// reason; nil otherwise.
	Cutting *domain.Cutting
}

// Due tells how a due date stands.
type Due string

const (
	DueNone     Due = ""
	DueLater    Due = "later"
	DueSoon     Due = "soon" // within two days
	DueToday    Due = "today"
	DueOverdue  Due = "overdue"
	dueSoonDays     = 2
)

// DueOn classifies a due date at time now, in now's time zone.
func DueOn(date *string, now time.Time) Due {
	if date == nil {
		return DueNone
	}
	today := now.Format(domain.DateLayout)
	switch { // YYYY-MM-DD sorts like dates
	case *date < today:
		return DueOverdue
	case *date == today:
		return DueToday
	case *date <= now.AddDate(0, 0, dueSoonDays).Format(domain.DateLayout):
		return DueSoon
	}
	return DueLater
}

// Check returns the reminder a topic deserves at time now, if any, whether or
// not it was already sent. foreground is the topic the user is looking at, or
// "".
func Check(t domain.Topic, now time.Time, foreground string, p prefs.Prefs) (Reminder, bool) {
	if t.Status != domain.StatusActive || t.IsDormant(now) || t.Resting(now) || t.ID == foreground {
		return Reminder{}, false
	}
	r := Reminder{Topic: t}
	switch t.ClaudeState {
	case domain.ClaudeWaitingInput:
		r.Reason = Waiting
	case domain.ClaudeDoneUnread:
		if now.Sub(eventTime(t)) >= time.Duration(p.DoneAfterMinutes)*time.Minute {
			r.Reason = Done
		}
	case domain.ClaudeRunning:
		return Reminder{}, false // the topic is moving forward
	}
	if r.Reason != "" {
		// A rest that ended makes the same state worth telling again.
		since := eventTime(t)
		if t.DormantUntil != nil && t.DormantUntil.After(since) {
			since = *t.DormantUntil
		}
		if m, ok := t.NextMorning(now.Location()); ok && !m.After(now) && m.After(since) {
			since = m
		}
		r.Key = fmt.Sprintf("%s:%d", r.Reason, since.UnixMilli())
		return r, true
	}

	// Wilting is first of all visible on the plant. It is only worth a
	// notification when the topic is urgent, and never when the user is
	// busy with another one.
	if foreground != "" || !plant.Of(t, now, p.Delays()).Wilting {
		return Reminder{}, false
	}
	r.Due = DueOn(t.DueDate, now)
	if t.HorizonAt(now) != domain.HorizonToday && (r.Due == DueNone || r.Due == DueLater) {
		return Reminder{}, false
	}
	r.Reason = Wilting
	due := r.Due
	if due == DueLater {
		due = DueNone
	}
	r.Key = fmt.Sprintf("%s:%d:%s", Wilting, plant.AsideSince(t, now).UnixMilli(), due)
	return r, true
}

func eventTime(t domain.Topic) time.Time {
	if t.LastClaudeEventAt == nil {
		return t.CreatedAt
	}
	return *t.LastClaudeEventAt
}
