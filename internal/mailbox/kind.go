// SPDX-License-Identifier: Elastic-2.0

package mailbox

import (
	"bufio"
	"bytes"
	"net/textproto"
	"net/url"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/emersion/go-imap/v2"
)

// The kinds of GitHub mail that are told apart.
const (
	KindIssue       = "issue"
	KindPullRequest = "pull_request"
	KindRelease     = "release"
	KindCI          = "ci"
)

const (
	maxRecipients = 20
	// maxReason is the most characters of the reasons, as the database takes them.
	maxReason = 64
	// maxReasonHeader is what is read of X-GitHub-Reason, far more than all known reasons need. A
	// stranger writes the header, so it is cut before it is split.
	maxReasonHeader = 1000
)

// reasons are the reasons GitHub documents, the most personal first. They are also the only Cc
// addresses at noreply.github.com that are read as a reason.
var reasons = []string{
	"mention", "team_mention", "assign", "review_requested", "comment", "manual", "author", "state_change",
	"security_alert", "ci_activity", "push", "your_activity", "subscribed",
}

// maxAddress is the longest address to unsubscribe that is offered, in characters.
const maxAddress = 2048

// unsubscribe takes from a List-Unsubscribe header (RFC 2369) the first https address with a host
// and without user info, and the first mailto address. A sender writes the header, so every other
// scheme is dropped, also http.
func unsubscribe(header string) (web, mail string) {
	for {
		_, rest, open := strings.Cut(header, "<")
		if !open {
			return web, mail
		}
		address, rest, closed := strings.Cut(rest, ">")
		if !closed {
			return web, mail
		}
		header = rest
		// White space inside the brackets comes from folding the line and is not part of it.
		address = strings.Join(strings.Fields(address), "")
		if !utf8.ValidString(address) || utf8.RuneCountInString(address) > maxAddress ||
			strings.ContainsFunc(address, func(r rune) bool { return !unicode.IsGraphic(r) }) {
			continue
		}
		u, err := url.Parse(address)
		if err != nil {
			continue
		}
		switch {
		case web == "" && u.Scheme == "https" && u.Hostname() != "" && u.User == nil:
			web = u.String()
		case mail == "" && u.Scheme == "mailto" && u.Opaque != "":
			mail = u.String()
		}
		if utf8.RuneCountInString(web) > maxAddress {
			web = ""
		}
	}
}

// readKind reads from the headers what sent a mail: a mailing list, a program, or a person.
func readKind(h *Header, raw []byte) {
	// A header that cannot be read to its end still gives what came before.
	header, _ := textproto.NewReader(bufio.NewReader(bytes.NewReader(raw))).ReadMIMEHeader()
	if header == nil {
		return
	}
	list := header.Get("List-Id")
	// "Name <id>": the id names the list, the name can change.
	if start := strings.LastIndexByte(list, '<'); start >= 0 {
		if end := strings.IndexByte(list[start:], '>'); end > 0 {
			list = list[start+1 : start+end]
		}
	}
	h.ListID = clean(list, 255)
	h.UnsubscribeWeb, h.UnsubscribeMail = unsubscribe(header.Get("List-Unsubscribe"))
	// readAddresses splits it and adds the reasons of the Cc addresses.
	reason := header.Get("X-GitHub-Reason")
	h.GitHubReason = reason[:min(len(reason), maxReasonHeader)]
	auto := strings.ToLower(strings.TrimSpace(header.Get("Auto-Submitted")))
	precedence := strings.ToLower(strings.TrimSpace(header.Get("Precedence")))
	h.Automated = h.ListID != "" || (auto != "" && !strings.HasPrefix(auto, "no")) ||
		precedence == "bulk" || precedence == "list" || precedence == "junk"
}

// readAddresses reads who a mail went to and, of GitHub mail, why and what it is about.
func readAddresses(h *Header, e *imap.Envelope) {
	var copied []string
	for i, list := range [][]imap.Address{e.To, e.Cc} {
		for _, a := range list {
			address := strings.ToLower(clean(a.Addr(), 320))
			if address == "" {
				continue
			}
			if reason, ok := strings.CutSuffix(address, "@noreply.github.com"); ok && i == 1 && slices.Contains(reasons, reason) {
				copied = append(copied, reason)
			}
			if len(h.Recipients) < maxRecipients && !slices.Contains(h.Recipients, address) {
				h.Recipients = append(h.Recipients, address)
			}
		}
	}
	found := githubReasons(h.GitHubReason, copied)
	h.GitHubKind = githubKind(e.MessageID, found)
	h.GitHubReason = joinReasons(found)
}

// githubReasons lists every reason of the header and of the Cc addresses once, the known ones
// first in their order. GitHub separates several in more than one way.
func githubReasons(header string, copied []string) []string {
	named := strings.FieldsFunc(strings.ToLower(header), func(r rune) bool { return r != '_' && (r < 'a' || r > 'z') })
	named = append(named, copied...)
	// Each reason is looked up once, so the time grows with the number of words and not its square.
	open := make(map[string]bool, len(named))
	for _, r := range named {
		open[r] = true
	}
	var out []string
	for _, r := range slices.Concat(reasons, named) {
		if open[r] {
			out = append(out, r)
			open[r] = false
		}
	}
	return out
}

// joinReasons separates the reasons by a space and drops whole ones at the end that do not fit.
func joinReasons(found []string) string {
	out := ""
	for _, r := range found {
		next := strings.TrimPrefix(out+" "+r, " ")
		if len(next) > maxReason {
			break
		}
		out = next
	}
	return out
}

// githubKind reads the kind from a Message-ID like owner/repository/pull/1@github.com.
func githubKind(messageID string, found []string) string {
	local, ok := strings.CutSuffix(strings.Trim(strings.ToLower(messageID), "<> "), "@github.com")
	if parts := strings.Split(local, "/"); ok && len(parts) > 2 {
		switch parts[2] {
		case "issue", "issues":
			return KindIssue
		case "pull":
			return KindPullRequest
		case "releases":
			return KindRelease
		case "check-suites":
			return KindCI
		}
	}
	if slices.Contains(found, "ci_activity") {
		return KindCI
	}
	return ""
}
