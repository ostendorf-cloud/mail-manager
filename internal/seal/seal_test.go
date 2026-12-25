// SPDX-License-Identifier: Elastic-2.0

package seal_test

import (
	"bytes"
	"errors"
	"testing"

	"github.com/ostendorf-cloud/mail-manager/internal/seal"
)

func TestSealAndOpen(t *testing.T) {
	t.Parallel()
	c, err := seal.New(bytes.Repeat([]byte{1}, seal.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	sealed, keyID, err := c.Seal("token", "channel-1")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := c.Open(sealed, keyID, "channel-1"); err != nil || got.Reveal() != "token" {
		t.Errorf("Open = %v", err)
	}
	if _, err := c.Open(sealed, keyID, "channel-2"); !errors.Is(err, seal.ErrDecrypt) {
		t.Errorf("another context: %v", err)
	}
	other, _ := seal.New(bytes.Repeat([]byte{2}, seal.KeySize))
	if _, err := other.Open(sealed, keyID, "channel-1"); !errors.Is(err, seal.ErrKeyID) {
		t.Errorf("another key: %v", err)
	}
}
