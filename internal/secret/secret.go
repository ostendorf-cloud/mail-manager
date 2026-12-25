// SPDX-License-Identifier: Elastic-2.0

// Package secret holds the type of a value that never prints itself.
package secret

import (
	"fmt"
	"log/slog"
)

const redacted = "[redacted]"

// String is a secret. It never shows itself in a log line, an error or an encoded document.
type String string

// String hides the value.
func (String) String() string { return redacted }

// GoString hides the value.
func (String) GoString() string { return redacted }

// Format hides the value for every verb of fmt.
func (String) Format(f fmt.State, _ rune) { _, _ = f.Write([]byte(redacted)) }

// MarshalJSON hides the value.
func (String) MarshalJSON() ([]byte, error) { return []byte(`"` + redacted + `"`), nil }

// MarshalText hides the value in other text encodings.
func (String) MarshalText() ([]byte, error) { return []byte(redacted), nil }

// LogValue hides the value in a structured log line.
func (String) LogValue() slog.Value { return slog.StringValue(redacted) }

// Reveal returns the value.
func (s String) Reveal() string { return string(s) }
