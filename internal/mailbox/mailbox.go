// SPDX-License-Identifier: Elastic-2.0

// Package mailbox reads a mailbox by IMAP, marks mails as read or unread or moves them into another
// folder, finds a moved mail again, writes drafts of replies, and on request of the person creates a
// folder and subscribes to it. It never expunges or sends, it deletes only by moving to the trash,
// and it never renames or deletes a folder.
//
// No type of the IMAP library leaves the package. No error holds text of the server, because it
// could repeat an address or a subject.
package mailbox

import (
	"cmp"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"mime"
	"net"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/emersion/go-message/charset"

	"github.com/ostendorf-cloud/mail-manager/internal/secret"
)

// The reasons an operation fails. Each has a stable code, see Code.
var (
	ErrHostNotAllowed = errors.New("the address of the server is not allowed")
	ErrConnect        = errors.New("the server cannot be reached")
	ErrTLS            = errors.New("the encrypted connection failed")
	ErrSignIn         = errors.New("the server refused the sign-in")
	ErrInbox          = errors.New("the inbox cannot be opened")
	ErrGone           = errors.New("the mail is no longer there")
	ErrMoveMissing    = errors.New("the server cannot move mail")
	ErrFailed         = errors.New("the server refused the command")
	ErrNoDrafts       = errors.New("the drafts folder is not there")
	ErrUnconfirmed    = errors.New("the connection ended while the draft was saved")
	ErrFolderName     = errors.New("the folder cannot be created with this name")
	ErrFolder         = errors.New("the folder cannot be opened")
)

// CodeInternal is the code of an error that is not one of this package.
const CodeInternal = "internal"

// Code is the stable code of an error of this package.
func Code(err error) string {
	for code, target := range map[string]error{
		"connect_failed": ErrConnect, "host_not_allowed": ErrHostNotAllowed, "tls_failed": ErrTLS, "sign_in_failed": ErrSignIn,
		"inbox_unavailable": ErrInbox, "message_gone": ErrGone, "move_not_supported": ErrMoveMissing,
		"mailbox_unavailable": ErrFailed, "drafts_unknown": ErrNoDrafts, "draft_unconfirmed": ErrUnconfirmed,
		"folder_unavailable": ErrFolder,
	} {
		if errors.Is(err, target) {
			return code
		}
	}
	return CodeInternal
}

// The ways to encrypt a connection.
const (
	SecurityTLS      = "tls"
	SecurityStartTLS = "starttls"
)

// Login is how to reach one mailbox.
type Login struct {
	Host     string
	Port     int
	Security string
	Username string
	Password secret.String
}

// Dialer connects to IMAP servers.
type Dialer struct {
	// PrivateHosts may have an address of an internal network.
	PrivateHosts []string
	// Roots are the certificate authorities, those of the system when nil.
	Roots *x509.CertPool
	// Timeout bounds the connection with its sign-in, and every command after it. Default 30s.
	Timeout time.Duration
	// Resolver is net.DefaultResolver when nil.
	Resolver Resolver
	// DialPort replaces the port in tests.
	DialPort func(port int) int
}

// notThePassword are the codes of a refused sign-in that have another cause than the password
// (RFC 5530), for example too many connections.
var notThePassword = []imap.ResponseCode{
	imap.ResponseCodeUnavailable, imap.ResponseCodeLimit, imap.ResponseCodeInUse,
	imap.ResponseCodeServerBug, imap.ResponseCodeContactAdmin,
}

// Session is one signed-in connection. It is not safe for concurrent use.
type Session struct {
	client  *imapclient.Client
	conn    net.Conn
	meter   *meter
	timeout time.Duration
	stop    func() bool
	// redial makes another connection to the same mailbox, after one was closed for too much.
	redial func() (*Session, error)
	// The open folder.
	folder   string
	readOnly bool
	validity uint32
}

