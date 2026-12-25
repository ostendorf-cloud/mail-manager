// SPDX-License-Identifier: Elastic-2.0

package mailbox

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/mail"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/emersion/go-imap/v2"
	message "github.com/emersion/go-message/mail"
	"github.com/emersion/go-message/textproto"
)

const (
	// maxDraftAddress is the longest address that is written into a draft.
	maxDraftAddress = 320
	// maxID is the longest Message-ID that is repeated in a draft, so a header line stays short
	// enough for a mail.
	maxID = 900
	// maxReferences is the most ids of References.
	maxReferences = 20
)

// ValidAddress reports whether s is a bare mail address that can stand in a header: it is read as
// itself, is printable ASCII and has at most 320 characters.
func ValidAddress(s string) bool {
	if len(s) > maxDraftAddress || !printable(s) {
		return false
	}
	a, err := mail.ParseAddress(s)
	return err == nil && a.Name == "" && a.Address == s
}

// printable reports whether s has only visible ASCII characters.
func printable(s string) bool {
	return !strings.ContainsFunc(s, func(r rune) bool { return r <= ' ' || r > '~' })
}

// Address is a name and a mail address.
type Address struct {
	Name    string
	Address string
}

// Original is what a reply takes from the mail it answers.
type Original struct {
	// Sender is the first address of From, usable or not: the one the page shows as the sender.
	Sender string
	// Recipient is the first usable address of Reply-To, else of From. It is empty when the mail has
	// no usable address.
	Recipient Address
	Subject   string
	// MessageID and References have no angle brackets. MessageID is empty when it cannot be read.
	MessageID  string
	References []string
}

// RecipientDiffers reports whether a reply goes to another address than the sender's.
func (o Original) RecipientDiffers() bool {
	// Only ASCII addresses can be equal: folding would take a long s for an s.
	return o.Recipient.Address != "" && (!printable(o.Sender) || !strings.EqualFold(o.Recipient.Address, o.Sender))
}

// usable is the first address of the list that can be written into a header.
func usable(list []imap.Address) Address {
	for _, a := range list {
		if address := a.Addr(); ValidAddress(address) {
			return Address{Name: clean(a.Name, 200), Address: address}
		}
	}
	return Address{}
}

var messageID = regexp.MustCompile(`<([^<>\s]+)>`)

// ids finds the message ids of a header. It takes what is around them as it comes: many programs do
// not write these headers as they should.
func ids(value string) []string {
	var out []string
	for _, found := range messageID.FindAllStringSubmatch(value, -1) {
		if id := found[1]; len(id) <= maxID && printable(id) {
			out = append(out, id)
		}
	}
	return out
}

var replySection = &imap.FetchItemBodySection{
	Specifier:    imap.PartSpecifierHeader,
	HeaderFields: []string{"Message-ID", "References", "In-Reply-To"},
	Peek:         true,
}

// Original reads what a reply needs of a mail of the open inbox, without marking it as read.
func (s *Session) Original(uid uint32) (Original, error) {
	defer s.begin(headerBytes)()
	found, err := s.client.Fetch(uidSet([]uint32{uid}), &imap.FetchOptions{
		UID: true, Envelope: true, BodySection: []*imap.FetchItemBodySection{replySection},
	}).Collect()
	if err != nil {
		return Original{}, s.wrap(err)
	}
	if len(found) != 1 || found[0].Envelope == nil {
		return Original{}, ErrGone
	}
	envelope := found[0].Envelope
	out := Original{Recipient: usable(envelope.ReplyTo), Subject: clean(envelope.Subject, 500)}
	if out.Recipient.Address == "" {
		out.Recipient = usable(envelope.From)
	}
	if len(envelope.From) > 0 {
		out.Sender = clean(envelope.From[0].Addr(), 320)
	}
	// Headers that cannot be read leave the reply without its place in the thread.
	header, err := textproto.ReadHeader(bufio.NewReader(bytes.NewReader(found[0].FindBodySection(replySection))))
	if err != nil {
		return out, nil
	}
	if own := ids(header.Get("Message-Id")); len(own) > 0 {
		out.MessageID = own[0]
	}
	out.References = ids(header.Get("References"))
	if len(out.References) == 0 {
		if parent := ids(header.Get("In-Reply-To")); len(parent) == 1 {
			out.References = parent
		}
	}
	return out, nil
}

