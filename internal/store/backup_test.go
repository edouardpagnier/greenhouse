package store

import (
	"context"
	"time"

	"github.com/edouardpagnier/greenhouse/internal/domain"
	"os"
	"path/filepath"
	"testing"
)

func TestBackupAndBusy(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	s, err := Open(ctx, filepath.Join(dir, "g.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.SetSetting(ctx, "k", 1); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "copy.db")
	if err := s.Backup(ctx, path); err != nil {
		t.Fatal(err)
	}
	if st, _ := os.Stat(path); st.Mode().Perm() != 0o600 {
		t.Fatal(st.Mode())
	}
	if err := s.Backup(ctx, path); err == nil {
		t.Fatal("overwrote a backup")
	}
	c, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	var v int
	if ok, err := c.GetSetting(ctx, "k", &v); !ok || err != nil || v != 1 {
		t.Fatal(ok, err, v)
	}
	c.Close()
	if busy, err := s.Busy(ctx); busy != "" || err != nil {
		t.Fatal(busy, err)
	}
	tp := sampleTopic(time.Now())
	if err := s.CreateTopic(ctx, tp); err != nil {
		t.Fatal(err)
	}
	ss := domain.Session{ID: tp.ID, TopicID: tp.ID, ClaudeState: domain.ClaudeIdle, CreatedAt: time.Now()}
	s.SaveSession(ctx, ss)
	if busy, _ := s.Busy(ctx); busy != "" {
		t.Fatal("an idle session is busy")
	}
	ss.ClaudeState = domain.ClaudeWaitingInput
	s.SaveSession(ctx, ss)
	if busy, _ := s.Busy(ctx); busy != "Claude is working or waiting for you in a session" {
		t.Fatal(busy)
	}
}
