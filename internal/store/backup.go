package store

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
)

// Backup writes a consistent copy of the database to path, which must not
// exist. The copy is readable by the user only.
func (s *Store) Backup(ctx context.Context, path string) error {
	if strings.ContainsAny(path, "'\x00") {
		return errors.New("unusable backup path")
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	f.Close()
	os.Remove(path) // VACUUM INTO needs a new file; the mode comes from umask, set again below
	if _, err := s.db.ExecContext(ctx, fmt.Sprintf("VACUUM INTO '%s'", path)); err != nil {
		return err
	}
	return os.Chmod(path, 0o600)
}

// Busy returns what work in progress an update would interrupt, or "".
func (s *Store) Busy(ctx context.Context) (string, error) {
	var claude, meetings int
	err := s.db.QueryRowContext(ctx, `SELECT
		(SELECT count(*) FROM sessions WHERE claude_state IN ('running', 'waiting_input')),
		(SELECT count(*) FROM meetings WHERE status = 'recording' OR pending IS NOT NULL OR minutes_pending)`).Scan(&claude, &meetings)
	switch {
	case err != nil:
		return "", err
	case meetings > 0:
		return "a meeting is being recorded, transcribed or written up", nil
	case claude > 0:
		return "Claude is working or waiting for you in a session", nil
	}
	return "", nil
}
