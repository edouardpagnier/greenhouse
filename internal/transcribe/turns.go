package transcribe

import (
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/edouardpagnier/greenhouse/internal/domain"
)

const (
	// A silence this long ends a paragraph.
	pause = 1200 * time.Millisecond
	// A word does not last longer: engines stretch the last one over the
	// silence that follows.
	longestWord = 1500 * time.Millisecond
	// Paragraphs this long end with the sentence.
	longParagraph = 30 * time.Second
	// The same speaker going on after a short silence, uninterrupted.
	samePerson = 3 * time.Second
	// Where to look for the others' words in those of the user.
	echoWindow = 3 * time.Second
)

type turn struct {
	speaker    domain.Speaker
	start, end time.Duration
	text       string
}

// turns cuts the words of one track into paragraphs.
func turns(speaker domain.Speaker, words []Word) []turn {
	var out []turn
	for _, w := range words {
		w.End = max(w.Start, min(w.End, w.Start+longestWord))
		if n := len(out) - 1; n >= 0 {
			t := &out[n]
			ended := strings.HasSuffix(t.text, ".") || strings.HasSuffix(t.text, "?") || strings.HasSuffix(t.text, "!")
			if w.Start-t.end < pause && !(ended && t.end-t.start > longParagraph) {
				t.text += w.Text
				t.end = max(t.end, w.End)
				continue
			}
		}
		out = append(out, turn{speaker, w.Start, w.End, w.Text})
	}
	out = slices.DeleteFunc(out, func(t turn) bool { return len(normalized(t.text)) == 0 })
	return rejoin(out)
}

// rejoin gives the first words of a sentence back to the rest of it: a noise
// before someone talks makes Whisper place them too early.
func rejoin(ts []turn) []turn {
	var out []turn
	for i, t := range ts {
		if i+1 < len(ts) && len(strings.Fields(t.text)) <= 3 && ts[i+1].start-t.end >= samePerson {
			next := []rune(strings.TrimSpace(ts[i+1].text))
			last := []rune(strings.TrimSpace(t.text))
			if unicode.IsLower(next[0]) && !strings.ContainsRune(".?!…", last[len(last)-1]) {
				ts[i+1].text = t.text + " " + strings.TrimSpace(ts[i+1].text)
				continue
			}
		}
		out = append(out, t)
	}
	return out
}

// conversation puts the paragraphs of both tracks in order.
func conversation(mic, others []turn) []domain.Segment {
	mic = slices.DeleteFunc(mic, func(t turn) bool { return repeats(t, others) })
	all := slices.Concat(mic, others)
	slices.SortStableFunc(all, func(a, b turn) int { return int(a.start - b.start) })
	var joined []turn
	for _, t := range all {
		t.text = strings.TrimSpace(t.text)
		if n := len(joined) - 1; n >= 0 {
			last := &joined[n]
			if last.speaker == t.speaker && t.start-last.end < samePerson && t.end-last.start < longParagraph {
				last.text += " " + t.text
				last.end = max(last.end, t.end)
				continue
			}
		}
		joined = append(joined, t)
	}
	out := make([]domain.Segment, 0, len(joined))
	for _, t := range joined {
		out = append(out, domain.Segment{Speaker: t.speaker, StartMs: t.start.Milliseconds(), Text: t.text})
	}
	return out
}

// repeats reports that a paragraph of the user is what the others were saying:
// an echo that removeEcho left.
func repeats(t turn, others []turn) bool {
	words := normalized(t.text)
	if len(words) < 4 { // "yes, I agree" may be both
		return false
	}
	heard := map[string]int{}
	for _, o := range others {
		if o.start < t.end+echoWindow && o.end > t.start-echoWindow {
			for _, w := range normalized(o.text) {
				heard[w]++
			}
		}
	}
	same := 0
	for _, w := range words {
		if heard[w] > 0 {
			heard[w]--
			same++
		}
	}
	return same*4 >= len(words)*3
}

func normalized(text string) []string {
	return strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}
