// SPDX-License-Identifier: Elastic-2.0

package mailbox

import (
	"bufio"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/ostendorf-cloud/mail-manager/internal/secret"
)

// answers writes what a hostile server says to one command, before it accepts it.
type answers map[string]func(w io.Writer)

// hostile is an IMAP server that accepts every command and first says what answers holds for it.
func hostile(t *testing.T, security string, a answers) *Session {
	t.Helper()
	web := httptest.NewTLSServer(nil)
	t.Cleanup(web.Close)
	config := &tls.Config{Certificates: web.TLS.Certificates, MinVersion: tls.VersionTLS12}
	listener, err := net.Listen("tcp", "127.0.0.1:0") //nolint:noctx // A test.
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		if security == SecurityTLS {
			conn = tls.Server(conn, config)
		}
		_, _ = io.WriteString(conn, "* OK [CAPABILITY IMAP4rev1 STARTTLS] ready\r\n")
		lines := bufio.NewReader(conn)
		for {
			line, err := lines.ReadString('\n')
			if err != nil {
				return
			}
			fields := strings.Fields(line)
			if len(fields) < 2 {
				continue
			}
			tag, name := fields[0], strings.ToUpper(fields[1])
			if name == "UID" && len(fields) > 2 {
				name = strings.ToUpper(fields[2])
			}
			if say := a[name]; say != nil {
				say(conn)
			}
			if _, err := fmt.Fprintf(conn, "%s OK done\r\n", tag); err != nil {
				return
			}
			if name == "STARTTLS" {
				conn = tls.Server(conn, config)
				lines = bufio.NewReader(conn)
			}
		}
	}()
	roots := x509.NewCertPool()
	roots.AddCert(web.Certificate())
	dialer := &Dialer{PrivateHosts: []string{"127.0.0.1"}, Roots: roots, Timeout: 20 * time.Second}
	s, err := dialer.Connect(t.Context(), Login{
		Host: "127.0.0.1", Port: listener.Addr().(*net.TCPAddr).Port, Security: security, Username: "u", Password: secret.String("p"),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s
}

// say writes head, then times copies of chunk until the client hangs up, then tail.
func say(head, chunk string, times int, tail string) func(io.Writer) {
	return func(w io.Writer) {
		if _, err := io.WriteString(w, head); err != nil {
			return
		}
		block := []byte(strings.Repeat(chunk, max(1, 32<<10/max(1, len(chunk)))))
		for left := times * len(chunk); left > 0; left -= len(block) {
			if _, err := w.Write(block[:min(left, len(block))]); err != nil {
				return
			}
		}
		_, _ = io.WriteString(w, tail)
	}
}

func TestTooMuchFromTheServer(t *testing.T) {
	t.Parallel()
	const huge = 500 << 20
	// One message/rfc822 inside the other, which the limit on parentheses in a row does not see.
	const attached = `("message" "rfc822" NIL NIL NIL NIL 1 (NIL NIL NIL NIL NIL NIL NIL NIL NIL NIL) `
	folders := func(s *Session) error { _, err := s.Folders(); return err }
	seen := func(s *Session) error { _, err := s.Seen(); return err }
	search := func(s *Session) error { _, err := s.SearchAbove(0); return err }
	headers := func(s *Session) error { _, err := s.Headers([]uint32{1}); return err }
	text := func(s *Session) error { _, _, err := s.Text(1); return err }
	for name, tc := range map[string]struct {
		command string
		answer  func(io.Writer)
		call    func(*Session) error
	}{
		"one folder name": {"LIST", say(fmt.Sprintf("* LIST () \"/\" {%d}\r\n", huge), "a", huge, "\r\n"), folders},
		"many flags":      {"FETCH", say("", "* 1 FETCH (UID 1 FLAGS ())\r\n", 1<<20, ""), seen},
		"nested parts":    {"FETCH", say("* 1 FETCH (UID 1 BODYSTRUCTURE ", "(", huge, ""), text},
		"nested unasked":  {"FETCH", say("* 1 FETCH (UID 1 BODYSTRUCTURE ", "(", huge, ""), seen},
		"attached mails":  {"FETCH", say("* 1 FETCH (UID 1 BODYSTRUCTURE ", attached, huge/len(attached), ""), headers},
		// Quotes and braces in the free text of a status start nothing.
		"nested after a text": {"FETCH", say("* OK \" {999}\r\n* 1 FETCH (UID 1 BODYSTRUCTURE ", "(", huge, ""), seen},
		// The library skips an unknown code up to the next "]", also over the end of a line.
		"nested after an open code": {"FETCH", say("* OK [X a\r\n* 1 FETCH \"] x\r\n* 1 FETCH (UID 1 BODYSTRUCTURE ", "(", huge, ""), seen},
		// The library reads a number of any length, here before the name of a status.
		"nested after a long number": {"FETCH", say("* "+strings.Repeat("0", 2*maxHead)+"1 OK \"\r\n* 1 FETCH (UID 1 BODYSTRUCTURE ", "(", huge, ""), seen},
		"billions of UIDs":           {"SEARCH", say("* ESEARCH  UID ALL 1:4294967295\r\n", "", 0, ""), search},
	} {
		for _, security := range []string{SecurityTLS, SecurityStartTLS} {
			t.Run(name+"/"+security, func(t *testing.T) {
				var before, after runtime.MemStats
				runtime.GC()
				runtime.ReadMemStats(&before)
				s := hostile(t, security, answers{tc.command: tc.answer})
				if err := tc.call(s); !errors.Is(err, ErrTooMuch) || Code(err) != "connect_failed" {
					t.Errorf("%v", err)
				}
				runtime.ReadMemStats(&after)
				if grown := after.TotalAlloc - before.TotalAlloc; grown > 2<<30 {
					t.Errorf("%d MiB allocated", grown>>20)
				}
			})
		}
	}
}

// An answer within the bytes of its command is still bounded.
func TestAnswersAreCut(t *testing.T) {
	t.Parallel()
	list := func(w io.Writer) {
		for i := range 3 * maxFolders {
			_, _ = fmt.Fprintf(w, "* LIST () \"/\" f%05d\r\n", i)
		}
		_, _ = fmt.Fprintf(w, "* LIST () \"/\" %s\r\n", strings.Repeat("n", maxFolderName+1))
	}
	// A server that ignores how much of the text was asked for.
	fetches := 0
	fetch := func(w io.Writer) {
		if fetches++; fetches == 1 {
			_, _ = io.WriteString(w, "* 1 FETCH (UID 1 BODYSTRUCTURE (\"text\" \"plain\" NIL NIL NIL \"7bit\" 10 1))\r\n")
			return
		}
		_, _ = fmt.Fprintf(w, "* 1 FETCH (UID 1 BODY[1]<0> {%d}\r\n%s)\r\n", 4*maxTextBytes, strings.Repeat("a", 4*maxTextBytes))
	}
	s := hostile(t, SecurityTLS, answers{"LIST": list, "FETCH": fetch})
	folders, err := s.Folders()
	if err != nil || len(folders) != maxFolders {
		t.Errorf("%d folders, %v", len(folders), err)
	}
	text, truncated, err := s.Text(1)
	if err != nil || !truncated || len(text) != maxTextBytes {
		t.Errorf("%d bytes, truncated %v, %v", len(text), truncated, err)
	}
}

func TestNestingIsCounted(t *testing.T) {
	t.Parallel()
	deep := strings.Repeat("(", maxDepth+1)
	for answer, want := range map[string]bool{
		"* 1 FETCH (BODYSTRUCTURE " + deep:                                 false,
		"* LIST " + deep:                                                   false,
		"* 1 FETCH (ENVELOPE (\"" + deep + "\\\"" + deep + "\"))\r\n":      true,
		fmt.Sprintf("* 1 FETCH (BODY[1] {%d}\r\n%s)\r\n", len(deep), deep): true,
		"* OK " + deep + "\r\n":                                            true,
		"* 5 OK " + deep + "\r\n":                                          true,
		"T1 NO [ALERT] " + deep + "\r\n":                                   true,
		"+ " + deep + "\r\n":                                               true,
		strings.Repeat("* 1 FETCH (FLAGS ())\r\n", 2*maxDepth):             true,
		"* OK \"\r\n* 1 FETCH " + deep:                                     false,
		"* OK [X a\r\n* 1 FETCH \"] x\r\n* 1 FETCH " + deep:                false,
		"T1 NO [X( \r\n":                                                   false,
		"* " + strings.Repeat("0", maxHead) + "1 OK \"\r\n":                false,
		"* OK [UIDNEXT 5] \"\r\n* 1 FETCH " + deep:                         false,
		"* OK [X \"{9}] " + deep + "\r\n":                                  true,
		"* OK  [ " + deep + "\r\n":                                         true,
		"* OK\r\n* 1 FETCH (FLAGS ())\r\n":                                 true,
	} {
		// Also when the answer arrives one byte at a time.
		for _, step := range []int{1, len(answer)} {
			var s scanner
			ok := true
			for i := 0; i < len(answer) && ok; i += step {
				ok = s.read([]byte(answer[i : i+step]))
			}
			if ok != want {
				t.Errorf("%.40q in steps of %d: %v", answer, step, ok)
			}
		}
	}
}

// The library cannot list "*", so a search that answers with it fails.
func TestSearchForEverything(t *testing.T) {
	t.Parallel()
	s := hostile(t, SecurityTLS, answers{"SEARCH": say("* SEARCH 1 0\r\n", "", 0, "")})
	if uids, err := s.SearchAbove(0); err == nil {
		t.Error(uids)
	}
}
