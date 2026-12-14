package desktop

import (
	"context"
	"strings"

	"github.com/edouardpagnier/greenhouse/internal/conversation"
	"github.com/edouardpagnier/greenhouse/internal/domain"
	"github.com/edouardpagnier/greenhouse/internal/minutes"
)

// EventMinutesEdited carries the id of a meeting whose minutes Claude changed.
const EventMinutesEdited = "minutes:edited"

// describeMinutes shows what Claude wants to change in minutes: the lines it
// removes and adds.
func describeMinutes(ctx context.Context, tools *minutes.Tools, topicID string, p domain.Permission) (conversation.Ask, bool) {
	if p.Tool != minutes.ToolPrefix+minutes.ToolEdit {
		return conversation.Ask{}, false
	}
	who := "Claude"
	if p.Agent {
		who = "A helper"
	}
	a := conversation.Ask{Title: who + " wants to change the minutes of a meeting"}
	edit, err := minutes.ParseEdit(p.Input)
	if err != nil {
		a.Detail = "It cannot: " + err.Error()
		return a, true
	}
	old, err := tools.Current(ctx, topicID, edit.MeetingID)
	if err != nil {
		a.Detail = "It cannot: " + err.Error()
		return a, true
	}
	removed, added := minutes.Diff(minutes.Lines(old), minutes.Lines(minutes.Merge(old, edit.Minutes)))
	if len(removed)+len(added) == 0 {
		a.Detail = "Nothing changes."
		return a, true
	}
	for _, l := range removed {
		a.Lines = append(a.Lines, conversation.Line{Text: cutLine(l)})
	}
	for _, l := range added {
		a.Lines = append(a.Lines, conversation.Line{Added: true, Text: cutLine(l)})
	}
	a.Detail = "You can undo it in the minutes."
	return a, true
}

func cutLine(s string) string {
	if r := []rune(strings.TrimSpace(s)); len(r) > 500 {
		return string(r[:500]) + "…"
	}
	return s
}
