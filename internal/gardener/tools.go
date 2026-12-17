package gardener

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/edouardpagnier/greenhouse/internal/domain"
	"github.com/edouardpagnier/greenhouse/internal/garden"
	"github.com/edouardpagnier/greenhouse/internal/minutes"
)

// ToolDefs are the gardener's tools. They reach every topic; only the
// gardener's own Claude Code, run by Greenhouse, holds the token they need.
var ToolDefs = []minutes.ToolDef{
	tool("list_greenhouses", "Lists the greenhouses: groups of topics, such as work or home.", `{}`, nil),
	tool("list_topics", "Lists the growing topics, with their id, greenhouse, when they are planned (next) and due, and what Claude waits for there.", `{}`, nil),
	tool("read_topic", "Returns a topic: its notes, plan, due date and meetings.", `{"topic_id":{"type":"string"}}`, []string{"topic_id"}),
	tool("plant_topic", "Plants a new topic. next is when the user works on it: today (the default), tomorrow, week, month, someday or YYYY-MM-DD. due is a deadline, YYYY-MM-DD. greenhouse_id defaults to the last one used.",
		`{"title":{"type":"string"},"greenhouse_id":{"type":"string"},"next":{"type":"string"},"due":{"type":"string"},"notes":{"type":"string"}}`, []string{"title"}),
	tool("update_topic", "Changes a topic: only the fields given. due is YYYY-MM-DD, or empty to remove it. next is today, tomorrow, week, month, someday or YYYY-MM-DD. add_to_notes is appended to its notes.",
		`{"topic_id":{"type":"string"},"title":{"type":"string"},"due":{"type":"string"},"next":{"type":"string"},"greenhouse_id":{"type":"string"},"add_to_notes":{"type":"string"}}`, []string{"topic_id"}),
	tool("add_cutting", "Adds a cutting to a topic: a small task inside it, such as an action from a meeting, with no session of its own. next is when to do it: today, tomorrow or YYYY-MM-DD. due is a deadline, YYYY-MM-DD. The topic becomes as urgent as its most urgent cutting.",
		`{"topic_id":{"type":"string"},"title":{"type":"string"},"next":{"type":"string"},"due":{"type":"string"}}`, []string{"topic_id", "title"}),
	tool("update_cutting", "Changes a cutting: only the fields given. next and due as for add_cutting, empty to remove them. done true marks it done, false to do again. read_topic gives the cutting ids.",
		`{"cutting_id":{"type":"string"},"title":{"type":"string"},"next":{"type":"string"},"due":{"type":"string"},"done":{"type":"boolean"}}`, []string{"cutting_id"}),
	tool("done_for_today", "The user is done with a topic for today: it comes back on its next working day.", `{"topic_id":{"type":"string"}}`, []string{"topic_id"}),
	tool("harvest_topic", "Proposes to harvest a topic, that is mark it as finished. The user confirms it in Greenhouse.", `{"topic_id":{"type":"string"}}`, []string{"topic_id"}),
	tool("open_topic", "Shows a topic in Greenhouse's main window.", `{"topic_id":{"type":"string"}}`, []string{"topic_id"}),
	tool("message_session", "Sends a message to the Claude session of a topic, as if the user typed it there, and shows the topic. Only when the user asks to tell that session something: pass their words faithfully.",
		`{"topic_id":{"type":"string"},"message":{"type":"string"}}`, []string{"topic_id", "message"}),
	tool("list_meetings", "Lists the recorded meetings of a topic.", `{"topic_id":{"type":"string"}}`, []string{"topic_id"}),
	tool("read_minutes", "Returns the minutes of a meeting.", `{"topic_id":{"type":"string"},"meeting_id":{"type":"string"}}`, []string{"topic_id", "meeting_id"}),
	tool("edit_minutes", "Replaces the minutes of a meeting with a new version. Read them first and give every field, changed or not. Keep their language, and never invent what was not said.",
		`{"topic_id":{"type":"string"},"meeting_id":{"type":"string"},"participants":{"type":"array","items":{"type":"string"}},"summary":{"type":"string"},"decisions":{"type":"array","items":{"type":"string"}},"actions":{"type":"array","items":{"type":"object","additionalProperties":false,"required":["task","owner","due"],"properties":{"task":{"type":"string"},"owner":{"type":"string"},"due":{"type":"string"}}}}}`,
		[]string{"topic_id", "meeting_id", "participants", "summary", "decisions", "actions"}),
}

