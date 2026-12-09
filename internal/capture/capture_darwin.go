// Package capture reads the microphone and the sound of the computer.
package capture

/*
#cgo CFLAGS: -fobjc-arc
#cgo LDFLAGS: -framework AVFoundation -framework CoreAudio -framework Foundation
#include "capture_darwin.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"unsafe"

	"github.com/edouardpagnier/greenhouse/internal/meeting"
)

// Audio implements meeting.Audio with Core Audio.
type Audio struct{}

// SystemSupported reports whether the sound of the computer can be recorded:
// from macOS 14.2.
func SystemSupported() bool { return bool(C.gh_system_supported()) }

// Allowed implements meeting.Audio.
func (Audio) Allowed() error {
	if C.gh_mic_allowed() {
		return nil
	}
	return errors.New("Greenhouse may not use the microphone. Allow it in System Settings, Privacy & Security, Microphone")
}

// Open implements meeting.Audio.
func (Audio) Open(src meeting.Source) (meeting.Stream, error) {
	system := src == meeting.System
	if system && !SystemSupported() {
		return nil, errors.New("recording a video call needs macOS 14.2 or later")
	}
	var code C.int32_t
	s := C.gh_open(C.bool(system), &code)
	if s != nil {
		return &stream{s}, nil
	}
	if system {
		return nil, fmt.Errorf("the sound of the Mac cannot be recorded (error %d). Check System Settings, Privacy & Security, Screen & System Audio Recording", code)
	}
	return nil, fmt.Errorf("the microphone cannot be used (error %d). Check that one is connected", code)
}

// KeepAwake implements meeting.Audio.
func (Audio) KeepAwake() func() {
	token := C.gh_awake_begin()
	return func() { C.gh_awake_end(token) }
}

type stream struct{ s *C.gh_stream }

func (s *stream) Rate() float64 { return float64(C.gh_rate(s.s)) }
func (s *stream) Read(buf []float32) int {
	return int(C.gh_read(s.s, (*C.float)(unsafe.Pointer(&buf[0])), C.int(len(buf))))
}
func (s *stream) Changed() bool { return bool(C.gh_changed(s.s)) }
func (s *stream) Close()        { C.gh_close(s.s) }
