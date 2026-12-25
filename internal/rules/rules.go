// SPDX-License-Identifier: Elastic-2.0

// Package rules sorts mail by the fixed conditions a person entered, and finds rules to suggest
// from their decisions. No rule and no decision goes to the model. A rule proposes. It acts by itself
// only when the person switched that on for it, and then only archives, moves or marks as read.
package rules

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/mail-manager/internal/triage"
)

// Limit is the most rules of one person.
const Limit = 200

// The actions of a rule. Keep leaves the mail in the inbox and proposes nothing.
const (
	Keep     = "keep"
	Archive  = "archive"
	Move     = "move"
	MarkRead = "mark_read"
)

// Conditions are what a rule asks of a mail. All that are set must match.
type Conditions struct {
	Sender           string
	Recipient        string
	Subject          string
	ListID           string
	GithubOwner      string
	GithubRepository string
	GithubReason     string
	GithubKind       string
}

// Rule says what a matching mail is and what could be done with it.
type Rule struct {
	ID uuid.UUID
	// MailboxID is uuid.Nil for a rule of all mailboxes.
	MailboxID uuid.UUID
	Conditions
	Category string
	Action   string
	// Folder is set exactly for the action move.
	Folder string
	// Notify sends a web push for a new mail that matches. Only for the action keep.
	Notify bool
	// AlsoMarkRead marks a mail as read that the rule archives or moves.
	AlsoMarkRead bool
	// Automatic says that the rule acts without a click. Held says that it waits for the person,
	// because more mail matched than it may change at once. Neither changes what a rule matches.
	Automatic bool
	Held      bool
}

// Mail is what the conditions look at.
type Mail struct {
	MailboxID     uuid.UUID
	SenderAddress string
	Recipients    []string
	Subject       string
	ListID        string
	// GithubReason holds the reasons separated by spaces.
	GithubReason string
	GithubKind   string
	Seen         bool
}

// GitHub is the owner and the repository of a mail of GitHub, from its List-Id in the form
// repository.owner.github.com. Both are empty for other mail.
func GitHub(listID string) (owner, repository string) {
	const suffix = ".github.com"
	if len(listID) <= len(suffix) || !strings.EqualFold(listID[len(listID)-len(suffix):], suffix) {
		return "", ""
	}
	name := listID[:len(listID)-len(suffix)]
	// A repository name may hold dots, the name of an owner cannot.
	dot := strings.LastIndexByte(name, '.')
	if dot <= 0 || dot == len(name)-1 {
		return "", ""
	}
	return name[dot+1:], name[:dot]
}

// address compares a condition with an address: with an @ inside the whole address, otherwise the
// domain with its subdomains.
func address(condition, address string) bool {
	condition = strings.ToLower(strings.TrimPrefix(condition, "@"))
	address = strings.ToLower(address)
	if strings.Contains(condition, "@") {
		return address == condition
	}
	_, domain, ok := strings.Cut(address, "@")
	return ok && (domain == condition || strings.HasSuffix(domain, "."+condition))
}

func (r Rule) matches(m Mail) bool {
	owner, repository := GitHub(m.ListID)
	equal := func(condition, value string) bool { return condition == "" || strings.EqualFold(condition, value) }
	switch {
	case r.MailboxID != uuid.Nil && r.MailboxID != m.MailboxID,
		r.Sender != "" && !address(r.Sender, m.SenderAddress),
		r.Recipient != "" && !slices.ContainsFunc(m.Recipients, func(a string) bool { return address(r.Recipient, a) }),
		r.Subject != "" && !strings.Contains(strings.ToLower(m.Subject), strings.ToLower(r.Subject)),
		!equal(r.ListID, m.ListID),
		!equal(r.GithubOwner, owner),
		!equal(r.GithubRepository, repository),
		r.GithubReason != "" && !slices.ContainsFunc(strings.Fields(m.GithubReason), func(reason string) bool {
			return strings.EqualFold(reason, r.GithubReason)
		}),
		!equal(r.GithubKind, m.GithubKind):
		return false
	}
	return true
}

// Match is the first rule that matches. The rules are in their order.
func Match(rules []Rule, m Mail) (Rule, bool) {
	for _, r := range rules {
		if r.matches(m) {
			return r, true
		}
	}
	return Rule{}, false
}

// Mailbox is what a mailbox can carry out.
type Mailbox struct {
	// Move says that the server has the extension MOVE.
	Move bool
	// Archive says that an archive folder is known.
	Archive bool
}

// Why a mailbox cannot carry out an action.
const (
	MoveNotSupported = "move_not_supported"
	ArchiveUnknown   = "archive_unknown"
)