// Connect resolves the host once, dials a checked address and signs in. The connection closes when
// ctx ends.
func (d *Dialer) Connect(ctx context.Context, l Login) (*Session, error) {
	timeout := d.Timeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	resolver := d.Resolver
	if resolver == nil {
		resolver = net.DefaultResolver
	}
	setup, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	addrs, err := resolve(setup, resolver, l.Host, d.PrivateHosts)
	if err != nil {
		return nil, err
	}
	port := l.Port
	if d.DialPort != nil {
		port = d.DialPort(port)
	}
	var conn net.Conn
	var dialer net.Dialer
	for _, a := range addrs {
		if conn, err = dialer.DialContext(setup, "tcp", net.JoinHostPort(a.Unmap().String(), strconv.Itoa(port))); err == nil {
			break
		}
	}
	if conn == nil {
		return nil, ErrConnect
	}
	// Ends the sign-in of a server that stops answering.
	abort := context.AfterFunc(setup, func() { _ = conn.Close() })
	defer abort()

	config := &tls.Config{ServerName: l.Host, RootCAs: d.Roots, MinVersion: tls.VersionTLS12}
	var secure net.Conn
	switch l.Security {
	case SecurityTLS:
		direct := tls.Client(conn, config)
		if err = direct.HandshakeContext(setup); err != nil {
			err = tlsError(err)
		}
		secure = direct
	case SecurityStartTLS:
		var upgraded *tls.Conn
		if upgraded, err = startTLS(setup, conn, config); err == nil {
			secure = &greeted{Conn: upgraded, greeting: strings.NewReader("* OK ready\r\n")}
		}
	default:
		err = ErrTLS
	}
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	limit := &meter{Conn: secure, left: controlBytes}
	client := imapclient.New(limit, &imapclient.Options{WordDecoder: &mime.WordDecoder{CharsetReader: charset.Reader}})
	if err := client.WaitGreeting(); err != nil {
		_ = conn.Close()
		return nil, ErrConnect
	}
	if err := client.Login(l.Username, l.Password.Reveal()).Wait(); err != nil {
		_ = client.Close()
		var refusal *imap.Error
		if errors.As(err, &refusal) && refusal.Type == imap.StatusResponseTypeNo && !slices.Contains(notThePassword, refusal.Code) {
			return nil, ErrSignIn
		}
		return nil, ErrConnect
	}
	s := &Session{client: client, conn: conn, meter: limit, timeout: timeout}
	s.redial = func() (*Session, error) { return d.Connect(ctx, l) }
	s.stop = context.AfterFunc(ctx, func() { _ = conn.Close() })
	return s, nil
}

func tlsError(err error) error {
	var certificate *tls.CertificateVerificationError
	var record tls.RecordHeaderError
	var refusal *imap.Error
	if errors.As(err, &certificate) || errors.As(err, &record) || errors.As(err, &refusal) ||
		strings.Contains(err.Error(), "tls:") || strings.Contains(err.Error(), "x509:") {
		return ErrTLS
	}
	return ErrConnect
}

// begin bounds the next command: it may receive limit bytes, and the connection closes when it takes
// too long. Call the result when it is done.
func (s *Session) begin(limit int) func() {
	s.meter.allow(limit)
	timer := time.AfterFunc(s.timeout, func() { _ = s.conn.Close() })
	return func() { timer.Stop() }
}

// wrap turns an error of the library into one of this package.
func (s *Session) wrap(err error) error {
	if s.meter.tooMuch() {
		return ErrTooMuch
	}
	var refusal *imap.Error
	if errors.As(err, &refusal) {
		return ErrFailed
	}
	return ErrConnect
}

// Close signs out.
func (s *Session) Close() {
	done := s.begin(controlBytes)
	defer done()
	_ = s.client.Logout().Wait()
	_ = s.client.Close()
	s.stop()
}

// MoveSupported reports the extension MOVE.
func (s *Session) MoveSupported() bool {
	defer s.begin(controlBytes)()
	return s.client.Caps().Has(imap.CapMove)
}

