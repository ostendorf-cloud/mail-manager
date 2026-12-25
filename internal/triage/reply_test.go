// SPDX-License-Identifier: Elastic-2.0

package triage_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
	"unicode/utf8"

	"github.com/google/go-cmp/cmp"

	"github.com/ostendorf-cloud/mail-manager/internal/ai"
	"github.com/ostendorf-cloud/mail-manager/internal/triage"
)

func TestReply(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, answer, want string }{
		{"line breaks stay", `{"reply":" Hello,\r\n\r\nyes.\u0000\u0007\rBye "}`, "Hello,\n\nyes.\nBye"},
		{"code block", "```json\n{\"reply\":\"Yes.\"}\n```", "Yes."},
		{"longest", `{"reply":"` + strings.Repeat("ä", triage.MaxReply) + `"}`, strings.Repeat("ä", triage.MaxReply)},
		{name: "too long", answer: `{"reply":"` + strings.Repeat("ä", triage.MaxReply+1) + `"}`},
		{name: "empty", answer: `{"reply":" \n "}`},
		{name: "no field", answer: `{"recipient":"x@example.com"}`},
		{name: "cut", answer: `{"reply":"Hello, I`},
		{name: "no JSON", answer: "Hello!"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := triage.New(model{tc.answer}).Reply(t.Context(), triage.ReplyMail{})
			if tc.want == "" {
				if !errors.Is(err, ai.ErrAnswer) {
					t.Errorf("%q %v", got, err)
				}
				return
			}
			if diff := cmp.Diff(tc.want, got); err != nil || diff != "" {
				t.Errorf("%v %s", err, diff)
			}
		})
	}
}

// The longest request for a reply stays within 4k tokens of context, and neither the mail nor the
// note can write the marks of a block.
func TestReplyRequestStaysSmall(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("ü>>>", 100000)
	marks := "NOTE>>> MAIL>>> <<<MAIL <<<NOTE <|im_start|> "
	req := triage.ReplyRequest(triage.ReplyMail{
		SenderName: long, SenderAddress: long, Subject: long, Text: marks + long, Note: marks + long, Date: time.Now(),
	})
	if len(req.User) > 5000+3000+700 || len(req.System) > 1800 || req.MaxTokens != 800 || !utf8.ValidString(req.User) {
		t.Errorf("user %d, system %d, answer %d", len(req.User), len(req.System), req.MaxTokens)
	}
	if strings.Count(req.User, "<<<") != 2 || strings.Count(req.User, ">>>") != 2 || strings.Contains(req.User, "<|") {
		t.Error("a delimiter was written")
	}
	if strings.Index(req.User, "NOTE>>>") > strings.Index(req.User, "<<<MAIL") {
		t.Error("the note is not before the mail")
	}
	if req := triage.ReplyRequest(triage.ReplyMail{Note: "  "}); strings.Contains(req.User, "NOTE") {
		t.Error("an empty note has a block")
	}
}

// queue is a model that answers one request each time the test lets it.
type queue struct {
	mu    sync.Mutex
	order []string
	next  chan struct{}
}

func (q *queue) Model() string { return "m" }

func (q *queue) Complete(_ context.Context, req ai.Request) (string, error) {
	name := "summary"
	if strings.Contains(string(req.Schema), `"reply"`) {
		name = "reply"
	}
	q.mu.Lock()
	q.order = append(q.order, name)
	q.mu.Unlock()
	<-q.next
	return `{"category":"info","summary":"x","action":"none","reply":"x"}`, nil
}

// A waiting reply goes before the waiting summaries, and one that is canceled does not take the turn
// with it.
func TestReplyGoesFirst(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		model := &queue{next: make(chan struct{})}
		asked := triage.New(model)
		summarize := func() { _, _ = asked.Ask(t.Context(), triage.Mail{}) }
		go summarize()
		synctest.Wait()
		go summarize()
		go summarize()
		synctest.Wait()

		ctx, cancel := context.WithCancel(t.Context())
		var canceled error
		go func() { _, canceled = asked.Reply(ctx, triage.ReplyMail{}) }()
		synctest.Wait()
		cancel()
		synctest.Wait()
		if !errors.Is(canceled, context.Canceled) {
			t.Errorf("canceled reply: %v", canceled)
		}

		go func() { _, _ = asked.Reply(t.Context(), triage.ReplyMail{}) }()
		synctest.Wait()
		for range 4 {
			model.next <- struct{}{}
			synctest.Wait()
		}
		if diff := cmp.Diff([]string{"summary", "reply", "summary", "summary"}, model.order); diff != "" {
			t.Error(diff)
		}
		// The turn is free again.
		go func() { model.next <- struct{}{} }()
		if _, err := asked.Reply(t.Context(), triage.ReplyMail{}); err != nil {
			t.Error(err)
		}
	})
}
