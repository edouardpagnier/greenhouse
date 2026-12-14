// Package domain holds Greenhouse's core types. It is pure: no I/O, no
// platform code, no UI framework.
package domain

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// Horizon is how soon a topic is meant to move forward.
type Horizon string

const (
	HorizonToday   Horizon = "today"
	HorizonWeek    Horizon = "week"
	HorizonMonth   Horizon = "month"
	HorizonSomeday Horizon = "someday"
)

// Horizons lists all horizons, from the most to the least urgent.
var Horizons = []Horizon{HorizonToday, HorizonWeek, HorizonMonth, HorizonSomeday}

// Valid reports whether h is a known horizon.
func (h Horizon) Valid() bool {
	switch h {
	case HorizonToday, HorizonWeek, HorizonMonth, HorizonSomeday:
		return true
	}
	return false
}

// Status is the lifecycle of a topic.
type Status string

const (
	StatusActive    Status = "active"
	StatusHarvested Status = "harvested" // done, kept in the herbarium
	StatusPurged    Status = "purged"    // removed from the herbarium, scratch folder deleted
)

// ClaudeState is the last known state of the topic's Claude Code session.
type ClaudeState string

const (
	ClaudeNone         ClaudeState = "none"          // no live session
	ClaudeRunning      ClaudeState = "running"       // Claude is working
	ClaudeDoneUnread   ClaudeState = "done_unread"   // Claude finished, not seen yet (bud)
	ClaudeWaitingInput ClaudeState = "waiting_input" // Claude needs an answer (bud)
	ClaudeIdle         ClaudeState = "idle"          // session open, nothing pending
)

// DateLayout is the storage and wire format of due dates (a calendar day,
// without time zone).
const DateLayout = "2006-01-02"

// MaxTitleLength bounds topic titles.
const MaxTitleLength = 200

// ErrNotFound is returned when a topic does not exist.
var ErrNotFound = errors.New("topic not found")

// Topic is a subject the user is working on, shown as a plant.
type Topic struct {
	ID           string
	GreenhouseID string
	Title        string
	Notes        string // markdown
	Horizon      Horizon
	DueDate      *string // YYYY-MM-DD
	// Folder is the working directory of the Claude session. Nil means the
	// topic's own scratch folder.
	Folder *string

	// ClaudeState is the most pressing state of the topic's sessions.
	ClaudeState ClaudeState

	LastUserActivityAt time.Time
	LastClaudeEventAt  *time.Time
	StaleAfterMinutes  *int // nil = default for the horizon
	// DormantUntil silences reminders for a short while.
	DormantUntil *time.Time
	// NextDate is the day the topic is planned for, YYYY-MM-DD. Nil = its
	// horizon. See HorizonAt.
	NextDate *string
	// PlannedAt is when the user last decided it.
	PlannedAt *time.Time

	Status      Status
	HarvestedAt *time.Time

	// Notification bookkeeping, so the same unchanged state is never
	// notified twice.
	LastNotifiedKey *string
	LastNotifiedAt  *time.Time

	CreatedAt time.Time
	UpdatedAt time.Time

	// MinutesUnread is read from the topic's meetings, never saved with it.
	MinutesUnread bool
}

// NormalizeTitle trims a title and checks it is usable.
func NormalizeTitle(s string) (string, error) {
	s = strings.Join(strings.Fields(s), " ")
	if s == "" {
		return "", errors.New("title is empty")
	}
	if len([]rune(s)) > MaxTitleLength {
		return "", fmt.Errorf("title is longer than %d characters", MaxTitleLength)
	}
	return s, nil
}

// ValidateDueDate checks a YYYY-MM-DD date.
func ValidateDueDate(s string) error {
	if _, err := time.Parse(DateLayout, s); err != nil {
		return fmt.Errorf("invalid due date %q: want YYYY-MM-DD", s)
	}
	return nil
}

// IsDormant reports whether the user silenced the topic at time now.
func (t Topic) IsDormant(now time.Time) bool {
	return t.DormantUntil != nil && now.Before(*t.DormantUntil)
}

// HasBud reports whether Claude has something for the user (finished, waiting
// for an answer, or minutes to read).
func (t Topic) HasBud() bool {
	return t.ClaudeState == ClaudeDoneUnread || t.ClaudeState == ClaudeWaitingInput || t.MinutesUnread
}

// Session is one of the Claude Code sessions of a topic, shown as a tab. The
// first one of a topic has the topic's id.
type Session struct {
	ID      string
	TopicID string
	// ClaudeSessionID is the id Claude Code knows the conversation by. It
	// changes when the conversation starts again.
	ClaudeSessionID string
	ClaudeState     ClaudeState
	CreatedAt       time.Time
}

// urgency orders states: the topic shows the most pressing of its sessions.
var urgency = map[ClaudeState]int{ClaudeNone: 0, ClaudeIdle: 1, ClaudeRunning: 2, ClaudeDoneUnread: 3, ClaudeWaitingInput: 4}

// TopicState is the state a topic shows for its sessions.
func TopicState(sessions []Session) ClaudeState {
	out := ClaudeNone
	for _, s := range sessions {
		if urgency[s.ClaudeState] > urgency[out] {
			out = s.ClaudeState
		}
	}
	return out
}
