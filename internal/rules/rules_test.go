// SPDX-License-Identifier: Elastic-2.0

package rules_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/ostendorf-cloud/mail-manager/internal/rules"
	"github.com/ostendorf-cloud/mail-manager/internal/triage"
)

var box = uuid.MustParse("01900000-0000-7000-8000-000000000001")

func TestMatch(t *testing.T) {
	t.Parallel()
	mail := rules.Mail{
		MailboxID: box, SenderAddress: "Notifications@Mail.Example.com", Recipients: []string{"team@example.org", "me@example.net"},
		Subject: "[tool] Release v1.2.0", ListID: "my.tool.io.acme.github.com", GithubReason: "mention subscribed", GithubKind: "release",
	}
	type c = rules.Conditions
	for name, tc := range map[string]struct {
		rule rules.Rule
		want bool
	}{
		"sender address":       {rule: rules.Rule{Conditions: c{Sender: "notifications@mail.example.com"}}, want: true},
		"another address":      {rule: rules.Rule{Conditions: c{Sender: "other@mail.example.com"}}},
		"sender domain":        {rule: rules.Rule{Conditions: c{Sender: "mail.example.com"}}, want: true},
		"sender subdomain":     {rule: rules.Rule{Conditions: c{Sender: "example.com"}}, want: true},
		"domain with an at":    {rule: rules.Rule{Conditions: c{Sender: "@example.com"}}, want: true},
		"look-alike domain":    {rule: rules.Rule{Conditions: c{Sender: "ail.example.com"}}},
		"one recipient":        {rule: rules.Rule{Conditions: c{Recipient: "ME@example.net"}}, want: true},
		"recipient domain":     {rule: rules.Rule{Conditions: c{Recipient: "example.org"}}, want: true},
		"no recipient":         {rule: rules.Rule{Conditions: c{Recipient: "you@example.net"}}},
		"subject":              {rule: rules.Rule{Conditions: c{Subject: "release V1"}}, want: true},
		"not in the subject":   {rule: rules.Rule{Conditions: c{Subject: "security"}}},
		"list":                 {rule: rules.Rule{Conditions: c{ListID: "MY.tool.io.acme.github.com"}}, want: true},
		"part of a list":       {rule: rules.Rule{Conditions: c{ListID: "acme.github.com"}}},
		"owner":                {rule: rules.Rule{Conditions: c{GithubOwner: "ACME"}}, want: true},
		"another owner":        {rule: rules.Rule{Conditions: c{GithubOwner: "io"}}},
		"repository with dots": {rule: rules.Rule{Conditions: c{GithubOwner: "acme", GithubRepository: "my.tool.io"}}, want: true},
		"part of a repository": {rule: rules.Rule{Conditions: c{GithubOwner: "acme", GithubRepository: "tool.io"}}},
		"one of the reasons":   {rule: rules.Rule{Conditions: c{GithubReason: "subscribed"}}, want: true},
		"another reason":       {rule: rules.Rule{Conditions: c{GithubReason: "assign"}}},
		"kind":                 {rule: rules.Rule{Conditions: c{GithubKind: "release"}}, want: true},
		"another kind":         {rule: rules.Rule{Conditions: c{GithubKind: "ci"}}},
		"all must match":       {rule: rules.Rule{Conditions: c{GithubOwner: "acme", GithubKind: "release", Subject: "v1"}}, want: true},
		"one of all does not":  {rule: rules.Rule{Conditions: c{GithubOwner: "acme", GithubKind: "release", Subject: "v2"}}},
		"its mailbox":          {rule: rules.Rule{MailboxID: box, Conditions: c{GithubKind: "release"}}, want: true},
		"another mailbox":      {rule: rules.Rule{MailboxID: uuid.New(), Conditions: c{GithubKind: "release"}}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if _, got := rules.Match([]rules.Rule{tc.rule}, mail); got != tc.want {
				t.Errorf("matches: %v", got)
			}
		})
	}
}

// An exception stands before the rule it is an exception of.
func TestMatchTakesTheFirst(t *testing.T) {
	t.Parallel()
	exception := rules.Rule{ID: uuid.New(), Conditions: rules.Conditions{GithubKind: "release"}, Action: rules.Keep}
	all := rules.Rule{ID: uuid.New(), Conditions: rules.Conditions{GithubOwner: "acme"}, Action: rules.Archive}
	release := rules.Mail{ListID: "tool.acme.github.com", GithubKind: "release"}
	for _, tc := range []struct {
		order []rules.Rule
		want  uuid.UUID
	}{{[]rules.Rule{exception, all}, exception.ID}, {[]rules.Rule{all, exception}, all.ID}} {
		if got, ok := rules.Match(tc.order, release); !ok || got.ID != tc.want {
			t.Errorf("%v %v", got.ID, ok)
		}
	}
	if _, ok := rules.Match([]rules.Rule{exception, all}, rules.Mail{ListID: "tool.other.github.com"}); ok {
		t.Error("a mail without a rule has one")
	}
}

