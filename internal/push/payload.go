// SPDX-License-Identifier: Elastic-2.0

package push

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
)

const (
	// Listed is how many mails a notification about several names.
	Listed = 3
	// The longest sender and subject, in characters. With Listed of each the payload stays below
	// the 3993 bytes that the library takes, also when JSON escapes every character.
	maxSender  = 60
	maxSubject = 120

	german = "de-DE"
)

// Mail is what a notification says about one mail.
type Mail struct {
	ID            uuid.UUID
	SenderName    string
	SenderAddress string
	Subject       string
	ReceivedAt    time.Time
}

// message is what the service worker shows.
type message struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	// Path is where a click goes, below the base path of the app.
	Path string `json:"path"`
	// Tag makes a push that is delivered twice show once.
	Tag  string `json:"tag"`
	Lang string `json:"lang"`
}

// cut makes one line of at most limit characters.
func cut(text string, limit int) string {
	text = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, text))
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit-1]) + "…"
}

// Payload is the notification about new mails in the language of the account, "de-DE" or else
// English. It returns nil without a mail.
func Payload(language string, mails []Mail) ([]byte, error) {
	if len(mails) == 0 {
		return nil, nil
	}
	if language != german {
		language = "en-US"
	}
	newest := slices.Clone(mails)
	// The newest first. The ids are in the order of storing.
	slices.SortFunc(newest, func(a, b Mail) int {
		return cmp.Or(b.ReceivedAt.Compare(a.ReceivedAt), strings.Compare(b.ID.String(), a.ID.String()))
	})
	sender := func(m Mail) string { return cut(cmp.Or(strings.TrimSpace(m.SenderName), m.SenderAddress), maxSender) }
	subject := func(m Mail) string {
		if s := cut(m.Subject, maxSubject); s != "" {
			return s
		}
		if language == german {
			return "(kein Betreff)"
		}
		return "(no subject)"
	}
	out := message{Tag: newest[0].ID.String(), Lang: language}
	if len(newest) == 1 {
		out.Title, out.Body, out.Path = sender(newest[0]), subject(newest[0]), "/"+language+"/messages/"+newest[0].ID.String()
		return json.Marshal(out)
	}
	title := "%d new mails"
	if language == german {
		title = "%d neue Mails"
	}
	lines := make([]string, 0, Listed)
	for _, m := range newest[:min(len(newest), Listed)] {
		lines = append(lines, sender(m)+": "+subject(m))
	}
	// The start page leads to today.
	out.Title, out.Body, out.Path = fmt.Sprintf(title, len(newest)), strings.Join(lines, "\n"), "/"+language
	return json.Marshal(out)
}
