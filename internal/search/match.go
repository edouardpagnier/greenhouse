package search

import (
	"strings"
	"unicode"
)

// folded is a text without case nor accents, with the place of each rune in the
// original.
type folded struct {
	original []rune
	runes    []rune
	from     []int // index in original of each rune
}

// accents covers the languages of western Europe.
var accents = func() map[rune]string {
	m := map[rune]string{'œ': "oe", 'æ': "ae", 'ß': "ss"}
	for base, letters := range map[string]string{
		"a": "àáâãäå", "c": "ç", "e": "èéêë", "i": "ìíîï", "n": "ñ", "o": "òóôõöø", "u": "ùúûü", "y": "ýÿ",
	} {
		for _, r := range letters {
			m[r] = base
		}
	}
	return m
}()

func fold(s string) folded {
	f := folded{original: []rune(s)}
	f.runes, f.from = make([]rune, 0, len(f.original)), make([]int, 0, len(f.original))
	for i, r := range f.original {
		if r < unicode.MaxASCII { // most of them, and much faster
			if 'A' <= r && r <= 'Z' {
				r += 'a' - 'A'
			}
			f.runes, f.from = append(f.runes, r), append(f.from, i)
			continue
		}
		if unicode.Is(unicode.Mn, r) { // an accent on its own
			continue
		}
		r = unicode.ToLower(r)
		if plain, ok := accents[r]; ok {
			for _, p := range plain {
				f.runes, f.from = append(f.runes, p), append(f.from, i)
			}
			continue
		}
		f.runes, f.from = append(f.runes, r), append(f.from, i)
	}
	return f
}

func isWord(r rune) bool {
	if r < unicode.MaxASCII {
		return 'a' <= r && r <= 'z' || '0' <= r && r <= '9' || 'A' <= r && r <= 'Z'
	}
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}

// words splits a query. Each word matches the start of a word of a text.
func words(query string) [][]rune {
	var out [][]rune
	seen := map[string]bool{}
	for _, w := range strings.FieldsFunc(string(fold(query).runes), func(r rune) bool { return !isWord(r) }) {
		if !seen[w] {
			seen[w] = true
			out = append(out, []rune(w))
		}
	}
	return out
}

// span is a match in the original text.
type span struct{ start, end int }

// find returns where each word starts a word of the text.
func (f folded) find(words [][]rune) (spans []span, found []bool) {
	found = make([]bool, len(words))
	inWord := false
	for i, r := range f.runes {
		before := inWord
		inWord = isWord(r)
		if !inWord || before {
			continue
		}
		longest := 0
		for w, word := range words {
			if hasPrefix(f.runes[i:], word) {
				found[w] = true
				longest = max(longest, len(word))
			}
		}
		if longest > 0 {
			end := f.from[i+longest-1] + 1
			for end < len(f.original) && unicode.Is(unicode.Mn, f.original[end]) {
				end++
			}
			spans = append(spans, span{f.from[i], end})
		}
	}
	return spans, found
}

func hasPrefix(text, word []rune) bool {
	if len(text) < len(word) {
		return false
	}
	for i, r := range word {
		if text[i] != r {
			return false
		}
	}
	return true
}

// Part is a piece of text, found or around what was found.
type Part struct {
	Text string `json:"text"`
	Hit  bool   `json:"hit"`
}

const (
	excerptBefore = 50
	excerptLength = 180
)

// excerpt returns the text around the first match, or all of it with whole.
func (f folded) excerpt(spans []span, whole bool) []Part {
	from, to := 0, len(f.original)
	if !whole && to > excerptLength {
		if len(spans) > 0 && spans[0].start > excerptBefore {
			from = spans[0].start - excerptBefore
			for from < spans[0].start && !unicode.IsSpace(f.original[from-1]) {
				from++ // not in the middle of a word
			}
		}
		to = min(to, from+excerptLength)
	}
	parts := []Part{}
	add := func(start, end int, hit bool) {
		if start < end {
			parts = append(parts, Part{Text: string(f.original[start:end]), Hit: hit})
		}
	}
	if from > 0 {
		parts = append(parts, Part{Text: "…"})
	}
	at := from
	for _, s := range spans {
		if s.start < at || s.end > to {
			continue
		}
		add(at, s.start, false)
		add(s.start, s.end, true)
		at = s.end
	}
	add(at, to, false)
	if to < len(f.original) {
		parts = append(parts, Part{Text: "…"})
	}
	return parts
}
