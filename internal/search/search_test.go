package search

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/edouardpagnier/greenhouse/internal/domain"
	"github.com/edouardpagnier/greenhouse/internal/store"
)

// show marks what was found with brackets.
func show(parts []Part) string {
	var b strings.Builder
	for _, p := range parts {
		if p.Hit {
			b.WriteString("[" + p.Text + "]")
		} else {
			b.WriteString(p.Text)
		}
	}
	return b.String()
}

func TestMatch(t *testing.T) {
	for _, c := range []struct{ text, query, want string }{
		{"Le Déjeuner d'équipe", "dejeuner EQUIPE", "Le [Déjeuner] d'[équipe]"},
		{"Cœur de métier", "coeur", "[Cœur] de métier"},
		{"Cœur", "co", "[Cœ]ur"},
		{"partir tard", "art", ""}, // the start of a word
		{"budget, budgets", "budg", "[budg]et, [budg]ets"},
		{"e\u0301quipe", "équi", "[e\u0301qui]pe"}, // accent on its own
		{"cafe\u0301", "café", "[cafe\u0301]"},
		{"v2.1 (draft)", "2.1", ""},
		{"le 12/01", "12/01", "le [12]/[01]"},
	} {
		f := fold(c.text)
		spans, found := f.find(words(c.query))
		got := show(f.excerpt(spans, true))
		for _, ok := range found {
			if !ok {
				got = ""
			}
		}
		if got != c.want {
			t.Errorf("%q in %q: %q, want %q", c.query, c.text, got, c.want)
		}
	}
	if len(words(" ?! ")) != 0 || len(words("a A à")) != 1 {
		t.Error("words")
	}
}

func TestExcerpt(t *testing.T) {
	f := fold(strings.Repeat("avant ", 100) + "le budget " + strings.Repeat("après ", 100))
	spans, _ := f.find(words("budget"))
	got := show(f.excerpt(spans, false))
	if !strings.HasPrefix(got, "…avant ") || !strings.Contains(got, "le [budget] après") || !strings.HasSuffix(got, "…") || len([]rune(got)) > excerptLength+10 {
		t.Error(got)
	}
	f = fold(strings.Repeat("x", 300) + " budget")
	spans, _ = f.find(words("budget"))
	if got := show(f.excerpt(spans, false)); got != "…[budget]" {
		t.Error(got)
	}
}

func TestRun(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "g.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	now := time.Now()
	add := func(title, notes string, status domain.Status, age time.Duration) domain.Topic {
		tp := domain.Topic{ID: domain.NewID(), Title: title, Notes: notes, Horizon: domain.HorizonToday, ClaudeState: domain.ClaudeNone,
			Status: status, LastUserActivityAt: now.Add(-age), CreatedAt: now, UpdatedAt: now}
		if err := st.CreateTopic(ctx, tp); err != nil {
			t.Fatal(err)
		}
		return tp
	}
	add("Vacances", "Appeler l'hôtel\nVoir le budget", domain.StatusActive, 0)
	project := add("Projet Orion", "", domain.StatusActive, time.Hour)
	add("Budget 2026", "", domain.StatusHarvested, 2*time.Hour)
	m := domain.Meeting{ID: domain.NewID(), TopicID: project.ID, Mode: domain.MeetingCall, Status: domain.MeetingRecorded, StartedAt: now}
	err = errors.Join(st.SaveMeeting(ctx, m),
		st.SaveTranscript(ctx, m.ID, "system", "fr", []domain.Segment{
			{Speaker: domain.SpeakerMe, Text: "Bonjour."}, {Speaker: domain.SpeakerOthers, StartMs: 5000, Text: "Parlons du budget avec Camille."},
		}),
		st.QueueMinutes(ctx, m.ID),
		st.SaveMinutes(ctx, m.ID, domain.Minutes{Summary: "Point rapide.", Actions: []domain.Action{{Task: "Envoyer le devis", Owner: "Camille"}}}))
	if err != nil {
		t.Fatal(err)
	}
	run := func(query string) string {
		t.Helper()
		rs, err := Run(ctx, st, query)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, r := range rs {
			s := show(r.Title)
			for _, h := range r.Hits {
				s += " | " + h.In + ": " + show(h.Excerpt)
			}
			out = append(out, s)
		}
		return strings.Join(out, "\n")
	}
	for query, want := range map[string]string{
		"":              "",
		"budget":        "[Budget] 2026\nVacances | notes: Voir le [budget]\nProjet Orion | transcript: Parlons du [budget] avec Camille.",
		"orion camille": "Projet [Orion] | minutes: Envoyer le devis ([Camille]) | transcript: Parlons du budget avec [Camille].",
		"hotel budget":  "Vacances | notes: Appeler l'[hôtel]",
		"orion":         "Projet [Orion]",
		"budget absent": "",
	} {
		if got := run(query); got != want {
			t.Errorf("%q:\n%s\nwant:\n%s", query, got, want)
		}
	}
	rs, _ := Run(ctx, st, "parlons")
	if h := rs[0].Hits[0]; h.MeetingID != m.ID || h.Segment != 1 || h.StartMs != 5000 {
		t.Errorf("%+v", h)
	}
	if err := st.DeleteMeeting(ctx, m.ID); err != nil || run("camille") != "" {
		t.Error("found after being deleted", err)
	}
}

func BenchmarkRun(b *testing.B) { // a few years of meetings
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(b.TempDir(), "g.db"))
	if err != nil {
		b.Fatal(err)
	}
	defer st.Close()
	tp := domain.Topic{ID: domain.NewID(), Title: "T", Horizon: domain.HorizonToday, ClaudeState: domain.ClaudeNone, Status: domain.StatusActive}
	st.CreateTopic(ctx, tp)
	var segments []domain.Segment
	for range 200 {
		segments = append(segments, domain.Segment{Speaker: domain.SpeakerMe, Text: strings.Repeat("Voilà ce que je pense de ce sujet. ", 5)})
	}
	for range 500 {
		m := domain.Meeting{ID: domain.NewID(), TopicID: tp.ID, Mode: domain.MeetingCall, Status: domain.MeetingRecorded}
		if err := errors.Join(st.SaveMeeting(ctx, m), st.SaveTranscript(ctx, m.ID, "system", "fr", segments)); err != nil {
			b.Fatal(err)
		}
	}
	for b.Loop() {
		if _, err := Run(ctx, st, "budget camille"); err != nil {
			b.Fatal(err)
		}
	}
}
