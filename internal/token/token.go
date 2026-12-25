// SPDX-License-Identifier: Elastic-2.0

// Package token makes the random secrets that machines and browsers present, and their hashes.
// Only the hash of a secret is stored.
package token

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
)

// PrefixSession is the prefix of a session token: none.
const PrefixSession = ""

// New returns prefix followed by 32 random bytes as unpadded base64url.
func New(prefix string) string {
	b := make([]byte, 32)
	// crypto/rand.Read never returns an error on a supported system.
	_, _ = rand.Read(b)
	return prefix + base64.RawURLEncoding.EncodeToString(b)
}

// Hash is the SHA-256 of a token. A token holds 256 bits of randomness, so a fast hash is enough.
func Hash(t string) []byte {
	sum := sha256.Sum256([]byte(t))
	return sum[:]
}
