// Package search finds words in topics, notes, transcripts and minutes. It
// reads the texts each time: there is no index, so what is deleted is gone.
// Queries are neither stored nor logged.
package search

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"github.com/edouardpagnier/greenhouse/internal/domain"
	"github.com/edouardpagnier/greenhouse/internal/store"
)

// Where a match is.
const (
	InNotes      = "notes"
	InTranscript = "transcript"
	InMinutes    = "minutes"
)

const (
	maxTopics = 50
	maxHits   = 8 // per topic
)

// Result is a topic with what was found in it.
type Result struct {
	Topic   domain.Topic
	Title   []Part
	Hits    []Hit // latest meeting first, may be empty when the title matches
	inTitle bool
}

// Hit is a text that matches.
type Hit struct {
	In        string
	MeetingID string
	StartedAt time.Time
	// Segment is the paragraph of the transcript, and StartMs when it was said.
	Segment int
	StartMs int64
	Excerpt []Part
}

// Run returns the topics where every word of the query is found, in one text or
// shared between this text and the title. Words may be incomplete; case and
// accents do not matter.
func Run(ctx context.Context, st *store.Store, query string) ([]Result, error) {
	ws := words(query)
	if len(ws) == 0 {
		return nil, nil
	}
	ts, err := st.ListTopics(ctx, domain.StatusActive, domain.StatusHarvested)
	if err != nil {
		return nil, err
	}
	type entry struct {
		Result
		title []bool
	}
	entries := make(map[string]*entry, len(ts))
	for _, t := range ts {
		f := fold(t.Title)
		spans, found := f.find(ws)
		e := &entry{Result: Result{Topic: t, Title: f.excerpt(spans, true), inTitle: !slices.Contains(found, false)}, title: found}
		entries[t.ID] = e
	}
	err = st.EachMeetingText(ctx, func(m store.MeetingText) {
		e := entries[m.TopicID]
		if e == nil {
			return
		}
		if m.Minutes != nil {
			if h, ok := look(minutesTexts(*m.Minutes), ws, e.title); ok {
				h.In, h.MeetingID, h.StartedAt, h.Segment = InMinutes, m.ID, m.StartedAt, 0
				e.Hits = append(e.Hits, h)
			}
		}
		texts := make([]string, len(m.Transcript))
		for i, s := range m.Transcript {
			texts[i] = s.Text
		}
		if h, ok := look(texts, ws, e.title); ok {
			h.In, h.MeetingID, h.StartedAt, h.StartMs = InTranscript, m.ID, m.StartedAt, m.Transcript[h.Segment].StartMs
			e.Hits = append(e.Hits, h)
		}
	})
	if err != nil {
		return nil, err
	}
	var out []Result
	for _, t := range ts {
		e := entries[t.ID]
		if h, ok := look(strings.Split(t.Notes, "\n"), ws, e.title); ok {
			h.In, h.Segment = InNotes, 0
			e.Hits = slices.Insert(e.Hits, 0, h)
		}
		if len(e.Hits) > maxHits {
			e.Hits = e.Hits[:maxHits]
		}
		if e.inTitle || len(e.Hits) > 0 {
			out = append(out, e.Result)
		}
	}
	rank := func(b bool) int {
		if b {
			return 0
		}
		return 1
	}
	slices.SortStableFunc(out, func(a, b Result) int {
		return cmp.Or(
			cmp.Compare(rank(a.inTitle), rank(b.inTitle)),
			cmp.Compare(rank(a.Topic.Status == domain.StatusActive), rank(b.Topic.Status == domain.StatusActive)),
			b.Topic.LastUserActivityAt.Compare(a.Topic.LastUserActivityAt),
		)
	})
	if len(out) > maxTopics {
		out = out[:maxTopics]
	}
	return out, nil
}

func minutesTexts(m domain.Minutes) []string {
	out := append(strings.Split(m.Summary, "\n"), m.Decisions...)
	if len(m.Participants) > 0 {
		out = append(out, strings.Join(m.Participants, ", "))
	}
	for _, a := range m.Actions {
		text := a.Task
		if a.Owner != "" {
			text += " (" + a.Owner + ")"
		}
		out = append(out, text)
	}
	return out
}

// look searches a text given in passages, and shows the one with the most
// words. Words of the title count, but are not enough.
func look(passages []string, ws [][]rune, title []bool) (Hit, bool) {
	all := slices.Clone(title)
	best, hit := 0, Hit{}
	for i, p := range passages {
		f := fold(p)
		spans, found := f.find(ws)
		n := 0
		for w, ok := range found {
			if ok {
				n++
				all[w] = true
			}
		}
		if n > best {
			best, hit = n, Hit{Segment: i, Excerpt: f.excerpt(spans, false)}
		}
	}
	return hit, best > 0 && !slices.Contains(all, false)
}
