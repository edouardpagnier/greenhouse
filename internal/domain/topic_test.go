package domain

import (
	"strings"
	"testing"
	"time"
)

func TestNewIDIsUniqueUUIDv4(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 1000; i++ {
		id := NewID()
		if !IsID(id) {
			t.Fatalf("NewID() = %q, not a UUID", id)
		}
		if id[14] != '4' {
			t.Fatalf("NewID() = %q, not version 4", id)
		}
		if seen[id] {
			t.Fatalf("duplicate id %q", id)
		}
		seen[id] = true
	}
}

func TestIsIDRejectsPathTricks(t *testing.T) {
	for _, s := range []string{"", "..", "../etc", "ABCDEF00-0000-4000-8000-000000000000", "x/../y", NewID() + "/.."} {
		if IsID(s) {
			t.Errorf("IsID(%q) = true", s)
		}
	}
}

func TestNormalizeTitle(t *testing.T) {
	got, err := NormalizeTitle("  Fix   the\tDNS  ")
	if err != nil || got != "Fix the DNS" {
		t.Fatalf("got %q, %v", got, err)
	}
	if _, err := NormalizeTitle("   "); err == nil {
		t.Error("empty title accepted")
	}
	if _, err := NormalizeTitle(strings.Repeat("é", MaxTitleLength+1)); err == nil {
		t.Error("overlong title accepted")
	}
	if _, err := NormalizeTitle(strings.Repeat("é", MaxTitleLength)); err != nil {
		t.Errorf("title at max length rejected: %v", err)
	}
}

func TestValidateDueDate(t *testing.T) {
	if err := ValidateDueDate("2026-12-31"); err != nil {
		t.Error(err)
	}
	for _, s := range []string{"", "2026-13-01", "31/12/2026", "2026-12-31T10:00:00Z"} {
		if ValidateDueDate(s) == nil {
			t.Errorf("ValidateDueDate(%q) accepted", s)
		}
	}
}

func TestIsDormantAndHasBud(t *testing.T) {
	now := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	until := now.Add(time.Hour)
	tp := Topic{DormantUntil: &until}
	if !tp.IsDormant(now) || tp.IsDormant(until) {
		t.Error("IsDormant boundaries wrong")
	}
	for state, want := range map[ClaudeState]bool{
		ClaudeNone: false, ClaudeRunning: false, ClaudeIdle: false,
		ClaudeDoneUnread: true, ClaudeWaitingInput: true,
	} {
		if (Topic{ClaudeState: state}).HasBud() != want {
			t.Errorf("HasBud(%s) != %v", state, want)
		}
	}
}
