// SPDX-License-Identifier: Elastic-2.0

package mailbox

import (
	"bytes"
	"fmt"
	"net"
	"slices"
	"strings"
	"sync"
)

// The most a server may send for one command. The library keeps what it reads in memory without a
// limit of its own, so a server could otherwise end the process.
const (
	// controlBytes is for the sign-in, a change and the other commands with a short answer.
	controlBytes = 1 << 20
	// folderBytes is for the list of folders.
	folderBytes = 4 << 20
	// textBytes is for the structure and the text of one mail.
	textBytes = 2 << 20
	// inboxBytes is for the UIDs and flags of a whole inbox, several hundred thousand mails.
	inboxBytes = 16 << 20
	// headerBytes is for the headers of one batch, which senders make as long as they like. A larger
	// batch is read in parts.
	headerBytes = 32 << 20
)

// maxDepth is the deepest nesting of parentheses in an answer. A mail nests its parts a few levels
// deep. The library reads them by recursion and wraps an error once per level, so memory grows
// with the square of the depth, and an overflow of the stack ends the process.
const maxDepth = 100

// The most that is kept of an answer within those bytes.
const (
	// maxUIDs is the most mails one search may find. A few bytes can name billions of UIDs.
	maxUIDs = 1_000_000
	// maxFolders is the most folders that are offered.
	maxFolders = 2000
	// maxFolderName is the longest name of a folder, in characters, as the database takes it.
	maxFolderName = 500
)

// ErrTooMuch says that a server sent more than a command may receive. The connection is closed, so
// it counts as a server that cannot be reached.
var ErrTooMuch = fmt.Errorf("the server sent too much: %w", ErrConnect)

// meter is the connection the library reads from, after TLS. It closes the connection when a server
// sends more than the command may receive or what the library cannot take, such as too deep a
// nesting, before the library sees those bytes.
type meter struct {
	net.Conn

	mu       sync.Mutex
	left     int
	exceeded bool
	// Only Read uses the state of the answer.
	scan scanner
}

// allow sets how much the next command may receive.
func (m *meter) allow(n int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.left = n
}

func (m *meter) tooMuch() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.exceeded
}

func (m *meter) Read(p []byte) (int, error) {
	n, err := m.Conn.Read(p)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.left -= n
	if m.left < 0 || !m.scan.read(p[:n]) {
		m.exceeded = true
	}
	if m.exceeded {
		_ = m.Close()
		return 0, ErrTooMuch
	}
	return n, err
}

// The places a scanner can be in.
const (
	inHead    = iota // the words that say what a line is
	inStatus         // the first byte after the name of a status
	inCode           // the code of a status, in brackets
	inCaps           // a list of capabilities
	inText           // the free text of a status, to the end of the line
	inData           // an answer with a structure
	inQuoted         // a quoted string
	inEscape         // the byte after a backslash in a quoted string
	inSize           // the size of a literal
	inSized          // the end of the line after that size
	inLiteral        // the bytes of a literal
)

// scanner follows the answers of a server just far enough to count the nesting and to find a
// parenthesis in a list of capabilities. A parenthesis in a quoted string or a literal, such as in
// a subject or a text, does not count. Nor does the free text of a status, where a quote or a brace
// starts nothing.
//
// It must never take for a string or a text what the library reads as a structure. Where it cannot
// tell, it refuses the answer. The library skips the rest of an unknown code of a status up to the
// next "]", also over the end of a line, so a code has to be closed on its line. It takes a name of
// any length, so a longer one than the scanner keeps is refused.
//
// A list of capabilities holds no parenthesis. The library does not get past one there, so it is
// refused: in a CAPABILITY or ENABLED answer and in such a code of a status.
type scanner struct {
	place, depth, size int
	// head is the start of the current line, code that of the code of its status.
	head, code []byte
}

// status are the answers whose rest is free text.
var status = []string{"OK", "NO", "BAD", "BYE", "PREAUTH"}