// Folder is a folder besides the inbox.
type Folder struct {
	Name string
	// Archive marks the folder with the special use \Archive.
	Archive bool
	// Trash marks the folder with the special use \Trash.
	Trash bool
	// Drafts marks the folder with the special use \Drafts.
	Drafts bool
	// Junk marks the folder with the special use \Junk.
	Junk bool
}

// TrashOrJunk says whether the folder name is marked as the trash or for junk. A server can empty
// both by itself.
func TrashOrJunk(folders []Folder, name string) bool {
	return slices.ContainsFunc(folders, func(f Folder) bool { return (f.Trash || f.Junk) && f.Name == name })
}

// Folders lists the folders a mail can be moved to.
func (s *Session) Folders() ([]Folder, error) {
	defer s.begin(folderBytes)()
	var options *imap.ListOptions
	if caps := s.client.Caps(); caps.Has(imap.CapSpecialUse) && caps.Has(imap.CapListExtended) {
		options = &imap.ListOptions{ReturnSpecialUse: true}
	}
	command := s.client.List("", "*", options)
	folders := []Folder{}
	for l := command.Next(); l != nil; l = command.Next() {
		if strings.EqualFold(l.Mailbox, "INBOX") || slices.Contains(l.Attrs, imap.MailboxAttrNoSelect) ||
			slices.Contains(l.Attrs, imap.MailboxAttrNonExistent) || utf8.RuneCountInString(l.Mailbox) > maxFolderName {
			continue
		}
		archive := slices.Contains(l.Attrs, imap.MailboxAttrArchive)
		trash := slices.Contains(l.Attrs, imap.MailboxAttrTrash)
		drafts := slices.Contains(l.Attrs, imap.MailboxAttrDrafts)
		junk := slices.Contains(l.Attrs, imap.MailboxAttrJunk)
		// The folders with a special use that matters here are kept also when they come late.
		if len(folders) < maxFolders || archive || trash || drafts || junk {
			folders = append(folders, Folder{Name: l.Mailbox, Archive: archive, Trash: trash, Drafts: drafts, Junk: junk})
		}
		if len(folders) > 2*maxFolders {
			break
		}
	}
	if err := command.Close(); err != nil {
		return nil, s.wrap(err)
	}
	slices.SortFunc(folders, func(a, b Folder) int { return strings.Compare(a.Name, b.Name) })
	return folders, nil
}

// Special returns the names of the first folders that are marked as the archive and for drafts,
// nil without one.
func Special(folders []Folder) (archive, drafts *string) {
	for _, f := range folders {
		if f.Archive && archive == nil {
			archive = &f.Name
		}
		if f.Drafts && drafts == nil {
			drafts = &f.Name
		}
	}
	return archive, drafts
}

// CreateFolder creates the folder name below parent, or at the top without one, and returns its
// full name. A folder that exists already counts as created.
func (s *Session) CreateFolder(parent, name string) (string, error) {
	prefix, separator, err := s.place(parent)
	if err != nil {
		return "", err
	}
	full := prefix + name
	if strings.TrimSpace(name) == "" || !utf8.ValidString(name) || strings.ContainsFunc(name, unicode.IsControl) ||
		(separator != 0 && strings.ContainsRune(name, separator)) || utf8.RuneCountInString(full) > maxFolderName ||
		strings.EqualFold(full, "INBOX") {
		return "", ErrFolderName
	}
	done := s.begin(controlBytes)
	err = s.client.Create(full, nil).Wait()
	done()
	if err != nil {
		var refusal *imap.Error
		if !errors.As(err, &refusal) || refusal.Code != imap.ResponseCodeAlreadyExists {
			wrapped := s.wrap(err)
			// Not every server says why it refused.
			if _, ok, listErr := s.lookUp(full); listErr != nil || !ok {
				return "", wrapped
			}
		}
	}
	// Mail clients show subscribed folders. The folder is there also when this fails.
	done = s.begin(controlBytes)
	defer done()
	_ = s.client.Subscribe(full).Wait()
	return full, nil
}

