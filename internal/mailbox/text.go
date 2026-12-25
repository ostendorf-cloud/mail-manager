// SPDX-License-Identifier: Elastic-2.0

package mailbox

import (
	"bytes"
	"encoding/base64"
	"io"
	"mime/quotedprintable"
	"strings"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-message/charset"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// maxTextBytes is the most of a text part that is read.
const maxTextBytes = 64 << 10

type textPart struct {
	path []int
	part *imap.BodyStructureSinglePart
}

// findText returns the first plain text part that is no attachment, else the first HTML part.
func findText(structure imap.BodyStructure) (textPart, bool) {
	var plain, markup *textPart
	structure.Walk(func(path []int, part imap.BodyStructure) bool {
		if d := part.Disposition(); d != nil && strings.EqualFold(d.Value, "attachment") {
			return false
		}
		single, ok := part.(*imap.BodyStructureSinglePart)
		if !ok {
			return true
		}
		found := textPart{path: append([]int(nil), path...), part: single}
		switch single.MediaType() {
		case "text/plain":
			if plain == nil {
				plain = &found
			}
		case "text/html":
			if markup == nil {
				markup = &found
			}
		}
		// A mail that is attached as a whole is not read.
		return single.MessageRFC822 == nil
	})
	switch {
	case plain != nil:
		return *plain, true
	case markup != nil:
		return *markup, true
	}
	return textPart{}, false
}

// Text reads at most 64 KiB of the text of a mail as plain text, without marking it as read.
// Attachments are never fetched. truncated says that there is more.
func (s *Session) Text(uid uint32) (text string, truncated bool, err error) {
	defer s.begin(textBytes)()
	set := uidSet([]uint32{uid})
	found, err := s.client.Fetch(set, &imap.FetchOptions{UID: true, BodyStructure: &imap.FetchItemBodyStructure{Extended: true}}).Collect()
	if err != nil {
		return "", false, s.wrap(err)
	}
	if len(found) != 1 || found[0].BodyStructure == nil {
		return "", false, ErrGone
	}
	part, ok := findText(found[0].BodyStructure)
	if !ok {
		return "", false, nil
	}
	s.meter.allow(textBytes)
	section := &imap.FetchItemBodySection{Part: part.path, Peek: true, Partial: &imap.SectionPartial{Size: maxTextBytes}}
	messages, err := s.client.Fetch(set, &imap.FetchOptions{UID: true, BodySection: []*imap.FetchItemBodySection{section}}).Collect()
	if err != nil {
		return "", false, s.wrap(err)
	}
	if len(messages) != 1 {
		return "", false, ErrGone
	}
	raw := messages[0].FindBodySection(section)
	// The limit of the request is only a request: the server may send more.
	longer := len(raw) > maxTextBytes
	if longer {
		raw = raw[:maxTextBytes]
	}
	text = decode(raw, part.part.Encoding, part.part.Params["charset"])
	if part.part.MediaType() == "text/html" {
		text = fromHTML(text)
	}
	return tidy(text), longer || part.part.Size > maxTextBytes, nil
}

// decode undoes the transfer encoding and the character set. A part that is cut or broken gives
// what can be read of it.
func decode(raw []byte, encoding, label string) string {
	switch strings.ToLower(encoding) {
	case "base64":
		compact := bytes.Join(bytes.Fields(raw), nil)
		compact = compact[:len(compact)/4*4]
		out := make([]byte, base64.StdEncoding.DecodedLen(len(compact)))
		n, _ := base64.StdEncoding.Decode(out, compact)
		raw = out[:n]
	case "quoted-printable":
		out, err := io.ReadAll(quotedprintable.NewReader(bytes.NewReader(raw)))
		if err == nil || len(out) > 0 {
			raw = out
		}
	}
	if label != "" && !strings.EqualFold(label, "utf-8") && !strings.EqualFold(label, "us-ascii") {
		if r, err := charset.Reader(label, bytes.NewReader(raw)); err == nil {
			if out, err := io.ReadAll(r); err == nil {
				raw = out
			}
		}
	}
	return strings.ToValidUTF8(string(raw), "�")
}

// skipped are the elements whose content is not text of the mail.
var skipped = map[atom.Atom]bool{
	atom.Script: true, atom.Style: true, atom.Head: true, atom.Title: true, atom.Template: true,
	atom.Noscript: true, atom.Iframe: true, atom.Object: true, atom.Svg: true, atom.Img: true,
}

var blocks = map[atom.Atom]bool{
	atom.P: true, atom.Div: true, atom.Br: true, atom.Li: true, atom.Tr: true, atom.Table: true,
	atom.H1: true, atom.H2: true, atom.H3: true, atom.H4: true, atom.H5: true, atom.H6: true,
	atom.Ul: true, atom.Ol: true, atom.Blockquote: true, atom.Section: true, atom.Article: true, atom.Hr: true,
}

func hidden(n *html.Node) bool {
	for _, a := range n.Attr {
		switch a.Key {
		case "hidden":
			return true
		case "style":
			style := strings.ToLower(strings.Join(strings.Fields(a.Val), ""))
			for _, mark := range []string{"display:none", "visibility:hidden", "max-height:0", "font-size:0", "opacity:0"} {
				if i := strings.Index(style, mark); i >= 0 {
					rest := style[i+len(mark):]
					// opacity:0.5 and font-size:0.9em are visible.
					if rest == "" || (rest[0] != '.' && (rest[0] < '0' || rest[0] > '9')) {
						return true
					}
				}
			}
		}
	}
	return false
}

// fromHTML is the visible text of an HTML mail. Links keep their text, not their address.
func fromHTML(markup string) string {
	root, err := html.Parse(strings.NewReader(markup))
	if err != nil {
		return ""
	}
	var b strings.Builder
	// A list instead of recursion: the parser accepts deeply nested markup.
	type step struct {
		node  *html.Node
		close bool
	}
	stack := []step{{node: root}}
	for len(stack) > 0 {
		s := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		n := s.node
		if s.close {
			b.WriteByte('\n')
			continue
		}
		switch n.Type { //nolint:exhaustive // Comments and the rest hold no text a person sees.
		case html.TextNode:
			b.WriteString(strings.Map(func(r rune) rune {
				if r == '\n' || r == '\r' || r == '\t' {
					return ' '
				}
				return r
			}, n.Data))
			continue
		case html.ElementNode:
			if skipped[n.DataAtom] || hidden(n) {
				continue
			}
			if blocks[n.DataAtom] {
				b.WriteByte('\n')
				stack = append(stack, step{node: n, close: true})
			}
			if n.DataAtom == atom.Td || n.DataAtom == atom.Th {
				b.WriteByte(' ')
			}
		}
		for c := n.LastChild; c != nil; c = c.PrevSibling {
			stack = append(stack, step{node: c})
		}
	}
	return b.String()
}

// tidy drops control characters, trailing space and runs of empty lines.
func tidy(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return r
		}
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, s)
	var out []string
	empty := 0
	for line := range strings.SplitSeq(s, "\n") {
		line = strings.TrimRight(line, " \t")
		if strings.TrimSpace(line) == "" {
			empty++
			continue
		}
		if empty > 0 && len(out) > 0 {
			out = append(out, "")
		}
		empty = 0
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}
