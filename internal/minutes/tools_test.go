package minutes

import (
	"context"
	"encoding/json"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/edouardpagnier/greenhouse/internal/domain"
	"github.com/edouardpagnier/greenhouse/internal/store"
)

func TestTools(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "g.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	now := time.Date(2026, 12, 14, 9, 0, 0, 0, time.Local)
	topic := func() string {
		tp := domain.Topic{ID: domain.NewID(), Title: "Supplier", Horizon: domain.HorizonToday, ClaudeState: domain.ClaudeNone, Status: domain.StatusActive, LastUserActivityAt: now, CreatedAt: now, UpdatedAt: now}
		if err := st.CreateTopic(ctx, tp); err != nil {
			t.Fatal(err)
		}
		return tp.ID
	}
	mine, other := topic(), topic()
	meeting := func(topicID string, m domain.Minutes) string {
		mt := domain.Meeting{ID: domain.NewID(), TopicID: topicID, Mode: domain.MeetingCall, Status: domain.MeetingRecorded, StartedAt: now, Duration: 24 * time.Minute}
		if err := st.SaveMeeting(ctx, mt); err != nil || st.SaveTranscript(ctx, mt.ID, "system", "en", []domain.Segment{{Text: "Hello."}}) != nil || st.QueueMinutes(ctx, mt.ID) != nil || st.SaveMinutes(ctx, mt.ID, m) != nil {
			t.Fatal("meeting")
		}
		return mt.ID
	}
	first := domain.Minutes{Participants: []string{"Robin"}, Summary: "Prices.", Decisions: []string{"Go."}, Actions: []domain.Action{{Task: "Send the offer", Planted: true}}}
	id := meeting(mine, first)
	theirs := meeting(other, first)
	var changed []string
	tools := &Tools{Store: st, Changed: func(id string) { changed = append(changed, id) }}
	call := func(name string, args any) (string, error) {
		b, _ := json.Marshal(args)
		return tools.Call(ctx, mine, name, b)
	}
	if out, err := call(ToolList, map[string]any{}); err != nil || !strings.Contains(out, "meeting_id: "+id+", Monday 2026-12-14 09:00, 24 min, minutes: yes") || strings.Contains(out, theirs) {
		t.Fatal(out, err)
	}
	out, err := call(ToolRead, map[string]string{"meeting_id": id})
	if err != nil || !strings.Contains(out, `"summary": "Prices."`) || strings.Contains(out, "planted") {
		t.Fatal(out, err)
	}
	// Another topic's meeting is out of reach.
	if _, err := call(ToolRead, map[string]string{"meeting_id": theirs}); err == nil {
		t.Fatal("read another topic's minutes")
	}
	edit := map[string]any{"meeting_id": theirs, "participants": []string{"Robin", "Sam"}, "summary": "Prices, and the date.", "decisions": []string{"Go.", "Start in March."},
		"actions": []map[string]string{{"task": "Send the offer", "owner": "Robin", "due": "2026-12-20"}, {"task": "Book a room", "owner": "", "due": "soon"}}}
	if _, err := call(ToolEdit, edit); err == nil {
		t.Fatal("changed another topic's minutes")
	}
	edit["meeting_id"] = id
	if _, err := call(ToolEdit, edit); err != nil {
		t.Fatal(err)
	}
	got, _ := st.Minutes(ctx, id)
	want := domain.Minutes{Participants: []string{"Robin", "Sam"}, Summary: "Prices, and the date.", Decisions: []string{"Go.", "Start in March."},
		Actions: []domain.Action{{Task: "Send the offer", Owner: "Robin", Due: "2026-12-20", Planted: true}, {Task: "Book a room"}}}
	if !reflect.DeepEqual(got, want) || !reflect.DeepEqual(changed, []string{id}) {
		t.Fatalf("%+v %v", got, changed)
	}
	// A second change keeps the first version for the undo.
	edit["summary"] = "Prices only."
	if _, err := call(ToolEdit, edit); err != nil {
		t.Fatal(err)
	}
	if ok, _ := st.MinutesChanged(ctx, id); !ok {
		t.Fatal("no undo")
	}
	if err := st.UndoMinutes(ctx, id); err != nil {
		t.Fatal(err)
	}
	if got, _ := st.Minutes(ctx, id); !reflect.DeepEqual(got, first) {
		t.Fatalf("%+v", got)
	}
	if ok, _ := st.MinutesChanged(ctx, id); ok {
		t.Fatal("undo twice")
	}
	// The user's own edit cannot be undone.
	if _, err := call(ToolEdit, edit); err != nil {
		t.Fatal(err)
	}
	st.EditMinutes(ctx, id, first)
	if ok, _ := st.MinutesChanged(ctx, id); ok {
		t.Fatal("undo after the user's edit")
	}
	for _, bad := range []map[string]any{{"meeting_id": id, "summary": ""}, {"meeting_id": "x", "summary": "S"}, {"meeting_id": id, "summary": strings.Repeat("x", maxText+1)}} {
		if _, err := call(ToolEdit, bad); err == nil {
			t.Error("accepted", bad["meeting_id"])
		}
	}
	if _, err := call("delete_everything", nil); err != ErrUnknownTool {
		t.Fatal(err)
	}
}

func TestDiff(t *testing.T) {
	removed, added := Diff([]string{"a", "b", "c", "d"}, []string{"a", "c", "x", "d", "y"})
	if !reflect.DeepEqual(removed, []string{"b"}) || !reflect.DeepEqual(added, []string{"x", "y"}) {
		t.Fatal(removed, added)
	}
	if r, a := Diff(nil, []string{"n"}); len(r) != 0 || !reflect.DeepEqual(a, []string{"n"}) {
		t.Fatal(r, a)
	}
	got := Lines(domain.Minutes{Participants: []string{"A", "B"}, Summary: "One.\n\nTwo.", Decisions: []string{"D"}, Actions: []domain.Action{{Task: "T", Owner: "A", Due: "2026-12-20"}}})
	if !reflect.DeepEqual(got, []string{"Participants: A, B", "One.", "Two.", "Decision: D", "Action: T (A), by 2026-12-20"}) {
		t.Fatalf("%q", got)
	}
}
