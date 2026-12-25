// SPDX-License-Identifier: Elastic-2.0

// Package seal encrypts the secrets that have to be read again, with AES-256-GCM.
package seal

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"

	"github.com/ostendorf-cloud/mail-manager/internal/secret"
)

// KeySize is the size of the key in bytes.
const KeySize = 32

// ErrKeyID is returned when a value was sealed with another key.
var ErrKeyID = errors.New("the value was sealed with another encryption key")

// ErrDecrypt is returned when a value cannot be opened.
var ErrDecrypt = errors.New("cannot decrypt the value")

// Cipher seals and opens secrets.
type Cipher struct {
	aead  cipher.AEAD
	keyID string
}

// ParseKey decodes a base64 key and checks that it has 32 bytes.
func ParseKey(b64 string) ([]byte, error) {
	key, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return nil, errors.New("must be base64")
	}
	if len(key) != KeySize {
		return nil, fmt.Errorf("must be %d bytes after base64 decoding", KeySize)
	}
	return key, nil
}

// New builds a Cipher from a key of 32 bytes.
func New(key []byte) (*Cipher, error) {
	if len(key) != KeySize {
		return nil, fmt.Errorf("the encryption key must be %d bytes", KeySize)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("build the cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("build the cipher: %w", err)
	}
	sum := sha256.Sum256(key)
	return &Cipher{aead: aead, keyID: hex.EncodeToString(sum[:4])}, nil
}

// Seal encrypts a value with a random nonce, which is the start of the result. context binds the
// result to the record it belongs to. The key ID is stored next to it.
func (c *Cipher) Seal(plain secret.String, context string) (sealed []byte, keyID string, err error) {
	nonce := make([]byte, c.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, "", fmt.Errorf("make a nonce: %w", err)
	}
	return c.aead.Seal(nonce, nonce, []byte(plain.Reveal()), []byte(c.keyID+" "+context)), c.keyID, nil
}

// Open decrypts a value. It fails for another key or another context.
func (c *Cipher) Open(sealed []byte, keyID, context string) (secret.String, error) {
	if keyID != c.keyID {
		return "", ErrKeyID
	}
	n := c.aead.NonceSize()
	if len(sealed) < n+c.aead.Overhead() {
		return "", ErrDecrypt
	}
	plain, err := c.aead.Open(nil, sealed[:n], sealed[n:], []byte(keyID+" "+context))
	if err != nil {
		return "", ErrDecrypt
	}
	return secret.String(plain), nil
}
