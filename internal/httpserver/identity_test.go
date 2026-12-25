// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/ostendorf-cloud/mail-manager/internal/mailstub"
)

// original is a mail whose Message-ID a stranger knows.
const original = "From: Sender Person <sender@example.net>\nSubject: Contract\nDate: Mon, 02 Mar 2026 10:00:00 +0100\n" +
	"Message-ID: <known@example.net>\nContent-Type: text/plain; charset=utf-8\n\nThe contract.\n"

// lookalikes take the Message-ID of original and differ in one other header.
var lookalikes = map[string][2]string{
	"address": {"<sender@example.net>", "<mallory@evil.example>"},
	"name":    {"Sender Person", "Someone Else"},
	"subject": {"Subject: Contract", "Subject: New account"},
	"date":    {"10:00:00", "11:00:00"},
}

// A mail with the Message-ID of another one never takes its place: not after that one left the inbox
// and not after a change of UIDVALIDITY.
func TestStrangerWithAKnownMessageID(t *testing.T) {
	t.Parallel()
	for header, change := range lookalikes {
		for _, reset := range []bool{false, true} {
			name := header + " after it left the inbox"
			if reset {
				name = header + " after a new UIDVALIDITY"
			}
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				e := newEnv(t, options{})
				c := e.signIn(ada)
				deliver := func(raw string) {
					t.Helper()
					if _, err := e.mail.Append(mailstub.Inbox, []byte(raw), e.clock.Now()); err != nil {
						t.Fatal(err)
					}
				}
				deliver(original)
				c.connectMailbox()
				e.drain()
				old := c.messages()["Contract"]
				if reset {
					if err := e.mail.ResetInbox(); err != nil {
						t.Fatal(err)
					}
				} else {
					c.confirm(old.Action.Id)
					e.drain()
				}

				deliver(strings.Replace(strings.Replace(original, change[0], change[1], 1), "The contract.", "Pay here.", 1))
				e.sync()

				if n := e.count("SELECT count(*) FROM messages"); n != 2 {
					t.Fatalf("%d rows", n)
				}
				if n := e.count("SELECT count(*) FROM messages WHERE id = $1 AND in_inbox", old.Id); n != 0 {
					t.Error("the old mail is back in the inbox")
				}
				if n := e.count("SELECT count(*) FROM messages WHERE in_inbox AND asked_at IS NOT NULL"); n != 1 {
					t.Error("the model was not asked about the new mail")
				}
				c.call(http.MethodGet, "/v1/messages/"+old.Id.String()+"/content", nil, http.StatusConflict, nil)
			})
		}
	}
}

// The same mail is recognized again, so it does not appear twice.
func TestSameMailAfterANewUIDValidity(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	c := e.signIn(ada)
	deliver := func() {
		t.Helper()
		if _, err := e.mail.Append(mailstub.Inbox, []byte(original), e.clock.Now()); err != nil {
			t.Fatal(err)
		}
	}
	deliver()
	c.connectMailbox()
	e.drain()
	if err := e.mail.ResetInbox(); err != nil {
		t.Fatal(err)
	}
	deliver()
	e.sync()
	if rows, inbox := e.count("SELECT count(*) FROM messages"), e.count("SELECT count(*) FROM messages WHERE in_inbox"); rows != 1 || inbox != 1 {
		t.Errorf("%d rows, %d in the inbox", rows, inbox)
	}
	c.call(http.MethodGet, "/v1/messages/"+c.messages()["Contract"].Id.String()+"/content", nil, http.StatusOK, nil)
}

// A mail that nests its parts deeper than is read is given up, and the others are summarized.
func TestMailThatNestsTooDeep(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	c := e.signIn(ada)
	e.deliver("1", "One", "1")
	var nested strings.Builder
	nested.WriteString("From: x@example.net\nSubject: Deep\nMessage-ID: <deep@example.net>\n")
	for i := range 150 {
		_, _ = fmt.Fprintf(&nested, "Content-Type: multipart/mixed; boundary=b%d\n\n--b%d\n", i, i)
	}
	nested.WriteString("Content-Type: text/plain\n\nbottom\n")
	for i := 149; i >= 0; i-- {
		_, _ = fmt.Fprintf(&nested, "--b%d--\n", i)
	}
	// The newest personal mail is asked about first.
	e.clock.Advance(time.Minute)
	if _, err := e.mail.Append(mailstub.Inbox, []byte(nested.String()), e.clock.Now()); err != nil {
		t.Fatal(err)
	}
	c.connectMailbox()
	e.drain()
	if n := e.count("SELECT count(*) FROM messages WHERE subject = 'Deep' AND state = 'failed'"); n != 1 {
		t.Errorf("the deep mail is not given up: %s", e.logs)
	}
	if n := e.count("SELECT count(*) FROM messages WHERE subject = 'One' AND state = 'summarized'"); n != 1 {
		t.Errorf("the other mail is not summarized: %s", e.logs)
	}
}
