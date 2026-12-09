package domain

import (
	"crypto/rand"
	"fmt"
	"regexp"
)

// NewID returns a random RFC 4122 version 4 UUID, used for topic ids and
// Claude Code session ids.
func NewID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(fmt.Sprintf("crypto/rand failed: %v", err))
	}
	b[6] = (b[6] & 0x0f) | 0x40 // version 4
	b[8] = (b[8] & 0x3f) | 0x80 // variant 10
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

var uuidRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// IsID reports whether s is a lowercase UUID as produced by NewID. Ids are
// used in file system paths, so anything else is rejected.
func IsID(s string) bool { return uuidRe.MatchString(s) }