// capabilityCode starts the code of a status that lists capabilities. The library compares a code
// with its case, and the name of an answer without.
const capabilityCode = "CAPABILITY"

// maxHead is longer than a tag, a number and the name of an answer.
const maxHead = 64

// read reports false when the library must not see the answer: it nests too deep, holds a
// parenthesis in a list of capabilities, or the scanner cannot follow it.
func (s *scanner) read(p []byte) bool {
	for i := 0; i < len(p); i++ {
		c := p[i]
		switch s.place {
		case inHead:
			if !s.readHead(c) {
				return false
			}
		case inStatus:
			switch c {
			case '[':
				s.place, s.code = inCode, s.code[:0]
			case '\n':
				s.endLine()
			default:
				s.place = inText
			}
		case inCode:
			switch c {
			case ']':
				s.place = inText
			case '\n':
				return false
			default:
				if c == '(' && string(s.code) == capabilityCode {
					return false
				}
				if len(s.code) < len(capabilityCode) {
					s.code = append(s.code, c)
				}
			}
		case inCaps:
			switch c {
			case '(':
				return false
			case '\n':
				s.endLine()
			}
		case inText:
			if c == '\n' {
				s.endLine()
			}
		case inData:
			switch c {
			case '(':
				if s.depth++; s.depth > maxDepth {
					return false
				}
			case ')':
				s.depth--
			case '"':
				s.place = inQuoted
			case '{':
				s.place, s.size = inSize, 0
			case '\n':
				s.endLine()
			}
		case inQuoted:
			switch c {
			case '"':
				s.place = inData
			case '\\':
				s.place = inEscape
			}
		case inEscape:
			s.place = inQuoted
		case inSize:
			switch {
			case c >= '0' && c <= '9':
				// Far above every limit, so it does not overflow.
				s.size = min(s.size*10+int(c-'0'), 1<<40)
			case c == '}':
				s.place = inSized
			default:
				s.place = inData
			}
		case inSized:
			if c == '\n' {
				s.place = inLiteral
				if s.size == 0 {
					s.place = inData
				}
			}
		case inLiteral:
			skip := min(s.size, len(p)-i)
			s.size -= skip
			i += skip - 1
			if s.size == 0 {
				s.place = inData
			}
		}
	}
	return true
}

// readHead collects "tag name", "* name" or "* number name" and decides what follows. It reports
// false when those words are too long to be read, or when what follows is refused already.
func (s *scanner) readHead(c byte) bool {
	if len(s.head) == 0 && c == '+' {
		s.place = inText
		return true
	}
	if c != ' ' && c != '\r' && c != '\n' && c != '(' {
		s.head = append(s.head, c)
		return len(s.head) <= maxHead
	}
	// Only a space parts the words for the library.
	words := bytes.FieldsFunc(s.head, func(r rune) bool { return r == ' ' })
	tagged := len(words) > 0 && words[0][0] != '*'
	number := !tagged && len(words) == 2 && bytes.Trim(words[1], "0123456789") == nil
	if c == ' ' && (len(words) < 2 || number) {
		s.head = append(s.head, c)
		return len(s.head) <= maxHead
	}
	s.place = inData
	if len(words) > 1 {
		// Upper case as the library makes it, which knows more letters than a fold of the case.
		name := strings.ToUpper(string(words[len(words)-1]))
		switch {
		// The library reads every tagged answer as a status, whatever its name.
		case tagged || slices.Contains(status, name):
			s.place = inStatus
		case name == "CAPABILITY" || name == "ENABLED":
			s.place = inCaps
		}
	}
	switch c {
	case '\n':
		s.endLine()
	case '(':
		switch s.place {
		case inData:
			s.depth++
		case inStatus:
			s.place = inText
		case inCaps:
			return false
		}
	}
	return true
}

func (s *scanner) endLine() {
	s.place, s.depth, s.head = inHead, 0, s.head[:0]
}
