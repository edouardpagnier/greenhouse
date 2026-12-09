// Package term runs interactive programs in pseudo-terminals and keeps a
// bounded scrollback of their output so a terminal view can be rebuilt.
package term

import "bytes"

// Ring keeps the last bytes written to it, up to a limit. It also counts the
// total number of bytes ever written, so readers can address output by
// absolute offset and skip what they already have.
//
// Ring is not safe for concurrent use.
type Ring struct {
	limit int
	buf   []byte
	total int64
}

// NewRing returns a ring keeping about limit bytes.
func NewRing(limit int) *Ring {
	if limit <= 0 {
		limit = 1
	}
	return &Ring{limit: limit}
}

// maxSkip bounds how far Trim looks for a line break to cut at.
const maxSkip = 4096

// Write appends p. When the content outgrows the limit by a quarter, the
// oldest bytes are dropped (amortised trimming).
func (r *Ring) Write(p []byte) {
	r.buf = append(r.buf, p...)
	r.total += int64(len(p))
	if len(r.buf) > r.limit+r.limit/4 {
		r.trim()
	}
}

// trim keeps the last limit bytes, then advances to just after the next
// line break when one is close: replaying from a line start avoids starting
// in the middle of an escape sequence or a multi-byte character.
func (r *Ring) trim() {
	cut := len(r.buf) - r.limit
	window := r.buf[cut:min(len(r.buf), cut+maxSkip)]
	if i := bytes.IndexByte(window, '\n'); i >= 0 {
		cut += i + 1
	}
	kept := make([]byte, len(r.buf)-cut, r.limit+r.limit/4+1)
	copy(kept, r.buf[cut:])
	r.buf = kept
}

// Total is the number of bytes ever written.
func (r *Ring) Total() int64 { return r.total }

// Snapshot returns a copy of the kept bytes and the absolute offset of the
// first one.
func (r *Ring) Snapshot() (offset int64, data []byte) {
	data = make([]byte, len(r.buf))
	copy(data, r.buf)
	return r.total - int64(len(r.buf)), data
}
