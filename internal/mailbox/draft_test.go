// SPDX-License-Identifier: Elastic-2.0

package mailbox

import (
	"bytes"
	"errors"
	"io"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	message "github.com/emersion/go-message/mail"
	"github.com/google/go-cmp/cmp"

	"github.com/ostendorf-cloud/mail-manager/internal/mailstub"
)

const me = "me@example.org"

// original delivers a mail with the header lines and reads what a reply takes from it.
func original(t *testing.T, headers string) Original {
	t.Helper()
	server, dialer, login := start(t, mailstub.Options{})
	uid, err := server.Append(mailstub.Inbox, []byte(headers+"\n\nHello\n"), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	s := connect(t, dialer, login)
	if _, err := s.SelectInbox(true); err != nil {
		t.Fatal(err)
	}
	o, err := s.Original(uid)
	if err != nil {
		t.Fatal(err)
	}
	if server.Unseen(mailstub.Inbox) != 1 {
		t.Error("reading marked the mail as read")
	}
	return o
}

// written builds the draft of a reply and parses it again.
func written(t *testing.T, o Original, text string) (message.Header, string, []byte) {
	t.Helper()
	raw, err := BuildDraft(Draft{From: me, Original: o, Text: text, Date: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	r, err := message.CreateReader(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	part, err := r.NextPart()
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(part.Body)
	if err != nil {
		t.Fatal(err)
	}
	return r.Header, string(body), raw
}

func TestRecipient(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, headers, want string
		differs             bool
	}{
		{name: "no Reply-To", headers: "From: Ann <ann@example.com>", want: "ann@example.com"},
		{name: "another case", headers: "From: ann@example.com\nReply-To: Ann@Example.COM", want: "Ann@Example.COM"},
		{name: "another address", headers: "From: ann@example.com\nReply-To: list@example.com", want: "list@example.com", differs: true},
		{name: "group without an address", headers: "From: ann@example.com\nReply-To: undisclosed-recipients:;", want: "ann@example.com"},
		{name: "several", headers: "From: ann@example.com\nReply-To: b@example.com, c@example.com", want: "b@example.com", differs: true},
		{name: "first of From not usable", headers: "From: J <jürgen@example.com>, Eve <eve@evil.example>", want: "eve@evil.example", differs: true},
		{name: "a long s is no s", headers: "From: ſam@example.com\nReply-To: sam@example.com", want: "sam@example.com", differs: true},
		{name: "none usable", headers: "From: Jürgen <jürgen@example.com>"},
		{name: "no From", headers: "Subject: x"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			o := original(t, tc.headers)
			if o.Recipient.Address != tc.want || o.RecipientDiffers() != tc.differs {
				t.Errorf("%q, differs %t", o.Recipient.Address, o.RecipientDiffers())
			}
		})
	}
}

func TestReferences(t *testing.T) {
	t.Parallel()
	many := make([]string, 30)
	for i := range many {
		many[i] = "<" + strconv.Itoa(i) + "@x>"
	}
	kept := []string{"0@x"}
	for i := 12; i < 30; i++ {
		kept = append(kept, strconv.Itoa(i)+"@x")
	}
	long := "<" + strings.Repeat("a", 901) + "@x>"
	for _, tc := range []struct {
		name, headers string
		inReplyTo     []string
		references    []string
	}{
		{name: "none", headers: "Message-ID: <own@x>", inReplyTo: []string{"own@x"}, references: []string{"own@x"}},
		{name: "only In-Reply-To", headers: "Message-ID: <own@x>\nIn-Reply-To: Your mail <up@x> of today", inReplyTo: []string{"own@x"}, references: []string{"up@x", "own@x"}},
		{name: "two In-Reply-To", headers: "Message-ID: <own@x>\nIn-Reply-To: <a@x> <b@x>", inReplyTo: []string{"own@x"}, references: []string{"own@x"}},
		{name: "more than 20", headers: "Message-ID: <own@x>\nReferences: " + strings.Join(many, "\n "), inReplyTo: []string{"own@x"}, references: append(slices.Clone(kept), "own@x")},
		{name: "too long and broken ids", headers: "Message-ID: <own@x>\nReferences: " + long + " <a b@x> <ü@x> <ok@x>", inReplyTo: []string{"own@x"}, references: []string{"ok@x", "own@x"}},
		{name: "no Message-ID", headers: "References: <a@x>"},
		{name: "broken Message-ID", headers: "Message-ID: <broken\nReferences: <a@x>"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			header, _, raw := written(t, original(t, "From: ann@example.com\n"+tc.headers), "x")
			inReplyTo, err := header.MsgIDList("In-Reply-To")
			if err != nil {
				t.Fatal(err)
			}
			references, err := header.MsgIDList("References")
			if err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(tc.inReplyTo, inReplyTo); diff != "" {
				t.Error("In-Reply-To", diff)
			}
			if diff := cmp.Diff(tc.references, references); diff != "" {
				t.Error("References", diff)
			}
			for line := range strings.SplitSeq(string(raw), "\r\n") {
				if len(line) > 998 {
					t.Errorf("a line of %d bytes", len(line))
				}
			}
		})
	}
}

// A line break in an encoded word of the subject or of a name must not start a header.
func TestNoInjectedHeader(t *testing.T) {
	t.Parallel()
	o := original(t, "From: eve@example.com\nSubject: =?utf-8?q?Hi=0D=0ABcc:_x@evil.example?=")
	// The stub does not report a name with a line break, another server may.
	o.Recipient.Name, o.Subject = "Eve\r\nBcc: x@evil.example", o.Subject+"\r\nBcc: x@evil.example"
	o.MessageID, o.References = "own@x", []string{"a@x>\r\nBcc: x@evil.example"}
	header, _, raw := written(t, o, "x\r\nBcc: y@evil.example")
	// The only line that starts with Bcc is the one of the text.
	if header.Has("Bcc") || strings.Count(string(raw), "\r\nBcc:") != 1 {
		t.Errorf("%s", raw)
	}
	to, err := header.AddressList("To")
	if err != nil || len(to) != 1 || to[0].Address != "eve@example.com" {
		t.Errorf("%v %v", to, err)
	}
}

func TestDraftText(t *testing.T) {
	t.Parallel()
	o := Original{Recipient: Address{Name: "Jürgen Groß", Address: "j@example.com"}, Subject: "Grüße aus Köln"}
	header, body, raw := written(t, o, "Schöne Grüße 👋\n.\n\tEnde\x00\x07")
	if want := "Schöne Grüße 👋\r\n.\r\n\tEnde"; body != want {
		t.Errorf("%q", body)
	}
	subject, err := header.Subject()
	to, toErr := header.AddressList("To")
	from, fromErr := header.AddressList("From")
	id, idErr := header.MessageID()
	if err != nil || toErr != nil || fromErr != nil || idErr != nil || subject != "Re: Grüße aus Köln" ||
		to[0].Name != "Jürgen Groß" || from[0].Address != me || from[0].Name != "" || !strings.HasSuffix(id, "@example.org") {
		t.Errorf("%q %v %v %q\n%s", subject, to, from, id, raw)
	}
	for in, want := range map[string]string{"Re: a": "Re: a", "AW: a": "AW: a", "re:a": "re:a", "Aw: a": "Aw: a", "a": "Re: a", "": "Re:"} {
		if got := ReplySubject(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}

func TestValidAddress(t *testing.T) {
	t.Parallel()
	for address, want := range map[string]bool{
		"a@example.com": true, "a.b+c@example.com": true,
		"": false, "a": false, "Ann <a@example.com>": false, "<a@example.com>": false, "a@example.com, b@example.com": false,
		"ü@example.com": false, "a@example.com\r\nBcc: b@x": false, strings.Repeat("a", 320) + "@x": false,
	} {
		if ValidAddress(address) != want {
			t.Errorf("%q: %t", address, !want)
		}
	}
}

func TestAppendDraft(t *testing.T) {
	t.Parallel()
	server, dialer, login := start(t, mailstub.Options{})
	if err := server.CreateFolder("Entwürfe"); err != nil {
		t.Fatal(err)
	}
	s := connect(t, dialer, login)
	if _, err := s.SelectInbox(true); err != nil {
		t.Fatal(err)
	}
	raw := []byte("Subject: x\r\n\r\nx\r\n")
	if err := s.AppendDraft("Entwürfe", raw); err != nil {
		t.Fatal(err)
	}
	saved := server.Saved()
	if len(saved) != 1 || saved[0].Folder != "Entwürfe" || !bytes.Equal(saved[0].Raw, raw) ||
		!slices.Contains(saved[0].Flags, imap.FlagDraft) || !slices.Contains(saved[0].Flags, imap.FlagSeen) {
		t.Fatalf("%+v", saved)
	}
	if err := s.AppendDraft("Nowhere", raw); !errors.Is(err, ErrNoDrafts) || Code(err) != "drafts_unknown" {
		t.Errorf("missing folder: %v", err)
	}
	// The connection is still good.
	if err := s.AppendDraft(mailstub.Drafts, raw); err != nil {
		t.Error(err)
	}
	server.DropAtAppend(1)
	if err := s.AppendDraft(mailstub.Drafts, raw); !errors.Is(err, ErrUnconfirmed) || Code(err) != "draft_unconfirmed" {
		t.Errorf("cut connection: %v", err)
	}
	if server.Count(mailstub.Drafts) != 1 {
		t.Errorf("%d drafts", server.Count(mailstub.Drafts))
	}
}