// place is what a new folder name is appended to, and the separator of the folders there.
func (s *Session) place(parent string) (string, rune, error) {
	if parent != "" {
		separator, ok, err := s.lookUp(parent)
		if err != nil {
			return "", 0, err
		}
		if !ok || separator == 0 {
			return "", 0, ErrFolderName
		}
		return parent + string(separator), separator, nil
	}
	if !s.client.Caps().Has(imap.CapNamespace) {
		return "", 0, nil
	}
	defer s.begin(controlBytes)()
	data, err := s.client.Namespace().Wait()
	if err != nil {
		return "", 0, s.wrap(err)
	}
	if len(data.Personal) == 0 {
		return "", 0, nil
	}
	return data.Personal[0].Prefix, data.Personal[0].Delim, nil
}

// lookUp asks for one folder and returns its separator.
func (s *Session) lookUp(name string) (rune, bool, error) {
	defer s.begin(folderBytes)()
	command := s.client.List("", name, nil)
	var separator rune
	found := false
	// A name with a wildcard matches more than itself.
	for l := command.Next(); l != nil; l = command.Next() {
		if l.Mailbox == name && !slices.Contains(l.Attrs, imap.MailboxAttrNonExistent) {
			separator, found = l.Delim, true
		}
	}
	if err := command.Close(); err != nil {
		return 0, false, s.wrap(err)
	}
	return separator, found, nil
}

// Inbox is the state of the inbox, or of another folder, when it was opened.
type Inbox struct {
	UIDValidity uint32
	// UIDNext is the UID the next mail gets, 0 when the server does not say.
	UIDNext uint32
}

// SelectInbox opens the inbox. Reading opens it read-only.
func (s *Session) SelectInbox(readOnly bool) (Inbox, error) { return s.SelectFolder("INBOX", readOnly) }

// SelectFolder opens a folder. An inbox that cannot be opened gives ErrInbox, another folder
// ErrFolder.
func (s *Session) SelectFolder(name string, readOnly bool) (Inbox, error) {
	defer s.begin(controlBytes)()
	data, err := s.client.Select(name, &imap.SelectOptions{ReadOnly: readOnly}).Wait()
	if err != nil {
		if err = s.wrap(err); errors.Is(err, ErrFailed) {
			if strings.EqualFold(name, "INBOX") {
				return Inbox{}, ErrInbox
			}
			return Inbox{}, ErrFolder
		}
		return Inbox{}, err
	}
	s.folder, s.readOnly, s.validity = name, readOnly, data.UIDValidity
	return Inbox{UIDValidity: data.UIDValidity, UIDNext: uint32(data.UIDNext)}, nil
}

// reopen replaces a connection that was closed and opens the same folder again.
func (s *Session) reopen() error {
	fresh, err := s.redial()
	if errors.Is(err, ErrSignIn) {
		// The next look signs in from the start and marks the mailbox.
		return ErrConnect
	}
	if err != nil {
		return err
	}
	inbox, err := fresh.SelectFolder(s.folder, s.readOnly)
	if err == nil && inbox.UIDValidity != s.validity {
		// The UIDs name other mails now.
		err = ErrFailed
	}
	if err != nil {
		fresh.Close()
		return err
	}
	s.Close()
	*s = *fresh
	return nil
}

// SearchSince returns the UIDs of the mails that arrived on or after the day of since.
func (s *Session) SearchSince(since time.Time) ([]uint32, error) {
	return s.search(&imap.SearchCriteria{Since: since})
}

