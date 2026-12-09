//go:build !darwin

// Package capture reads the microphone and the sound of the computer.
package capture

import (
	"errors"

	"github.com/edouardpagnier/greenhouse/internal/meeting"
)

var errUnsupported = errors.New("recording is not available on this system yet")

// Audio implements meeting.Audio.
type Audio struct{}

// SystemSupported reports whether the sound of the computer can be recorded.
func SystemSupported() bool { return false }

// Allowed implements meeting.Audio.
func (Audio) Allowed() error { return errUnsupported }

// Open implements meeting.Audio.
func (Audio) Open(meeting.Source) (meeting.Stream, error) { return nil, errUnsupported }

// KeepAwake implements meeting.Audio.
func (Audio) KeepAwake() func() { return func() {} }
