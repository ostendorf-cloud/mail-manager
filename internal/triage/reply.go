// SPDX-License-Identifier: Elastic-2.0

package triage

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/ostendorf-cloud/mail-manager/internal/ai"
)

// The size limits of a request for a reply, for the same 4k tokens of context as a summary.
const (
	maxReplyTextBytes = 5000
	maxReplyTokens    = 800
	// MaxNote is the most characters of the note of the person.
	MaxNote = 1000
	// MaxReply is the most characters of a proposed reply.
	MaxReply = 4000
)

//go:embed reply.txt
var replySystem string

var replySchema = json.RawMessage(`{"type":"object","additionalProperties":false,` +
	`"required":["reply"],"properties":{"reply":{"type":"string","maxLength":4000}}}`)

// The note of the person is between these lines.
const (
	noteOpening = "<<<NOTE"
	noteClosing = "NOTE>>>"
)

// ReplyMail is what the model gets to see to propose a reply.
type ReplyMail struct {
	SenderName    string
	SenderAddress string
	Subject       string
	Date          time.Time
	Text          string
	// Note says what the reply shall say. It may be empty.
	Note string
}

// ReplyRequest builds the request for the reply to one mail.
func ReplyRequest(m ReplyMail) ai.Request {
	var b strings.Builder
	note := m.Note
	if r := []rune(note); len(r) > MaxNote {
		note = string(r[:MaxNote])
	}
	if note = strings.TrimSpace(note); note != "" {
		fmt.Fprintf(&b, "%s\n%s\n%s\n", noteOpening, neutral.Replace(note), noteClosing)
	}
	fmt.Fprintf(&b, "%s\nFrom: %s\nDate: %s\nSubject: %s\n\n%s\n%s\n", opening,
		line(m.SenderName+" <"+m.SenderAddress+">", maxSenderBytes), m.Date.Format("Monday, 2006-01-02 15:04"),
		line(m.Subject, maxSubjectBytes), cut(neutral.Replace(m.Text), maxReplyTextBytes), closing)
	return ai.Request{System: replySystem, User: b.String(), MaxTokens: maxReplyTokens, Schema: replySchema}
}

// Reply asks the model for the text of a reply. A person waits for it, so it takes the next turn,
// before every waiting summary. The error is ai.ErrProvider when no answer came and ai.ErrAnswer
// when the answer cannot be used.
func (t *Triage) Reply(ctx context.Context, m ReplyMail) (string, error) {
	if err := t.wait(ctx, t.urgent); err != nil {
		return "", err
	}
	defer t.release()
	text, err := t.model.Complete(ctx, ReplyRequest(m))
	if err != nil {
		return "", err
	}
	return parseReply(text)
}

// parseReply checks the answer. Line breaks stay, other control characters go.
func parseReply(text string) (string, error) {
	var answer struct {
		Reply string `json:"reply"`
	}
	if err := json.Unmarshal([]byte(unfence(text)), &answer); err != nil {
		return "", fmt.Errorf("%w: it is not the JSON object", ai.ErrAnswer)
	}
	reply := strings.ReplaceAll(strings.ReplaceAll(strings.ToValidUTF8(answer.Reply, ""), "\r\n", "\n"), "\r", "\n")
	reply = strings.TrimSpace(strings.Map(func(r rune) rune {
		if r != '\n' && unicode.IsControl(r) {
			return -1
		}
		return r
	}, reply))
	if reply == "" || utf8.RuneCountInString(reply) > MaxReply {
		return "", fmt.Errorf("%w: the reply is empty or too long", ai.ErrAnswer)
	}
	return reply, nil
}