func TestDecide(t *testing.T) {
	t.Parallel()
	id := uuid.New()
	able := rules.Mailbox{Move: true, Archive: true}
	personal, list, read := rules.Mail{}, rules.Mail{ListID: "l"}, rules.Mail{Seen: true}
	rule := func(category, action, folder string) *rules.Rule {
		return &rules.Rule{ID: id, Category: category, Action: action, Folder: folder}
	}
	for name, tc := range map[string]struct {
		rule *rules.Rule
		mail rules.Mail
		box  rules.Mailbox
		want rules.Outcome
	}{
		"personal without a rule": {mail: personal, box: able, want: rules.Outcome{State: "pending"}},
		"list without a rule":     {mail: list, box: able, want: rules.Outcome{State: "grouped", Category: "automated"}},
		"personal that stays": {
			rule: rule("info", "keep", ""), mail: personal, box: able,
			want: rules.Outcome{State: "pending", Category: "info", RuleID: id},
		},
		"personal that is filed": {
			rule: rule("info", "move", "F"), mail: personal, box: able,
			want: rules.Outcome{State: "ruled", Category: "info", RuleID: id, Action: "move", Folder: "F"},
		},
		"automatic list": {
			rule: rule("automated", "archive", ""), mail: list, box: able,
			want: rules.Outcome{State: "grouped", Category: "automated", RuleID: id, Action: "archive"},
		},
		"automatic list that stays": {
			rule: rule("automated", "keep", ""), mail: list, box: able,
			want: rules.Outcome{State: "grouped", Category: "automated", RuleID: id},
		},
		"list in another category": {
			rule: rule("info", "keep", ""), mail: list, box: able,
			want: rules.Outcome{State: "ruled", Category: "info", RuleID: id},
		},
		"list in another category with an action": {
			rule: rule("needs_you", "mark_read", ""), mail: list, box: able,
			want: rules.Outcome{State: "ruled", Category: "needs_you", RuleID: id, Action: "mark_read"},
		},
		"without MOVE": {
			rule: rule("info", "move", "F"), mail: personal, box: rules.Mailbox{Archive: true},
			want: rules.Outcome{State: "ruled", Category: "info", RuleID: id},
		},
		"without an archive folder": {
			rule: rule("info", "archive", ""), mail: personal, box: rules.Mailbox{Move: true},
			want: rules.Outcome{State: "ruled", Category: "info", RuleID: id},
		},
		"read already": {
			rule: rule("info", "mark_read", ""), mail: read, box: able,
			want: rules.Outcome{State: "ruled", Category: "info", RuleID: id},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if diff := cmp.Diff(tc.want, rules.Decide(tc.rule, tc.mail, tc.box)); diff != "" {
				t.Error(diff)
			}
		})
	}
}

