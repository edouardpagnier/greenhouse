// Package paths locates Greenhouse's data on disk.
//
// Layout under the data directory (on macOS ~/Library/Application Support/Greenhouse):
//
//	greenhouse.db         SQLite database
//	scratch/<topic-id>/   per-topic scratch working directory for Claude Code
//	files/<topic-id>/     copies of documents Claude made in temporary folders
//	meetings/<topic-id>/<meeting-id>/  audio of the recorded meetings
//	models/               speech recognition models, downloaded on request
//	run/                  runtime files (generated Claude Code settings)
//	logs/                 application logs
package paths

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/edouardpagnier/greenhouse/internal/domain"
)

// EnvDataDir overrides the data directory (useful for development and tests).
const EnvDataDir = "GREENHOUSE_DATA_DIR"

const appDirName = "Greenhouse"

// Paths resolves the locations of Greenhouse's files.
type Paths struct {
	Root string
}

// Default returns the platform data directory, or $GREENHOUSE_DATA_DIR when set.
func Default() (Paths, error) {
	if dir := os.Getenv(EnvDataDir); dir != "" {
		abs, err := filepath.Abs(dir)
		if err != nil {
			return Paths{}, err
		}
		return Paths{Root: abs}, nil
	}
	// os.UserConfigDir is ~/Library/Application Support on macOS and
	// %AppData% on Windows.
	base, err := os.UserConfigDir()
	if err != nil {
		return Paths{}, fmt.Errorf("locate user config dir: %w", err)
	}
	return Paths{Root: filepath.Join(base, appDirName)}, nil
}

// Database is the SQLite database file.
func (p Paths) Database() string { return filepath.Join(p.Root, "greenhouse.db") }

// RunDir holds runtime files such as the generated Claude Code settings.
func (p Paths) RunDir() string { return filepath.Join(p.Root, "run") }

// LogDir holds log files.
func (p Paths) LogDir() string { return filepath.Join(p.Root, "logs") }

// ScratchRoot is the parent of all scratch folders.
func (p Paths) ScratchRoot() string { return filepath.Join(p.Root, "scratch") }

// ScratchDir is the stable scratch folder of a topic. It must never change
// for a given topic: Claude Code stores sessions per working directory.
func (p Paths) ScratchDir(topicID string) (string, error) {
	if !domain.IsID(topicID) {
		return "", errors.New("invalid topic id")
	}
	return filepath.Join(p.ScratchRoot(), topicID), nil
}

// EnsureScratchDir creates the topic's scratch folder if needed (mode 0700).
func (p Paths) EnsureScratchDir(topicID string) (string, error) {
	dir, err := p.ScratchDir(topicID)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return dir, nil
}

// RemoveScratchDir deletes the topic's scratch folder and its content.
func (p Paths) RemoveScratchDir(topicID string) error {
	dir, err := p.ScratchDir(topicID)
	if err != nil {
		return err
	}
	return os.RemoveAll(dir)
}

// MeetingsRoot is the parent of all recordings. They stay out of the topic's
// working directory, which may be a shared repository.
func (p Paths) MeetingsRoot() string { return filepath.Join(p.Root, "meetings") }

// FilesRoot holds the copies of documents that Claude made in temporary
// folders, which the system empties.
func (p Paths) FilesRoot() string { return filepath.Join(p.Root, "files") }

// FilesDir holds the copies kept for a topic.
func (p Paths) FilesDir(topicID string) (string, error) {
	if !domain.IsID(topicID) {
		return "", errors.New("invalid topic id")
	}
	return filepath.Join(p.FilesRoot(), topicID), nil
}

// RemoveFiles deletes the copies kept for a topic.
func (p Paths) RemoveFiles(topicID string) error {
	dir, err := p.FilesDir(topicID)
	if err != nil {
		return err
	}
	return os.RemoveAll(dir)
}

// ModelsDir holds the speech recognition models.
func (p Paths) ModelsDir() string { return filepath.Join(p.Root, "models") }

// MeetingDir holds the files of one meeting.
func (p Paths) MeetingDir(topicID, meetingID string) (string, error) {
	if !domain.IsID(topicID) || !domain.IsID(meetingID) {
		return "", errors.New("invalid meeting id")
	}
	return filepath.Join(p.MeetingsRoot(), topicID, meetingID), nil
}

// RemoveMeetings deletes the recordings of a topic.
func (p Paths) RemoveMeetings(topicID string) error {
	if !domain.IsID(topicID) {
		return errors.New("invalid topic id")
	}
	return os.RemoveAll(filepath.Join(p.MeetingsRoot(), topicID))
}

// EnsureBase creates the private directories Greenhouse writes to.
func (p Paths) EnsureBase() error {
	for _, dir := range []string{p.Root, p.RunDir(), p.LogDir(), p.ScratchRoot(), p.MeetingsRoot(), p.ModelsDir(), p.FilesRoot()} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
		// MkdirAll does not tighten existing directories.
		if err := os.Chmod(dir, 0o700); err != nil {
			return err
		}
	}
	return nil
}
