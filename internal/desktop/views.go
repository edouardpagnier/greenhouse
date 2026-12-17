package desktop

import (
	"time"

	"github.com/edouardpagnier/greenhouse/internal/domain"
	"github.com/edouardpagnier/greenhouse/internal/plant"
)

// TopicView is what the frontend receives for a topic. Times are Unix
// milliseconds (0 = unset) to keep the TypeScript side simple.
type TopicView struct {
	ID           string `json:"id"`
	GreenhouseID string `json:"greenhouseId"`
	Title        string `json:"title"`
	Notes        string `json:"notes"`
	// Horizon is when to work on it, seen from now.
	Horizon string `json:"horizon"`
	// Next is the day it is planned for, or "" unless still to come.
	Next string `json:"next"`
	// Late when it was planned for an earlier day.
	Late bool `json:"late"`
	// DueDate is YYYY-MM-DD, or "" when unset.
	DueDate string `json:"dueDate"`
	// Folder is the chosen working directory, or "" for the scratch folder.
	Folder string `json:"folder"`

	// ClaudeState is the most pressing of the sessions'.
	ClaudeState string `json:"claudeState"`
	// Sessions are the topic's Claude Code sessions, oldest first. The first
	// one has the topic's id. It is empty before the first one starts.
	Sessions []SessionView `json:"sessions"`
	// Helpers is how many subagents work for Claude, in all sessions.
	Helpers int `json:"helpers"`

	LastUserActivityAt int64 `json:"lastUserActivityAt"`
	LastClaudeEventAt  int64 `json:"lastClaudeEventAt"`
	// StaleAfterMinutes is 0 when the horizon default applies.
	StaleAfterMinutes int `json:"staleAfterMinutes"`

	Status      string `json:"status"`
	HarvestedAt int64  `json:"harvestedAt"`
	CreatedAt   int64  `json:"createdAt"`
	UpdatedAt   int64  `json:"updatedAt"`

	// Derived state.
	Bud bool `json:"bud"`
	// MinutesReady when there are minutes to read.
	MinutesReady bool `json:"minutesReady"`
	// Size is the growth stage: sprout, young, plant, shrub or tree.
	Size string `json:"size"`
	// Vigor goes from 1 (just tended) down to 0.15.
	Vigor   float64 `json:"vigor"`
	Wilting bool    `json:"wilting"`
	// Cutting is the most urgent cutting still to do, or nil. Horizon, Next,
	// Late and the plant take the urgency of the open cuttings; DueDate is the
	// topic's own.
	Cutting *CuttingView `json:"cutting"`
	// OpenCuttings is how many cuttings are still to do.
	OpenCuttings int `json:"openCuttings"`
}

// CuttingView is a small task inside a topic.
type CuttingView struct {
	ID      string `json:"id"`
	TopicID string `json:"topicId"`
	Title   string `json:"title"`
	// Next and Due are YYYY-MM-DD, or "".
	Next string `json:"next"`
	Due  string `json:"due"`
	Done bool   `json:"done"`
	// Now when its day, or the notice before its due date, has come.
	Now bool `json:"now"`
}

func toCuttingView(c domain.Cutting, now time.Time) CuttingView {
	v := CuttingView{ID: c.ID, TopicID: c.TopicID, Title: c.Title, Done: !c.Open(), Now: c.NeedsAttention(now)}
	if c.NextDate != nil {
		v.Next = *c.NextDate
	}
	if c.DueDate != nil {
		v.Due = *c.DueDate
	}
	return v
}

// TopicPatch is a partial update sent by the frontend. Absent (null) fields
// are left untouched.
type TopicPatch struct {
	Title *string `json:"title,omitempty"`
	Notes *string `json:"notes,omitempty"`
	// DueDate: "" clears it.
	DueDate *string `json:"dueDate,omitempty"`
	// Folder: "" switches back to the scratch folder.
	Folder *string `json:"folder,omitempty"`
	// StaleAfterMinutes: 0 resets to the horizon default.
	StaleAfterMinutes *int `json:"staleAfterMinutes,omitempty"`
	// GreenhouseID moves the topic.
	GreenhouseID *string `json:"greenhouseId,omitempty"`
}

// toView shows a topic. cuttings are its open ones.
func toView(raw domain.Topic, cuttings []domain.Cutting, now time.Time, delays plant.Delays) TopicView {
	t := raw
	if raw.Status == domain.StatusActive {
		t = raw.WithCuttings(cuttings, now)
	}
	p := plant.Of(t, now, delays)
	v := TopicView{
		ID:                 t.ID,
		GreenhouseID:       t.GreenhouseID,
		Title:              t.Title,
		Notes:              t.Notes,
		Horizon:            string(t.HorizonAt(now)),
		Next:               t.NextIn(now),
		Late:               t.NextDate != nil && *t.NextDate < domain.Day(now),
		ClaudeState:        string(t.ClaudeState),
		Sessions:           []SessionView{},
		LastUserActivityAt: t.LastUserActivityAt.UnixMilli(),
		LastClaudeEventAt:  ms(t.LastClaudeEventAt),
		Status:             string(t.Status),
		HarvestedAt:        ms(t.HarvestedAt),
		CreatedAt:          t.CreatedAt.UnixMilli(),
		UpdatedAt:          t.UpdatedAt.UnixMilli(),
		Bud:                t.HasBud(),
		MinutesReady:       t.MinutesUnread,
		Size:               string(p.Size),
		Vigor:              p.Vigor,
		Wilting:            p.Wilting,
	}
	if raw.DueDate != nil {
		v.DueDate = *raw.DueDate
	}
	if c, ok := domain.Urgent(cuttings); ok {
		cv := toCuttingView(c, now)
		v.Cutting, v.OpenCuttings = &cv, len(cuttings)
	}
	if t.Folder != nil {
		v.Folder = *t.Folder
	}
	if t.StaleAfterMinutes != nil {
		v.StaleAfterMinutes = *t.StaleAfterMinutes
	}
	return v
}

func toViews(ts []domain.Topic, cuttings map[string][]domain.Cutting, now time.Time, delays plant.Delays) []TopicView {
	out := make([]TopicView, 0, len(ts))
	for _, t := range ts {
		out = append(out, toView(t, cuttings[t.ID], now, delays))
	}
	return out
}

func ms(t *time.Time) int64 {
	if t == nil {
		return 0
	}
	return t.UnixMilli()
}

// SessionView is one of a topic's Claude Code sessions, shown as a tab.
type SessionView struct {
	ID          string `json:"id"`
	ClaudeState string `json:"claudeState"`
	// Helpers is how many subagents work for Claude in this session.
	Helpers int `json:"helpers"`
}
