// SPDX-License-Identifier: Elastic-2.0

package worker

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/mail-manager/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/mail-manager/internal/rules"
)

const (
	// RuleWindow is how far back a change of the rules reaches.
	RuleWindow = 7 * 24 * time.Hour
	// maxRuleMessages is far above the mail of one person in RuleWindow.
	maxRuleMessages = 50000
)

func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}

// ToRule is a stored rule.
func ToRule(r sqlcgen.Rule) rules.Rule {
	return rules.Rule{
		ID: r.ID, MailboxID: deref(r.MailboxID),
		Conditions: rules.Conditions{
			Sender: deref(r.Sender), Recipient: deref(r.Recipient), Subject: deref(r.Subject), ListID: deref(r.ListID),
			GithubOwner: deref(r.GithubOwner), GithubRepository: deref(r.GithubRepository),
			GithubReason: deref(r.GithubReason), GithubKind: deref(r.GithubKind),
		},
		Category: r.Category, Action: r.Action, Folder: deref(r.TargetFolder), Notify: r.Notify, AlsoMarkRead: r.AlsoMarkRead,
		Automatic: r.Automatic, Held: r.HeldAt != nil,
	}
}

// LoadRules reads the rules of a person in their order.
func LoadRules(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID) ([]rules.Rule, error) {
	rows, err := q.ListRules(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]rules.Rule, 0, len(rows))
	for _, r := range rows {
		out = append(out, ToRule(r))
	}
	return out, nil
}

// changes collects what a change of the rules does to stored mail, one statement per kind.
type changes struct {
	stored    sqlcgen.SetMessagesRuleParams
	obsolete  []uuid.UUID
	proposals sqlcgen.InsertRuleProposalsParams
}

func (c *changes) store(id uuid.UUID, state, category string, rule uuid.UUID) {
	c.stored.Ids = append(c.stored.Ids, id)
	c.stored.States = append(c.stored.States, state)
	c.stored.Categories = append(c.stored.Categories, category)
	c.stored.RuleIds = append(c.stored.RuleIds, rule)
}

func (c *changes) propose(message uuid.UUID, rule uuid.UUID, kind, folder string, alsoMarkRead bool) {
	c.proposals.Ids = append(c.proposals.Ids, uuid.Must(uuid.NewV7()))
	c.proposals.MessageIds = append(c.proposals.MessageIds, message)
	c.proposals.Kinds = append(c.proposals.Kinds, kind)
	c.proposals.Folders = append(c.proposals.Folders, folder)
	c.proposals.RuleIds = append(c.proposals.RuleIds, rule)
	c.proposals.AlsoMarkReads = append(c.proposals.AlsoMarkReads, alsoMarkRead)
}

// same says whether two rules say the same about a mail. The switch alone changes no proposal.
func same(a, b rules.Rule) bool {
	a.Automatic, a.Held, b.Automatic, b.Held = false, false, false, false
	return a == b
}

// change says what a mail becomes when the rule that matches it changes from before to after.
func (c *changes) change(m sqlcgen.ListRuleMessagesRow, mail rules.Mail, before, after []rules.Rule, box rules.Mailbox) {
	old, had := rules.Match(before, mail)
	rule, has := rules.Match(after, mail)
	// The switch of a notification changes nothing about stored mail, so it closes no proposal.
	old.Notify = rule.Notify
	if (!had && !has) || (had && has && same(old, rule)) {
		return
	}
	if m.OpenKind != "" {
		c.obsolete = append(c.obsolete, m.ID)
	}
	// A summary and the state that goes with it stay. A mail that could not be summarized stays so.
	summarized := m.State == "summarized"
	if !has {
		switch {
		case m.ListID != "":
			out := rules.Decide(nil, mail, box)
			c.store(m.ID, out.State, out.Category, uuid.Nil)
		case summarized:
			c.store(m.ID, m.State, deref(m.Category), uuid.Nil)
		case m.State == "failed":
			c.store(m.ID, m.State, "", uuid.Nil)
		default:
			c.store(m.ID, rules.Pending, "", uuid.Nil)
		}
		return
	}
	out := rules.Decide(&rule, mail, box)
	if summarized || (m.State == "failed" && out.State == rules.Pending) {
		out.State = m.State
	}
	c.store(m.ID, out.State, out.Category, rule.ID)
	if out.Action != "" {
		c.propose(m.ID, rule.ID, out.Action, out.Folder, out.AlsoMarkRead)
	}
}

// ReapplyRules brings the stored mail up to date after a change of the rules, from the rules before
// to those after it. It looks at mail of the inbox of the last RuleWindow and never at mail the
// person decided about. It runs in the transaction of the change, after LockUser. A rule that is
// deleted is still stored then.
func ReapplyRules(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID, now time.Time, before, after []rules.Rule) error {
	boxes, err := q.ListMailboxes(ctx, userID)
	if err != nil {
		return err
	}
	able := map[uuid.UUID]rules.Mailbox{}
	for _, b := range boxes {
		able[b.ID] = abilities(b)
	}
	messages, err := q.ListRuleMessages(ctx, sqlcgen.ListRuleMessagesParams{UserID: userID, Since: now.Add(-RuleWindow), MaxRows: maxRuleMessages})
	if err != nil {
		return err
	}
	var c changes
	for _, m := range messages {
		c.change(m, rules.Mail{
			MailboxID: m.MailboxID, SenderAddress: m.SenderAddress, Recipients: m.Recipients, Subject: m.Subject,
			ListID: m.ListID, GithubReason: m.GithubReason, GithubKind: m.GithubKind, Seen: m.Seen,
		}, before, after, able[m.MailboxID])
	}
	if len(c.obsolete) > 0 {
		if err := q.ObsoleteMessageProposals(ctx, sqlcgen.ObsoleteMessageProposalsParams{UserID: userID, MessageIds: c.obsolete, Now: &now}); err != nil {
			return err
		}
	}
	if len(c.stored.Ids) > 0 {
		c.stored.UserID = userID
		if err := q.SetMessagesRule(ctx, c.stored); err != nil {
			return err
		}
	}
	if len(c.proposals.Ids) > 0 {
		c.proposals.UserID, c.proposals.CreatedAt = userID, now
		return q.InsertRuleProposals(ctx, c.proposals)
	}
	return nil
}