func tool(name, description, properties string, required []string) minutes.ToolDef {
	if required == nil {
		required = []string{}
	}
	req, _ := json.Marshal(required)
	return minutes.ToolDef{Name: name, Description: description,
		InputSchema: json.RawMessage(`{"type":"object","additionalProperties":false,"required":` + string(req) + `,"properties":` + properties + `}`)}
}

type args struct {
	TopicID      string  `json:"topic_id"`
	Title        *string `json:"title"`
	GreenhouseID *string `json:"greenhouse_id"`
	Next         *string `json:"next"`
	Due          *string `json:"due"`
	Notes        *string `json:"notes"`
	AddToNotes   *string `json:"add_to_notes"`
	Message      string  `json:"message"`
	MeetingID    string  `json:"meeting_id"`
	CuttingID    string  `json:"cutting_id"`
	Done         *bool   `json:"done"`
}

// maxMessage bounds what goes to a session.
const maxMessage = 4000

// call runs one of the gardener's tools for the request in progress.
func (s *Service) call(ctx context.Context, r *run, name string, raw json.RawMessage) (string, error) {
	var a args
	if len(raw) > 0 && json.Unmarshal(raw, &a) != nil {
		return "", errors.New("the arguments are not as described")
	}
	switch name {
	case "list_greenhouses":
		hs, err := s.Garden.Greenhouses(ctx)
		if err != nil {
			return "", err
		}
		var b strings.Builder
		for _, h := range hs {
			fmt.Fprintf(&b, "- greenhouse_id: %s, name: %s\n", h.ID, oneLine(h.Name))
		}
		return b.String(), nil
	case "list_topics":
		return s.topics(ctx)
	case "update_cutting":
		return s.updateCutting(ctx, r, a)
	case "list_meetings", "read_minutes":
		t, err := s.topic(ctx, a.TopicID)
		if err != nil {
			return "", err
		}
		return s.Minutes.Call(ctx, t.ID, name, raw)
	}
	t, err := s.topic(ctx, a.TopicID)
	if name != "plant_topic" && err != nil {
		return "", err
	}
	switch name {
	case "read_topic":
		return s.describe(ctx, t)
	case "plant_topic":
		return s.plant(ctx, r, a)
	case "update_topic":
		return s.update(ctx, r, t, a)
	case "add_cutting":
		c, err := s.Garden.AddCutting(ctx, t.ID, day(a.Title), day(a.Next), day(a.Due))
		if err != nil {
			return "", err
		}
		r.change(fmt.Sprintf("Added “%s” to “%s”%s", c.Title, t.Title, cuttingDates(c, s.now())), func(ctx context.Context) error {
			return s.Garden.RemoveCutting(ctx, c.ID)
		})
		return "Added, cutting_id: " + c.ID, nil
	case "done_for_today":
		after, err := s.Garden.DoneForToday(ctx, t.ID)
		if err != nil {
			return "", err
		}
		r.change(fmt.Sprintf("“%s” is done for today, back %s", after.Title, nextLabel(after, s.now())), func(ctx context.Context) error {
			_, err := s.Garden.Restore(ctx, t)
			return err
		})
		return "Done.", nil
	case "harvest_topic":
		r.propose(t)
		return "The user is asked to confirm it in Greenhouse.", nil
	case "open_topic":
		s.Open(t.ID)
		r.note(fmt.Sprintf("Opened “%s”", t.Title))
		return "Shown.", nil
	case "message_session":
		msg := strings.TrimSpace(a.Message)
		if msg == "" || len(msg) > maxMessage {
			return "", errors.New("give a message, of at most 4000 bytes")
		}
		s.Say(t.ID, msg)
		r.note(fmt.Sprintf("Told the session of “%s”: %s", t.Title, cut(msg, 120)))
		return "Sent: the user sees the session answer.", nil
	case "edit_minutes":
		var m map[string]json.RawMessage
		_ = json.Unmarshal(raw, &m)
		delete(m, "topic_id")
		inner, _ := json.Marshal(m)
		out, err := s.Minutes.Call(ctx, t.ID, minutes.ToolEdit, inner)
		if err != nil {
			return "", err
		}
		meeting := a.MeetingID
		r.change(fmt.Sprintf("Changed the minutes of a meeting of “%s”", t.Title), func(ctx context.Context) error {
			return s.Store.UndoMinutes(ctx, meeting)
		})
		return out, nil
	}
	return "", minutes.ErrUnknownTool
}

// topic returns a growing topic.
func (s *Service) topic(ctx context.Context, id string) (domain.Topic, error) {
	if !domain.IsID(id) {
		return domain.Topic{}, errors.New("give the topic_id of a topic: list them first")
	}
	t, err := s.Garden.Get(ctx, id)
	if err != nil || t.Status != domain.StatusActive {
		return domain.Topic{}, errors.New("no growing topic has this id")
	}
	return t, nil
}

