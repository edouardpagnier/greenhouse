package desktop

import (
	"context"

	"github.com/edouardpagnier/greenhouse/internal/domain"
	"github.com/edouardpagnier/greenhouse/internal/search"
	"github.com/edouardpagnier/greenhouse/internal/store"
)

// SearchResult is a topic with what was found in it.
type SearchResult struct {
	TopicID      string        `json:"topicId"`
	GreenhouseID string        `json:"greenhouseId"`
	Harvested    bool          `json:"harvested"`
	Title        []search.Part `json:"title"`
	Hits         []SearchHit   `json:"hits"`
}

// SearchHit is a text that matches.
type SearchHit struct {
	// In is "notes", "transcript" or "minutes".
	In        string `json:"in"`
	MeetingID string `json:"meetingId"`
	StartedAt int64  `json:"startedAt"`
	// Segment is the paragraph of the transcript, and StartMs when it was said.
	Segment int           `json:"segment"`
	StartMs int64         `json:"startMs"`
	Excerpt []search.Part `json:"excerpt"`
}

// SearchService finds words in everything Greenhouse keeps.
type SearchService struct {
	store *store.Store
}

// Find searches every greenhouse and the herbarium.
func (s *SearchService) Find(ctx context.Context, query string) ([]SearchResult, error) {
	rs, err := search.Run(ctx, s.store, query)
	out := make([]SearchResult, 0, len(rs))
	for _, r := range rs {
		v := SearchResult{
			TopicID: r.Topic.ID, GreenhouseID: r.Topic.GreenhouseID, Harvested: r.Topic.Status == domain.StatusHarvested,
			Title: r.Title, Hits: make([]SearchHit, 0, len(r.Hits)),
		}
		for _, h := range r.Hits {
			hit := SearchHit{In: h.In, MeetingID: h.MeetingID, Segment: h.Segment, StartMs: h.StartMs, Excerpt: h.Excerpt}
			if h.MeetingID != "" {
				hit.StartedAt = h.StartedAt.UnixMilli()
			}
			v.Hits = append(v.Hits, hit)
		}
		out = append(out, v)
	}
	return out, err
}