// SearchAbove returns the UIDs above last.
func (s *Session) SearchAbove(last uint32) ([]uint32, error) {
	if last == ^uint32(0) {
		return nil, nil
	}
	var set imap.UIDSet
	set.AddRange(imap.UID(last+1), 0)
	uids, err := s.search(&imap.SearchCriteria{UID: []imap.UIDSet{set}})
	// n:* also matches the last mail when its UID is below n.
	return slices.DeleteFunc(uids, func(u uint32) bool { return u <= last }), err
}

func (s *Session) search(criteria *imap.SearchCriteria) ([]uint32, error) {
	defer s.begin(inboxBytes)()
	data, err := s.client.UIDSearch(criteria, nil).Wait()
	if err != nil {
		return nil, s.wrap(err)
	}
	set, _ := data.All.(imap.UIDSet)
	return expand(set)
}

// expand lists the UIDs of an answer. It counts them first, and refuses "*", which the library
// cannot list.
func expand(set imap.UIDSet) ([]uint32, error) {
	count := uint64(0)
	for _, r := range set {
		if r.Start == 0 || r.Stop < r.Start {
			return nil, ErrFailed
		}
		if count += uint64(r.Stop-r.Start) + 1; count > maxUIDs {
			return nil, ErrTooMuch
		}
	}
	uids := make([]uint32, 0, count)
	for _, r := range set {
		for u := uint64(r.Start); u <= uint64(r.Stop); u++ {
			uids = append(uids, uint32(u)) //nolint:gosec // At most the UID r.Stop.
		}
	}
	slices.Sort(uids)
	return uids, nil
}

// Seen returns every mail of the inbox with whether it is read.
func (s *Session) Seen() (map[uint32]bool, error) {
	defer s.begin(inboxBytes)()
	out := map[uint32]bool{}
	if m := s.client.Mailbox(); m != nil && m.NumMessages == 0 {
		return out, nil
	}
	var all imap.UIDSet
	all.AddRange(1, 0)
	// One mail at a time, so only the two values of each are kept.
	command := s.client.Fetch(all, &imap.FetchOptions{UID: true, Flags: true})
	for data := command.Next(); data != nil; data = command.Next() {
		m, err := data.Collect()
		if err != nil {
			break
		}
		out[uint32(m.UID)] = slices.Contains(m.Flags, imap.FlagSeen)
	}
	if err := command.Close(); err != nil {
		return nil, s.wrap(err)
	}
	return out, nil
}

// Present returns those of the mails that are still in the open inbox, in ascending order.
func (s *Session) Present(uids []uint32) ([]uint32, error) {
	// An empty set would be no condition at all.
	if len(uids) == 0 {
		return nil, nil
	}
	found, err := s.search(&imap.SearchCriteria{UID: []imap.UIDSet{uidSet(uids)}})
	if err != nil {
		return nil, err
	}
	asked := make(map[uint32]bool, len(uids))
	for _, u := range uids {
		asked[u] = true
	}
	return slices.DeleteFunc(found, func(u uint32) bool { return !asked[u] }), nil
}

// Header is what is read of a mail without its text.
type Header struct {
	UID           uint32
	MessageIDHash []byte
	SenderName    string
	SenderAddress string
	Subject       string
	ReceivedAt    time.Time
	Seen          bool
	// ListID, GitHubReason and Automated are the headers that say what sent the mail.
	ListID       string
	GitHubReason string
	Automated    bool
	// UnsubscribeWeb and UnsubscribeMail are the https and the mailto address to unsubscribe.
	UnsubscribeWeb  string
	UnsubscribeMail string
	// Recipients are the addresses of To and Cc, lower case, at most 20.
	Recipients []string
	// GitHubKind is what a mail of GitHub is about, empty when that is not known.
	GitHubKind string
	// TooLarge says that the headers are more than a command may receive. None of them is known.
	TooLarge bool
}

var headerSection = &imap.FetchItemBodySection{
	Specifier:    imap.PartSpecifierHeader,
	HeaderFields: []string{"List-Id", "Auto-Submitted", "Precedence", "X-GitHub-Reason", "List-Unsubscribe"},
	Peek:         true,
}