func (s *Service) plant(ctx context.Context, r *run, a args) (string, error) {
	if a.Title == nil {
		return "", errors.New("give a title")
	}
	gh := ""
	if a.GreenhouseID != nil {
		gh = *a.GreenhouseID
	}
	t, err := s.Garden.PlantIn(ctx, gh, *a.Title, domain.HorizonToday)
	if err != nil {
		return "", err
	}
	r.change(fmt.Sprintf("Planted “%s”", t.Title), func(ctx context.Context) error {
		if _, err := s.Garden.Harvest(ctx, t.ID); err != nil {
			return err
		}
		return s.Garden.Purge(ctx, t.ID)
	})
	before := t
	a.TopicID, a.Title, a.GreenhouseID, a.AddToNotes = t.ID, nil, nil, a.Notes
	if a.Next != nil || a.Due != nil || a.AddToNotes != nil {
		if _, err := s.apply(ctx, before, a); err != nil {
			return fmt.Sprintf("Planted with topic_id %s, but: %v", t.ID, err), nil
		}
		after, _ := s.Garden.Get(ctx, t.ID)
		r.amend(details(before, after, s.now()))
	}
	return "Planted, topic_id: " + t.ID, nil
}

func (s *Service) update(ctx context.Context, r *run, t domain.Topic, a args) (string, error) {
	after, err := s.apply(ctx, t, a)
	if err != nil {
		return "", err
	}
	what := details(t, after, s.now())
	if what == "" {
		return "Nothing changed.", nil
	}
	r.change(fmt.Sprintf("“%s”: %s", after.Title, what), func(ctx context.Context) error {
		_, err := s.Garden.Restore(ctx, t)
		return err
	})
	return "Changed.", nil
}

// apply changes a topic. Planning comes last: the due date may move it.
func (s *Service) apply(ctx context.Context, t domain.Topic, a args) (domain.Topic, error) {
	var p garden.Patch
	p.Title, p.GreenhouseID, p.DueDate = a.Title, a.GreenhouseID, a.Due
	if a.AddToNotes != nil && strings.TrimSpace(*a.AddToNotes) != "" {
		notes := strings.TrimSpace(*a.AddToNotes)
		if t.Notes != "" {
			notes = strings.TrimRight(t.Notes, "\n") + "\n\n" + notes
		}
		p.Notes = &notes
	}
	after := t
	var err error
	if p != (garden.Patch{}) {
		if after, err = s.Garden.Update(ctx, t.ID, p); err != nil {
			return t, err
		}
	}
	if a.Next != nil && *a.Next != "" {
		if after, err = s.Garden.PlanNext(ctx, t.ID, *a.Next); err != nil {
			if _, rerr := s.Garden.Restore(ctx, t); rerr != nil {
				err = errors.Join(err, rerr)
			}
			return t, err
		}
	}
	return after, nil
}

// details says what changed, for the user.
func details(before, after domain.Topic, now time.Time) string {
	var out []string
	if before.Title != after.Title {
		out = append(out, "renamed")
	}
	if day(before.DueDate) != day(after.DueDate) {
		if after.DueDate == nil {
			out = append(out, "no due date")
		} else {
			out = append(out, "due "+dayLabel(*after.DueDate, now))
		}
	}
	if nextLabel(before, now) != nextLabel(after, now) {
		out = append(out, "next "+nextLabel(after, now))
	}
	if before.GreenhouseID != after.GreenhouseID {
		out = append(out, "moved to another greenhouse")
	}
	if before.Notes != after.Notes {
		out = append(out, "notes added")
	}
	return strings.Join(out, ", ")
}

