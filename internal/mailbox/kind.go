// SPDX-License-Identifier: Elastic-2.0

package mailbox

import (
	"bufio"
	"bytes"
	"net/textproto"
	"strings"
)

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
	auto := strings.ToLower(strings.TrimSpace(header.Get("Auto-Submitted")))
	precedence := strings.ToLower(strings.TrimSpace(header.Get("Precedence")))
	h.Automated = h.ListID != "" || (auto != "" && !strings.HasPrefix(auto, "no")) ||
		precedence == "bulk" || precedence == "list" || precedence == "junk"
}