// Headers reads the headers of the mails. Senders make them as long as they like, so those of many
// mails can be more than a command may receive. They are then read again in halves, over a new
// connection. Of a mail whose headers alone are too large, only what the server notes itself is
// read, so it is still listed, see Header.TooLarge.
func (s *Session) Headers(uids []uint32) ([]Header, error) {
	if len(uids) == 0 {
		return nil, nil
	}
	out, err := s.headers(uids, false)
	if !errors.Is(err, ErrTooMuch) {
		return out, err
	}
	if err := s.reopen(); err != nil {
		return nil, err
	}
	if len(uids) == 1 {
		return s.headers(uids, true)
	}
	first, err := s.Headers(uids[:len(uids)/2])
	if err != nil {
		return nil, err
	}
	rest, err := s.Headers(uids[len(uids)/2:])
	if err != nil {
		return nil, err
	}
	return append(first, rest...), nil
}

// headers reads the mails with one command, without any header when tooLarge.
func (s *Session) headers(uids []uint32, tooLarge bool) ([]Header, error) {
	defer s.begin(headerBytes)()
	options := &imap.FetchOptions{UID: true, Flags: true, InternalDate: true}
	if tooLarge {
		options.RFC822Size = true
	} else {
		options.Envelope = true
		options.BodySection = []*imap.FetchItemBodySection{headerSection}
	}
	command := s.client.Fetch(uidSet(uids), options)
	asked := make(map[uint32]bool, len(uids))
	for _, u := range uids {
		asked[u] = true
	}
	out := make([]Header, 0, len(uids))
	for data := command.Next(); data != nil; data = command.Next() {
		m, err := data.Collect()
		if err != nil {
			break
		}
		// Only what was asked for, and each once, so an answer cannot grow the result.
		if (m.Envelope == nil && !tooLarge) || !asked[uint32(m.UID)] {
			continue
		}
		delete(asked, uint32(m.UID))
		h := Header{UID: uint32(m.UID), ReceivedAt: m.InternalDate.UTC(), Seen: slices.Contains(m.Flags, imap.FlagSeen), Recipients: []string{}}
		if tooLarge {
			h.TooLarge, h.MessageIDHash = true, identityWithoutHeaders(m.InternalDate, m.RFC822Size)
			out = append(out, h)
			continue
		}
		h.MessageIDHash, h.Subject = identity(m.Envelope), clean(m.Envelope.Subject, 500)
		if len(m.Envelope.From) > 0 {
			from := m.Envelope.From[0]
			h.SenderName = clean(from.Name, 200)
			h.SenderAddress = clean(from.Addr(), 320)
		}
		readKind(&h, m.FindBodySection(headerSection))
		readAddresses(&h, m.Envelope)
		out = append(out, h)
	}
	if err := command.Close(); err != nil {
		return nil, s.wrap(err)
	}
	return out, nil
}

// identity identifies a mail across folders and UIDs, by a hash of its Message-ID, sender, subject
// and date. The sender of a mail chooses its Message-ID, and everyone who got a mail knows it, so
// the ID alone would let a stranger's mail take the place of a stored one. Each value is preceded
// by its length, so no value can pass for another.
func identity(e *imap.Envelope) []byte {
	values := []string{e.MessageID, e.Subject, e.Date.UTC().Format(time.RFC3339)}
	for _, from := range e.From {
		values = append(values, from.Name, from.Addr())
	}
	h := sha256.New()
	for _, v := range values {
		_, _ = fmt.Fprintf(h, "%d:%s", len(v), v)
	}
	return h.Sum(nil)
}

// identityWithoutHeaders identifies a mail whose headers are too large, by when the server got it
// and how large it is. No value of identity starts like it, so neither can pass for the other.
func identityWithoutHeaders(received time.Time, size int64) []byte {
	sum := sha256.Sum256(fmt.Appendf(nil, "without headers %s %d", received.UTC().Format(time.RFC3339), size))
	return sum[:]
}

