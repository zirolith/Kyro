// Package secureid provides cryptographically random identifiers and opaque
// tokens. Callers must never log returned values.
package secureid

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
)

// NewUUID returns a cryptographically random RFC 4122 version 4 UUID in its
// canonical lowercase textual form.
func NewUUID() (string, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("generate UUID entropy: %w", err)
	}
	raw[6] = (raw[6] & 0x0f) | 0x40
	raw[8] = (raw[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		raw[0:4], raw[4:6], raw[6:8], raw[8:10], raw[10:16]), nil
}

// IsUUID reports whether value is a canonical lowercase hyphenated UUID.
func IsUUID(value string) bool {
	if len(value) != 36 {
		return false
	}
	for i := 0; i < len(value); i++ {
		switch i {
		case 8, 13, 18, 23:
			if value[i] != '-' {
				return false
			}
		default:
			c := value[i]
			if (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') {
				continue
			}
			return false
		}
	}
	return true
}

// NewToken returns 256 bits of random data encoded as unpadded base64url.
func NewToken() (string, error) {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("generate token entropy: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(raw[:]), nil
}
