package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/edouardpagnier/greenhouse/internal/domain"
)

func TestCuttings(t *testing.T) {
	ctx := context.Background()
	s, err := Open(ctx, filepath.Join(t.TempDir(), "g.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	now := time.UnixMilli(time.Now().UnixMilli())
	tp := sampleTopic(now)
	if err := s.CreateTopic(ctx, tp); err != nil {
		t.Fatal(err)
	}
	due := "2026-12-24"
	a := domain.Cutting{ID: "a", TopicID: tp.ID, Title: "Call the bank", DueDate: &due, CreatedAt: now}
	b := domain.Cutting{ID: "b", TopicID: tp.ID, Title: "Send the form", CreatedAt: now.Add(time.Second)}
	for _, c := range []domain.Cutting{a, b} {
		if err := s.SaveCutting(ctx, c); err != nil {
			t.Fatal(err)
		}
	}
	b.DoneAt, b.Title = &now, "Send the forms"
	if err := s.SaveCutting(ctx, b); err != nil {
		t.Fatal(err)
	}
	cs, err := s.Cuttings(ctx, tp.ID)
	if err != nil || len(cs) != 2 || *cs[0].DueDate != due || cs[0].NextDate != nil || cs[1].Title != "Send the forms" || !cs[1].DoneAt.Equal(now) {
		t.Fatalf("%+v %v", cs, err)
	}
	if open, _ := s.OpenCuttings(ctx); len(open) != 1 || open[0].ID != "a" {
		t.Fatalf("%+v", open)
	}
	if _, err := s.Cutting(ctx, "zz"); err != ErrNoCutting {
		t.Fatal(err)
	}
	s.DeleteCutting(ctx, "a")
	if cs, _ := s.Cuttings(ctx, tp.ID); len(cs) != 1 {
		t.Fatal("not deleted")
	}
	if err := s.DeleteCuttingsOf(ctx, tp.ID); err != nil {
		t.Fatal(err)
	}
	if cs, _ := s.Cuttings(ctx, tp.ID); len(cs) != 0 {
		t.Fatal("cuttings left")
	}
}
