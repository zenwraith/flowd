// Package idgen produces short, random, opaque ids for flowd entities.
package idgen

import (
	"crypto/rand"
	"encoding/hex"
)

// New returns "<prefix>_<12 random hex bytes>", e.g. "ord_3a7f..."
func New(prefix string) string {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		return prefix + "_fallback"
	}
	return prefix + "_" + hex.EncodeToString(b)
}

// NewKey returns 12 random hex bytes — used for outbound-message idempotency keys.
func NewKey() string {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		return "key-fallback"
	}
	return hex.EncodeToString(b)
}