// Draft is a reply that is not sent.
type Draft struct {
	// From is the address of the person, one that ValidAddress takes.
	From     string
	Original Original
	Text     string
	Date     time.Time
}

// ReplySubject is the subject of a reply to a mail with the subject.
func ReplySubject(subject string) string {
	subject = clean(subject, 500)
	if prefix := strings.ToLower(subject); strings.HasPrefix(prefix, "re:") || strings.HasPrefix(prefix, "aw:") {
		return subject
	}
	return strings.TrimSpace("Re: " + subject)
}

// bodyText gives the text the line ends of a mail and drops what a mail must not hold.
func bodyText(s string) string {
	s = strings.ReplaceAll(strings.ReplaceAll(strings.ToValidUTF8(s, ""), "\r\n", "\n"), "\r", "\n")
	s = strings.Map(func(r rune) rune {
		if r != '\n' && r != '\t' && unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
	return strings.ReplaceAll(s, "\n", "\r\n")
}

// BuildDraft writes the mail of a draft: plain text in UTF-8. Every value of the original is
// cleaned first, because an encoded word of a header can hold a line break.
func BuildDraft(d Draft) ([]byte, error) {
	to := Address{Name: clean(d.Original.Recipient.Name, 200), Address: d.Original.Recipient.Address}
	if !ValidAddress(d.From) || !ValidAddress(to.Address) {
		return nil, errors.New("build the draft: an address is not valid")
	}
	var h message.Header
	h.SetDate(d.Date)
	h.SetAddressList("From", []*message.Address{{Address: d.From}})
	h.SetAddressList("To", []*message.Address{{Name: to.Name, Address: to.Address}})
	h.SetSubject(ReplySubject(d.Original.Subject))
	if err := h.GenerateMessageIDWithHostname(d.From[strings.LastIndex(d.From, "@")+1:]); err != nil {
		return nil, fmt.Errorf("make the Message-ID: %w", err)
	}
	if id := d.Original.MessageID; id != "" && len(id) <= maxID && printable(id) {
		h.SetMsgIDList("In-Reply-To", []string{id})
		references := append(slices.DeleteFunc(slices.Clone(d.Original.References), func(r string) bool {
			return len(r) > maxID || !printable(r)
		}), id)
		if len(references) > maxReferences {
			// The first says where the thread began, the last ones what is answered.
			references = append(references[:1], references[len(references)-maxReferences+1:]...)
		}
		h.SetMsgIDList("References", references)
	}
	h.SetContentType("text/plain", map[string]string{"charset": "utf-8"})

	var out bytes.Buffer
	w, err := message.CreateSingleInlineWriter(&out, h)
	if err != nil {
		return nil, fmt.Errorf("build the draft: %w", err)
	}
	if _, err := io.WriteString(w, bodyText(d.Text)); err != nil {
		return nil, fmt.Errorf("build the draft: %w", err)
	}
	if err := w.Close(); err != nil {
		return nil, fmt.Errorf("build the draft: %w", err)
	}
	return out.Bytes(), nil
}

// AppendDraft puts a draft into a folder. The draft counts as read, so the folder shows no unread
// mail. The error is ErrNoDrafts when the folder is not there and ErrUnconfirmed when nobody knows
// whether the draft was saved.
func (s *Session) AppendDraft(folder string, raw []byte) error {
	defer s.begin(controlBytes)()
	command := s.client.Append(folder, int64(len(raw)), &imap.AppendOptions{Flags: []imap.Flag{imap.FlagDraft, imap.FlagSeen}})
	// A server can refuse before it takes the mail. The write then fails and Wait has the answer.
	_, writeErr := command.Write(raw)
	closeErr := command.Close()
	_, err := command.Wait()
	var refusal *imap.Error
	if errors.As(err, &refusal) && (refusal.Type == imap.StatusResponseTypeNo || refusal.Type == imap.StatusResponseTypeBad) {
		if refusal.Code == imap.ResponseCodeTryCreate {
			return ErrNoDrafts
		}
		return ErrFailed
	}
	if err != nil || writeErr != nil || closeErr != nil {
		return ErrUnconfirmed
	}
	return nil
}
