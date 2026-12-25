// SPDX-License-Identifier: Elastic-2.0

package mailbox

import (
	"bufio"
	"bytes"
	"net/textproto"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"
)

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
	h.GitHubReason = clean(header.Get("X-GitHub-Reason"), 64)
	h.UnsubscribeWeb, h.UnsubscribeMail = unsubscribe(header.Get("List-Unsubscribe"))
	auto := strings.ToLower(strings.TrimSpace(header.Get("Auto-Submitted")))
	precedence := strings.ToLower(strings.TrimSpace(header.Get("Precedence")))
	h.Automated = h.ListID != "" || (auto != "" && !strings.HasPrefix(auto, "no")) ||
		precedence == "bulk" || precedence == "list" || precedence == "junk"
}