// Missing says why the mailbox cannot carry out an action, or nothing.
func Missing(action string, box Mailbox) string {
	switch {
	case action != Archive && action != Move:
		return ""
	case !box.Move:
		return MoveNotSupported
	case action == Archive && !box.Archive:
		return ArchiveUnknown
	}
	return ""
}

// The states of a mail before the model was asked.
const (
	Pending = "pending"
	Grouped = "grouped"
	Ruled   = "ruled"
)

// Outcome is what is stored for a new mail.
type Outcome struct {
	State string
	// Category is empty while the model has to say it.
	Category string
	// RuleID is uuid.Nil when no rule decided.
	RuleID uuid.UUID
	// Action is the proposal, empty without one.
	Action string
	Folder string
	// Notify says that the person gets a notification about the mail.
	Notify       bool
	AlsoMarkRead bool
}

// Decide applies the rule that matched, or nil, to a mail.
func Decide(rule *Rule, m Mail, box Mailbox) Outcome {
	list := m.ListID != ""
	if rule == nil {
		if list {
			return Outcome{State: Grouped, Category: triage.Automated}
		}
		return Outcome{State: Pending}
	}
	out := Outcome{State: Ruled, Category: rule.Category, RuleID: rule.ID}
	// A mail that was already read is no news.
	out.Notify = rule.Notify && rule.Action == Keep && !m.Seen
	switch {
	case list && rule.Category == triage.Automated:
		out.State = Grouped
	case !list && rule.Action == Keep:
		// Mail that stays is mail the person wants to read about.
		out.State = Pending
	}
	if rule.Action != Keep && Missing(rule.Action, box) == "" && (rule.Action != MarkRead || !m.Seen) {
		out.Action, out.Folder, out.AlsoMarkRead = rule.Action, rule.Folder, rule.AlsoMarkRead
	}
	return out
}

// Invalid says what is wrong with a rule.
type Invalid string

func (i Invalid) Error() string { return string(i) }

// Normalize trims a rule a person entered and checks it.
func Normalize(r Rule) (Rule, error) {
	set := 0
	for _, c := range []struct {
		value *string
		max   int
	}{
		{&r.Sender, 320},
		{&r.Recipient, 320},
		{&r.Subject, 200},
		{&r.ListID, 255},
		{&r.GithubOwner, 100},
		{&r.GithubRepository, 100},
		{&r.GithubReason, 64},
		{&r.GithubKind, 12},
	} {
		*c.value = strings.TrimSpace(*c.value)
		if !utf8.ValidString(*c.value) || strings.ContainsFunc(*c.value, unicode.IsControl) {
			return Rule{}, Invalid("A condition holds a character that is not allowed.")
		}
		if utf8.RuneCountInString(*c.value) > c.max {
			return Rule{}, Invalid("A condition is too long.")
		}
		if *c.value != "" {
			set++
		}
	}
	switch {
	case set == 0:
		return Rule{}, Invalid("A rule needs at least one condition.")
	case r.GithubRepository != "" && r.GithubOwner == "":
		return Rule{}, Invalid("A repository needs its owner.")
	case !slices.Contains([]string{"", "issue", "pull_request", "release", "ci"}, r.GithubKind):
		return Rule{}, Invalid("The kind of GitHub mail is not one of the list.")
	case !slices.Contains([]string{triage.NeedsYou, triage.Info, triage.Newsletter, triage.Automated}, r.Category):
		return Rule{}, Invalid("The category is not one of the list.")
	case !slices.Contains([]string{Keep, Archive, Move, MarkRead}, r.Action):
		return Rule{}, Invalid("The action is not one of the list.")
	case r.AlsoMarkRead && r.Action != Archive && r.Action != Move:
		return Rule{}, Invalid("Only archive and move can also mark as read.")
	case !utf8.ValidString(r.Folder) || strings.ContainsFunc(r.Folder, unicode.IsControl):
		return Rule{}, Invalid("The folder holds a character that is not allowed.")
	case r.Action != Move && r.Folder != "":
		return Rule{}, Invalid("Only move takes a folder.")
	case r.Action == Move && (r.Folder == "" || utf8.RuneCountInString(r.Folder) > 500 || strings.EqualFold(r.Folder, "INBOX")):
		return Rule{}, Invalid("Move needs a folder.")
	case r.Action == Move && r.MailboxID == uuid.Nil:
		return Rule{}, Invalid("Move needs a mailbox.")
	case r.Action != Keep && r.Notify:
		return Rule{}, Invalid("Only a rule that leaves the mail in the inbox can notify.")
	}
	return r, nil
}