func uidSet(uids []uint32) imap.UIDSet {
	var set imap.UIDSet
	for _, u := range uids {
		set.AddNum(imap.UID(u))
	}
	return set
}

// Verify checks that the UID of the open folder still holds the mail with the hash, and returns
// whether it is read.
func (s *Session) Verify(uid uint32, hash []byte) (bool, error) {
	headers, err := s.Headers([]uint32{uid})
	if err != nil {
		return false, err
	}
	if len(headers) != 1 || headers[0].UID != uid || string(headers[0].MessageIDHash) != string(hash) {
		return false, ErrGone
	}
	return headers[0].Seen, nil
}

// Found is a mail of the open folder that Find looked for.
type Found struct {
	UID  uint32
	Hash []byte
	Seen bool
}

// findBatch is how many headers Find reads at a time.
const findBatch = 200

// Find looks for the mails with the hashes in the open folder, the newest first, at most as many
// per hash as it is wanted. It calls found after each batch of headers, also without a match, until
// every mail is found or the folder ends. The hash is all it needs, so it finds a moved mail on every
// server.
func (s *Session) Find(wanted [][]byte, found func([]Found) error) error {
	left := map[string]int{}
	for _, hash := range wanted {
		left[string(hash)]++
	}
	missing := len(wanted)
	if missing == 0 {
		return nil
	}
	uids, err := s.SearchAbove(0)
	if err != nil {
		return err
	}
	for end := len(uids); end > 0 && missing > 0; end -= findBatch {
		headers, err := s.Headers(uids[max(0, end-findBatch):end])
		if err != nil {
			return err
		}
		slices.SortFunc(headers, func(x, y Header) int { return cmp.Compare(y.UID, x.UID) })
		var batch []Found
		for _, h := range headers {
			if left[string(h.MessageIDHash)] > 0 {
				left[string(h.MessageIDHash)]--
				missing--
				batch = append(batch, Found{UID: h.UID, Hash: h.MessageIDHash, Seen: h.Seen})
			}
		}
		if err := found(batch); err != nil {
			return err
		}
	}
	return nil
}

// MarkRead adds the flag \Seen to the mails. The folder is open for writing.
func (s *Session) MarkRead(uids []uint32) error { return s.seen(uids, imap.StoreFlagsAdd) }

// MarkUnread removes the flag \Seen from the mails. The folder is open for writing.
func (s *Session) MarkUnread(uids []uint32) error { return s.seen(uids, imap.StoreFlagsDel) }

func (s *Session) seen(uids []uint32, op imap.StoreFlagsOp) error {
	if len(uids) == 0 {
		return nil
	}
	defer s.begin(controlBytes)()
	err := s.client.Store(uidSet(uids), &imap.StoreFlags{Op: op, Silent: true, Flags: []imap.Flag{imap.FlagSeen}}, nil).Close()
	if err != nil {
		return s.wrap(err)
	}
	return nil
}

// Move moves mails of the open folder into another folder. Without the extension MOVE it does
// nothing: the library would copy, mark as deleted and expunge, which removes every mail of the
// folder that is marked as deleted.
func (s *Session) Move(uids []uint32, folder string) error {
	if !s.MoveSupported() {
		return ErrMoveMissing
	}
	if len(uids) == 0 {
		return nil
	}
	defer s.begin(controlBytes)()
	if _, err := s.client.Move(uidSet(uids), folder).Wait(); err != nil {
		return s.wrap(err)
	}
	return nil
}

// clean makes a header fit for the database: valid text without control characters, cut to at most
// limit characters.
func clean(s string, limit int) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case r == '\t' || r == '\n' || r == '\r':
			return ' '
		case r < 0x20 || r == 0x7f:
			return -1
		}
		return r
	}, strings.ToValidUTF8(s, ""))
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > limit {
		return string(r[:limit])
	}
	return s
}