func day(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// nextLabel says when the topic is planned.
func nextLabel(t domain.Topic, now time.Time) string {
	n := t.NextIn(now)
	if d, err := time.Parse(domain.DateLayout, n); err == nil {
		return dayLabel(d.Format(domain.DateLayout), now)
	}
	return n
}

func dayLabel(d string, now time.Time) string {
	switch d {
	case domain.Day(now):
		return "today"
	case domain.Day(now.AddDate(0, 0, 1)):
		return "tomorrow"
	}
	if t, err := time.Parse(domain.DateLayout, d); err == nil {
		return t.Format("Mon 2 Jan")
	}
	return d
}

// topics lists the growing topics, for Claude.
func (s *Service) topics(ctx context.Context) (string, error) {
	ts, err := s.Garden.Active(ctx)
	if err != nil {
		return "", err
	}
	cuttings, err := s.Garden.OpenCuttings(ctx)
	if err != nil {
		return "", err
	}
	hs, _ := s.Garden.Greenhouses(ctx)
	names := map[string]string{}
	for _, h := range hs {
		names[h.ID] = h.Name
	}
	now := s.now()
	waits := map[domain.ClaudeState]string{domain.ClaudeWaitingInput: "Claude waits for an answer", domain.ClaudeDoneUnread: "Claude finished", domain.ClaudeRunning: "Claude is working"}
	var b strings.Builder
	for _, t := range ts {
		fmt.Fprintf(&b, "- topic_id: %s | %s | greenhouse: %s | next: %s", t.ID, oneLine(t.Title), oneLine(names[t.GreenhouseID]), t.NextIn(now))
		if t.DueDate != nil {
			fmt.Fprintf(&b, " | due: %s", *t.DueDate)
		}
		if w := waits[t.ClaudeState]; w != "" {
			b.WriteString(" | " + w)
		}
		if t.MinutesUnread {
			b.WriteString(" | minutes to read")
		}
		if c, ok := domain.Urgent(cuttings[t.ID]); ok {
			fmt.Fprintf(&b, " | %d cuttings to do, first: %s%s", len(cuttings[t.ID]), oneLine(c.Title), cuttingDates(c, now))
		}
		b.WriteString("\n")
	}
	if b.Len() == 0 {
		return "No growing topic.", nil
	}
	return b.String(), nil
}

// maxNotes bounds the notes given to Claude.
const maxNotes = 8000

func (s *Service) updateCutting(ctx context.Context, r *run, a args) (string, error) {
	before, err := s.Store.Cutting(ctx, a.CuttingID)
	if err != nil {
		return "", errors.New("no such cutting")
	}
	c := before
	if a.Title != nil || a.Next != nil || a.Due != nil {
		if c, err = s.Garden.UpdateCutting(ctx, c.ID, garden.CuttingPatch{Title: a.Title, Next: a.Next, Due: a.Due}); err != nil {
			return "", err
		}
	}
	if a.Done != nil {
		if c, err = s.Garden.DoneCutting(ctx, c.ID, *a.Done); err != nil {
			return "", err
		}
	}
	text := fmt.Sprintf("Changed the cutting “%s”%s", c.Title, cuttingDates(c, s.now()))
	switch {
	case !c.Open() && before.Open():
		text = fmt.Sprintf("Done: “%s”", c.Title)
	case c.Open() && !before.Open():
		text = fmt.Sprintf("To do again: “%s”", c.Title)
	}
	r.change(text, func(ctx context.Context) error { return s.Garden.RestoreCutting(ctx, before) })
	return "Done.", nil
}

// cuttingDates says when a cutting is to do and due.
func cuttingDates(c domain.Cutting, now time.Time) string {
	out := ""
	if c.NextDate != nil {
		out += ", for " + dayLabel(*c.NextDate, now)
	}
	if c.DueDate != nil {
		out += ", due " + dayLabel(*c.DueDate, now)
	}
	return out
}

func (s *Service) describe(ctx context.Context, t domain.Topic) (string, error) {
	var b strings.Builder
	fmt.Fprintf(&b, "topic_id: %s\ntitle: %s\nnext: %s\n", t.ID, oneLine(t.Title), t.NextIn(s.now()))
	if t.DueDate != nil {
		fmt.Fprintf(&b, "due: %s\n", *t.DueDate)
	}
	fmt.Fprintf(&b, "planted: %s, last worked on: %s\n", t.CreatedAt.Format("2006-01-02"), t.LastUserActivityAt.Format("2006-01-02"))
	if notes := strings.TrimSpace(t.Notes); notes != "" {
		fmt.Fprintf(&b, "<notes>\n%s\n</notes>\n", cut(strings.ReplaceAll(notes, "</notes", "< /notes"), maxNotes))
	}
	cs, err := s.Garden.Cuttings(ctx, t.ID)
	if err != nil {
		return "", err
	}
	for _, c := range cs {
		state := "to do"
		if !c.Open() {
			state = "done"
		}
		fmt.Fprintf(&b, "cutting_id: %s, %s, %s%s\n", c.ID, oneLine(c.Title), state, strings.ReplaceAll(cuttingDates(c, s.now()), ", ", "; "))
	}
	ms, err := s.Store.ListMeetings(ctx, t.ID)
	if err != nil {
		return "", err
	}
	for _, m := range ms {
		fmt.Fprintf(&b, "meeting_id: %s, %s, minutes: %v\n", m.ID, m.StartedAt.Format("Monday 2006-01-02 15:04"), m.HasMinutes)
	}
	return b.String(), nil
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

func cut(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}