func TestNormalize(t *testing.T) {
	t.Parallel()
	valid := rules.Rule{MailboxID: box, Conditions: rules.Conditions{Sender: " a@example.com "}, Category: "info", Action: "move", Folder: "F"}
	got, err := rules.Normalize(valid)
	if err != nil || got.Sender != "a@example.com" {
		t.Fatalf("%+v %v", got, err)
	}
	for name, change := range map[string]func(*rules.Rule){
		"no condition":                      func(r *rules.Rule) { r.Sender = "  " },
		"repository alone":                  func(r *rules.Rule) { r.GithubRepository = "r" },
		"unknown kind":                      func(r *rules.Rule) { r.GithubKind = "other" },
		"unknown category":                  func(r *rules.Rule) { r.Category = "other" },
		"unknown action":                    func(r *rules.Rule) { r.Action, r.Folder = "delete", "" },
		"folder without move":               func(r *rules.Rule) { r.Action = "archive" },
		"move without folder":               func(r *rules.Rule) { r.Folder = "" },
		"move into the inbox":               func(r *rules.Rule) { r.Folder = "Inbox" },
		"move without mailbox":              func(r *rules.Rule) { r.MailboxID = uuid.Nil },
		"too long":                          func(r *rules.Rule) { r.Subject = strings.Repeat("x", 201) },
		"a control character in the folder": func(r *rules.Rule) { r.Folder = "a\x00b" },
		"a control character":               func(r *rules.Rule) { r.Subject = "a\x00b" },
	} {
		r := valid
		change(&r)
		var invalid rules.Invalid
		if _, err := rules.Normalize(r); !errors.As(err, &invalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func decisions(n int, mail rules.Mail, action, folder string, start int) []rules.Decision {
	var out []rules.Decision
	for i := range n {
		out = append(out, rules.Decision{
			Mail: mail, MessageID: uuid.Must(uuid.NewV7()), Category: "newsletter", Action: action, Folder: folder,
			DecidedAt: time.Date(2026, 1, 1, 0, start+i, 0, 0, time.UTC),
		})
	}
	return out
}

func TestSuggest(t *testing.T) {
	t.Parallel()
	personal := rules.Mail{MailboxID: box, SenderAddress: "News@example.com"}
	github := rules.Mail{MailboxID: box, SenderAddress: "notifications@github.com", ListID: "tool.acme.github.com", GithubKind: "ci"}
	list := rules.Mail{MailboxID: box, ListID: "list.example.com"}
	type c = rules.Conditions
	rule := func(conditions c, category, action, folder string) []rules.Rule {
		return []rules.Rule{{MailboxID: box, Conditions: conditions, Category: category, Action: action, Folder: folder}}
	}
	for name, tc := range map[string]struct {
		decisions []rules.Decision
		rules     []rules.Rule
		want      []rules.Rule
	}{
		"four":  {decisions: decisions(4, personal, "archive", "", 0)},
		"five":  {decisions: decisions(5, personal, "archive", "", 0), want: rule(c{Sender: "news@example.com"}, "newsletter", "archive", "")},
		"mixed": {decisions: append(decisions(4, personal, "archive", "", 1), decisions(1, personal, "keep", "", 0)...)},
		"the latest five count": {
			decisions: append(decisions(5, personal, "keep", "", 10), decisions(3, personal, "archive", "", 0)...),
			want:      rule(c{Sender: "news@example.com"}, "newsletter", "keep", ""),
		},
		"two folders": {decisions: append(decisions(4, personal, "move", "A", 1), decisions(1, personal, "move", "B", 0)...)},
		"GitHub": {
			decisions: decisions(5, github, "move", "F", 0),
			want:      rule(c{GithubOwner: "acme", GithubRepository: "tool", GithubKind: "ci"}, "automated", "move", "F"),
		},
		"a list that stays": {decisions: decisions(5, list, "keep", "", 0), want: rule(c{ListID: "list.example.com"}, "info", "keep", "")},
		"a rule does it already": {
			decisions: decisions(5, personal, "archive", "", 0),
			rules:     rule(c{Sender: "example.com"}, "info", "archive", ""),
		},
		"a rule does another thing": {
			decisions: decisions(5, personal, "keep", "", 0), rules: rule(c{Sender: "example.com"}, "info", "archive", ""),
			want: rule(c{Sender: "news@example.com"}, "newsletter", "keep", ""),
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var got []rules.Rule
			for _, s := range rules.Suggest(tc.decisions, tc.rules, nil) {
				got = append(got, s.Rule)
				if len(s.Decisions) != 5 {
					t.Errorf("%d decisions", len(s.Decisions))
				}
				if again := rules.Suggest(tc.decisions, tc.rules, [][]byte{s.Fingerprint}); len(again) != 0 {
					t.Errorf("a refused suggestion comes back: %v", again)
				}
			}
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Error(diff)
			}
		})
	}
}

func TestNotify(t *testing.T) {
	t.Parallel()
	rule := rules.Rule{Conditions: rules.Conditions{Subject: "Release"}, Category: triage.Info, Action: rules.Keep, Notify: true}
	for name, tc := range map[string]struct {
		rule rules.Rule
		mail rules.Mail
		want bool
	}{
		"an unread mail":           {rule, rules.Mail{}, true},
		"an unread mail of a list": {rule, rules.Mail{ListID: "a.example.com"}, true},
		"a read mail":              {rule, rules.Mail{Seen: true}, false},
		"without the switch":       {rules.Rule{Category: triage.Info, Action: rules.Keep}, rules.Mail{}, false},
		"another action":           {rules.Rule{Category: triage.Info, Action: rules.MarkRead, Notify: true}, rules.Mail{}, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := rules.Decide(&tc.rule, tc.mail, rules.Mailbox{}).Notify; got != tc.want {
				t.Errorf("notify = %v", got)
			}
		})
	}
	if rules.Decide(nil, rules.Mail{}, rules.Mailbox{}).Notify {
		t.Error("a mail without a rule notifies")
	}
	if got, err := rules.Normalize(rule); err != nil || !got.Notify {
		t.Errorf("keep: %v %v", got.Notify, err)
	}
	for _, action := range []string{rules.Archive, rules.MarkRead} {
		wrong := rule
		wrong.Action = action
		var invalid rules.Invalid
		if _, err := rules.Normalize(wrong); !errors.As(err, &invalid) {
			t.Errorf("%s with notify: %v", action, err)
		}
	}
}

func TestAlsoMarkRead(t *testing.T) {
	t.Parallel()
	rule := rules.Rule{Conditions: rules.Conditions{Sender: "a@example.com"}, Category: "info", Action: rules.Archive, AlsoMarkRead: true}
	if _, err := rules.Normalize(rule); err != nil {
		t.Errorf("archive: %v", err)
	}
	out := rules.Decide(&rule, rules.Mail{}, rules.Mailbox{Move: true, Archive: true})
	if out.Action != rules.Archive || !out.AlsoMarkRead {
		t.Errorf("outcome: %+v", out)
	}
	if out := rules.Decide(&rule, rules.Mail{}, rules.Mailbox{}); out.AlsoMarkRead {
		t.Errorf("without MOVE: %+v", out)
	}
	for _, action := range []string{rules.Keep, rules.MarkRead} {
		rule.Action = action
		if _, err := rules.Normalize(rule); err == nil {
			t.Errorf("%s is accepted", action)
		}
	}
}
