package billing

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// idempotencyKey hashes its parts, so a key holds no id or email.
func idempotencyKey(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return "tc-" + hex.EncodeToString(sum[:])
}
