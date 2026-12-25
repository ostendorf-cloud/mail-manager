// SPDX-License-Identifier: Elastic-2.0

package rules

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/mail-manager/internal/triage"
)

const (
	// decisionsNeeded is how many equal decisions in a row make a suggestion.
	decisionsNeeded = 5
	maxSuggestions  = 20
)

// Decision is the latest thing the person decided about one mail.
type Decision struct {
	Mail
	MessageID  uuid.UUID
	SenderName string
	// Category is the one the mail shows, empty without one.
	Category string
	// Action is keep for a dismissed proposal.
	Action    string
	Folder    string
	DecidedAt time.Time
}

// Suggestion is a rule the decisions point to.
type Suggestion struct {
	Rule        Rule
	Fingerprint []byte
	// Decisions are the ones it rests on, the newest first.
	Decisions []Decision
}

// similar are the conditions that the mails of one group share: for GitHub the repository and the
// kind, for another list its List-Id, otherwise the sender.
func similar(m Mail) Conditions {
	owner, repository := GitHub(m.ListID)
	switch {
	case owner != "" && len([]rune(owner)) <= 100 && len([]rune(repository)) <= 100:
		return Conditions{GithubOwner: strings.ToLower(owner), GithubRepository: strings.ToLower(repository), GithubKind: m.GithubKind}
	case m.ListID != "":
		return Conditions{ListID: m.ListID}
	case strings.Index(m.SenderAddress, "@") > 0:
		return Conditions{Sender: strings.ToLower(m.SenderAddress)}
	}
	return Conditions{}
}

// Fingerprint identifies a rule by its mailbox, conditions, action and folder. Each value is
// preceded by its length, so no value can pass for another.
func Fingerprint(r Rule) []byte {
	h := sha256.New()
	for _, v := range []string{
		r.MailboxID.String(), r.Sender, r.Recipient, r.Subject, r.ListID, r.GithubOwner, r.GithubRepository,
		r.GithubReason, r.GithubKind, r.Action, r.Folder,
	} {
		_, _ = fmt.Fprintf(h, "%d:%s", len(v), v)
	}
	return h.Sum(nil)
}

// Suggest finds the groups of similar mail whose five latest decisions are equal. A group is left
// out when the rules already do the same with these mails, or when the person refused it.
func Suggest(decisions []Decision, rules []Rule, refused [][]byte) []Suggestion {
	sorted := slices.Clone(decisions)
	slices.SortStableFunc(sorted, func(a, b Decision) int {
		return cmp.Or(b.DecidedAt.Compare(a.DecidedAt), bytes.Compare(b.MessageID[:], a.MessageID[:]))
	})
	type group struct {
		mailbox uuid.UUID
		Conditions
	}
	latest := map[group][]Decision{}
	var order []group
	for _, d := range sorted {
		g := group{mailbox: d.MailboxID, Conditions: similar(d.Mail)}
		if g.Conditions == (Conditions{}) || len(latest[g]) == decisionsNeeded {
			continue
		}
		if len(latest[g]) == 0 {
			order = append(order, g)
		}
		latest[g] = append(latest[g], d)
	}
	out := []Suggestion{}
	for _, g := range order {
		five := latest[g]
		newest := five[0]
		if len(five) < decisionsNeeded || slices.ContainsFunc(five, func(d Decision) bool {
			return d.Action != newest.Action || d.Folder != newest.Folder
		}) {
			continue
		}
		rule := Rule{MailboxID: g.mailbox, Conditions: g.Conditions, Action: newest.Action, Folder: newest.Folder}
		switch {
		case newest.ListID != "" && rule.Action == Keep:
			rule.Category = triage.Info
		case newest.ListID != "":
			rule.Category = triage.Automated
		default:
			rule.Category = cmp.Or(newest.Category, triage.Info)
		}
		rule, err := Normalize(rule)
		if err != nil {
			continue
		}
		done := !slices.ContainsFunc(five, func(d Decision) bool {
			r, ok := Match(rules, d.Mail)
			return !ok || r.Action != rule.Action || r.Folder != rule.Folder
		})
		fingerprint := Fingerprint(rule)
		if done || slices.ContainsFunc(refused, func(f []byte) bool { return bytes.Equal(f, fingerprint) }) {
			continue
		}
		out = append(out, Suggestion{Rule: rule, Fingerprint: fingerprint, Decisions: five})
		if len(out) == maxSuggestions {
			break
		}
	}
	return out
}
