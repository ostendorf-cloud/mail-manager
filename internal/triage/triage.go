// SPDX-License-Identifier: Elastic-2.0

// Package triage asks the model about one mail: what it is, what it says, what could be done with it
// and, on request, how a reply could read. The model sees one mail per request, so one mail cannot
// change what is said about another. What it returns is checked field by field and is only ever a
// proposal.
package triage

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ostendorf-cloud/mail-manager/internal/ai"
)

// The size limits of a request. Ollama gives a card with less than 24 GiB 4k tokens of context,
// and its OpenAI compatible API cannot raise it.
const (
	maxTextBytes    = 6000
	maxSenderBytes  = 200
	maxSubjectBytes = 300
	maxFolderBytes  = 60
	maxFolders      = 20
	maxAnswerTokens = 300
	// MaxSummary is the most characters of a summary.
	MaxSummary = 400
)

// The categories of a mail.
const (
	NeedsYou   = "needs_you"
	Info       = "info"
	Newsletter = "newsletter"
	Automated  = "automated"
)

// The actions a model may propose.
const (
	ActionNone     = "none"
	ActionArchive  = "archive"
	ActionMarkRead = "mark_read"
	ActionMove     = "move"
)

//go:embed system.txt
var system string

var schema = json.RawMessage(`{"type":"object","additionalProperties":false,` +
	`"required":["category","summary","action","folder"],"properties":{` +
	`"category":{"type":"string","enum":["needs_you","info","newsletter","automated"]},` +
	`"summary":{"type":"string","maxLength":400},` +
	`"action":{"type":"string","enum":["none","archive","mark_read","move"]},` +
	`"folder":{"type":"integer","minimum":0,"maximum":20}}}`)

// Mail is what the model gets to see of one mail.
type Mail struct {
	SenderName    string
	SenderAddress string
	Subject       string
	Date          time.Time
	Text          string
	// Locale is the language of the summary.
	Locale string
	// Folders are the folders a move may be proposed to.
	Folders []string
}

// Verdict is a checked answer.
type Verdict struct {
	Category string
	Summary  string
	Action   string
	// Folder is set exactly for the action move and is one of the folders of the mail.
	Folder string
}

// Model answers a request. *ai.OpenAICompatible is one.
type Model interface {
	Complete(ctx context.Context, req ai.Request) (string, error)
	Model() string
}

// Triage asks the model, one request at a time in the whole process, because a model on one card
// answers one request at a time.
type Triage struct {
	model Model
	// turn holds one token while nobody asks. urgent has no buffer: only a waiting reply takes
	// from it.
	turn, urgent chan struct{}
}

// New builds a Triage.
func New(model Model) *Triage {
	t := &Triage{model: model, turn: make(chan struct{}, 1), urgent: make(chan struct{})}
	t.turn <- struct{}{}
	return t
}

// wait takes the turn. A summary passes a nil channel for urgent.
func (t *Triage) wait(ctx context.Context, urgent <-chan struct{}) error {
	select {
	case <-urgent:
	case <-t.turn:
	case <-ctx.Done():
		return ctx.Err()
	}
	return nil
}

// release hands the turn to a waiting reply, or puts it back.
func (t *Triage) release() {
	select {
	case t.urgent <- struct{}{}:
	default:
		t.turn <- struct{}{}
	}
}

// Model is the name of the model.
func (t *Triage) Model() string { return t.model.Model() }

// Ask sends one mail to the model. The error is ai.ErrProvider when no answer came and
// ai.ErrAnswer when the answer cannot be used.
func (t *Triage) Ask(ctx context.Context, m Mail) (Verdict, error) {
	if err := t.wait(ctx, nil); err != nil {
		return Verdict{}, err
	}
	defer t.release()
	text, err := t.model.Complete(ctx, Request(m))
	if err != nil {
		return Verdict{}, err
	}
	return parse(text, m)
}

// cut shortens a text to at most n bytes on a character boundary.
func cut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

// The mail is data between these lines. A mail cannot write them itself.
const (
	opening = "<<<MAIL"
	closing = "MAIL>>>"
)

var neutral = strings.NewReplacer("<<<", "‹‹‹", ">>>", "›››", "<|", "‹|", "|>", "|›")

func line(s string, n int) string {
	return cut(neutral.Replace(strings.Join(strings.Fields(s), " ")), n)
}

// Request builds the request for one mail.
func Request(m Mail) ai.Request {
	language := "English"
	if m.Locale == "de-DE" {
		language = "German"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Write the summary in %s.\n", language)
	b.WriteString("Folders:")
	for i, f := range m.Folders {
		if i == maxFolders {
			break
		}
		fmt.Fprintf(&b, "\n%d. %s", i+1, line(f, maxFolderBytes))
	}
	if len(m.Folders) == 0 {
		b.WriteString(" none")
	}
	fmt.Fprintf(&b, "\n%s\nFrom: %s\nDate: %s\nSubject: %s\n\n%s\n%s\n", opening,
		line(m.SenderName+" <"+m.SenderAddress+">", maxSenderBytes), m.Date.Format("Monday, 2006-01-02 15:04"),
		line(m.Subject, maxSubjectBytes), cut(neutral.Replace(m.Text), maxTextBytes), closing)
	return ai.Request{System: system, User: b.String(), MaxTokens: maxAnswerTokens, Schema: schema}
}

// unfence removes the code block that small models like to wrap the object in.
func unfence(text string) string {
	text = strings.TrimSpace(text)
	if rest, ok := strings.CutPrefix(text, "```"); ok {
		rest = strings.TrimPrefix(rest, "json")
		text = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(rest), "```"))
	}
	return text
}

// parse checks every field, also when the provider ignored the schema.
func parse(text string, m Mail) (Verdict, error) {
	var answer struct {
		Category string `json:"category"`
		Summary  string `json:"summary"`
		Action   string `json:"action"`
		Folder   int    `json:"folder"`
	}
	if err := json.Unmarshal([]byte(unfence(text)), &answer); err != nil {
		return Verdict{}, fmt.Errorf("%w: it is not the JSON object", ai.ErrAnswer)
	}
	v := Verdict{Category: answer.Category, Action: answer.Action}
	switch v.Category {
	case NeedsYou, Info, Newsletter, Automated:
	default:
		return Verdict{}, fmt.Errorf("%w: unknown category", ai.ErrAnswer)
	}
	v.Summary = strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if r < 0x20 && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, strings.ToValidUTF8(answer.Summary, ""))), " ")
	if v.Summary == "" || utf8.RuneCountInString(v.Summary) > MaxSummary {
		return Verdict{}, fmt.Errorf("%w: the summary is empty or too long", ai.ErrAnswer)
	}
	switch v.Action {
	case ActionNone, ActionArchive, ActionMarkRead:
	case ActionMove:
		if answer.Folder < 1 || answer.Folder > len(m.Folders) || answer.Folder > maxFolders {
			return Verdict{}, fmt.Errorf("%w: the folder is not in the list", ai.ErrAnswer)
		}
		v.Folder = m.Folders[answer.Folder-1]
	default:
		return Verdict{}, fmt.Errorf("%w: unknown action", ai.ErrAnswer)
	}
	return v, nil
}
