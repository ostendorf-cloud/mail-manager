// SPDX-License-Identifier: Elastic-2.0

// Package mailstub is an IMAP server that keeps its mail in memory, for the tests and for the local
// environment. It never runs where a real person signs in.
package mailstub

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
)

// Options say how the server behaves.
type Options struct {
	Username string
	Password string
	// Hosts are the names and addresses of the certificate, localhost and 127.0.0.1 when empty.
	Hosts []string
	// StartTLS serves plain connections that are upgraded, instead of TLS from the start.
	StartTLS bool
	// NoMove leaves out the extension MOVE.
	NoMove bool
	// NoTrash leaves out the folder for deleted mail.
	NoTrash bool
	// NoDrafts leaves out the folder of drafts.
	NoDrafts bool
	// NoArchive marks no folder as the archive.
	NoArchive bool
	// Junk adds a folder that is marked for junk.
	Junk bool
	// Addr is where the server listens, 127.0.0.1:0 when empty.
	Addr string
}

// Server is a running stub with one account.
type Server struct {
	// Addr is where the server listens.
	Addr string
	// CA is the certificate of the server in PEM form. It is its own authority.
	CA []byte
	// Logins counts the sign-ins that were tried.
	Logins atomic.Int64

	user     *imapmemserver.User
	password atomic.Value
	options  Options
	server   *imapserver.Server

	mu      sync.Mutex
	folders []string
	refusal imap.ResponseCode
	onLogin func()
	moves   int // Moves left before the connection drops, 0 for no drop.
	fetches int // The same for fetches.
	appends int // The same for appends.
	saved   []Saved
	junk    []string
	// refuseMoves answers every MOVE with NO.
	refuseMoves bool
}

// MarkJunk marks a folder for junk from now on.
func (s *Server) MarkJunk(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.junk = append(s.junk, name)
}

// Saved is a mail that a client appended.
type Saved struct {
	Folder string
	Raw    []byte
	Flags  []imap.Flag
}

// Saved lists what clients appended, the oldest first.
func (s *Server) Saved() []Saved {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.saved)
}

// Refuse answers every sign-in with NO and the code, until the code is "".
func (s *Server) Refuse(code imap.ResponseCode) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refusal = code
}

// OnLogin runs f while the next sign-in waits for its answer.
func (s *Server) OnLogin(f func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onLogin = f
}

// DropAtMove cuts the connection instead of the n-th MOVE from now, once.
func (s *Server) DropAtMove(n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.moves = n
}

// RefuseMoves answers every MOVE with NO from now on, until it is false.
func (s *Server) RefuseMoves(refuse bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refuseMoves = refuse
}

// refusesMoves reports whether MOVE is answered with NO.
func (s *Server) refusesMoves() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.refuseMoves
}

// DropAtFetch cuts the connection instead of the n-th FETCH from now, once.
func (s *Server) DropAtFetch(n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fetches = n
}

// DropAtAppend cuts the connection instead of the answer to the n-th APPEND from now, once.
func (s *Server) DropAtAppend(n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.appends = n
}

// drops counts a command down and reports whether the connection drops instead of it.
func (s *Server) drops(left *int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	drop := *left == 1
	if *left > 0 {
		*left--
	}
	return drop
}

// The folders every account starts with.
const (
	Inbox    = "INBOX"
	Archive  = "Archive"
	Invoices = "Invoices"
	Trash    = "Trash"
	Drafts   = "Drafts"
)

// Junk is the folder of Options.Junk.
const Junk = "Junk"

func certificate(hosts []string) (tls.Certificate, []byte, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()), Subject: pkix.Name{CommonName: "mail-stub"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().AddDate(1, 0, 0),
		KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true, IsCA: true,
	}
	for _, h := range hosts {
		if ip := net.ParseIP(h); ip != nil {
			template.IPAddresses = append(template.IPAddresses, ip)
		} else {
			template.DNSNames = append(template.DNSNames, h)
		}
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), nil
}

// Start runs a server until Close.
func Start(o Options) (*Server, error) {
	if len(o.Hosts) == 0 {
		o.Hosts = []string{"localhost", "127.0.0.1"}
	}
	if o.Addr == "" {
		o.Addr = "127.0.0.1:0"
	}
	cert, ca, err := certificate(o.Hosts)
	if err != nil {
		return nil, fmt.Errorf("make the certificate: %w", err)
	}
	s := &Server{CA: ca, user: imapmemserver.NewUser(o.Username, o.Password), options: o}
	s.password.Store(o.Password)
	folders := []string{Inbox, Archive, Invoices}
	if !o.NoTrash {
		folders = append(folders, Trash)
	}
	if !o.NoDrafts {
		folders = append(folders, Drafts)
	}
	if o.Junk {
		folders = append(folders, Junk)
		s.junk = []string{Junk}
	}
	for _, f := range folders {
		if err := s.CreateFolder(f); err != nil {
			return nil, err
		}
	}
	caps := imap.CapSet{imap.CapIMAP4rev1: {}, imap.CapSpecialUse: {}, imap.CapListExtended: {}, imap.CapUIDPlus: {}, imap.CapNamespace: {}}
	if !o.NoMove {
		caps[imap.CapMove] = struct{}{}
	}
	config := &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}
	options := &imapserver.Options{
		NewSession: func(conn *imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
			return &session{stub: s, conn: conn}, nil, nil
		},
		Caps:   caps,
		Logger: log.New(io.Discard, "", 0),
	}
	if o.StartTLS {
		options.TLSConfig = config
	} else {
		options.InsecureAuth = true
	}
	s.server = imapserver.New(options)
	listener, err := net.Listen("tcp", o.Addr) //nolint:noctx // A stub without a context.
	if err != nil {
		return nil, fmt.Errorf("listen: %w", err)
	}
	s.Addr = listener.Addr().String()
	if !o.StartTLS {
		listener = tls.NewListener(listener, config)
	}
	go func() { _ = s.server.Serve(listener) }()
	return s, nil
}

// Port is the port the server listens on.
func (s *Server) Port() int {
	_, port, _ := net.SplitHostPort(s.Addr)
	var n int
	_, _ = fmt.Sscan(port, &n)
	return n
}

// Close stops the server.
func (s *Server) Close() { _ = s.server.Close() }

// SetPassword changes the password of the account.
func (s *Server) SetPassword(p string) { s.password.Store(p) }

// CreateFolder adds a folder.
func (s *Server) CreateFolder(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.user.Create(name, nil); err != nil {
		return err
	}
	s.folders = append(s.folders, name)
	return nil
}

// Append puts a mail into a folder and returns its UID.
func (s *Server) Append(folder string, raw []byte, received time.Time, flags ...imap.Flag) (uint32, error) {
	raw = bytes.ReplaceAll(bytes.ReplaceAll(raw, []byte("\r\n"), []byte("\n")), []byte("\n"), []byte("\r\n"))
	data, err := s.user.Append(folder, literal{bytes.NewReader(raw)}, &imap.AppendOptions{Time: received, Flags: flags})
	if err != nil {
		return 0, err
	}
	return uint32(data.UID), nil
}

// ResetInbox empties the inbox and gives it a new UIDVALIDITY.
func (s *Server) ResetInbox() error {
	if err := s.user.Delete(Inbox); err != nil {
		return err
	}
	return s.user.Create(Inbox, nil)
}

// Count is the number of mails of a folder.
func (s *Server) Count(folder string) int {
	data, err := s.user.Status(folder, &imap.StatusOptions{NumMessages: true})
	if err != nil || data.NumMessages == nil {
		return -1
	}
	return int(*data.NumMessages)
}

// Unseen is the number of mails of a folder that are not read.
func (s *Server) Unseen(folder string) int {
	data, err := s.user.Status(folder, &imap.StatusOptions{NumUnseen: true})
	if err != nil || data.NumUnseen == nil {
		return -1
	}
	return int(*data.NumUnseen)
}

type literal struct{ *bytes.Reader }

func (l literal) Size() int64 { return l.Reader.Size() }

type session struct {
	*imapmemserver.UserSession
	stub *Server
	conn *imapserver.Conn
}

// Move implements imapserver.SessionMove.
func (s *session) Move(w *imapserver.MoveWriter, numSet imap.NumSet, dest string) error {
	if s.stub.drops(&s.stub.moves) {
		return s.conn.NetConn().Close()
	}
	if s.stub.refusesMoves() {
		return &imap.Error{Type: imap.StatusResponseTypeNo, Text: "moves are refused"}
	}
	return s.UserSession.Move(w, numSet, dest)
}

// Fetch implements imapserver.Session.
func (s *session) Fetch(w *imapserver.FetchWriter, numSet imap.NumSet, options *imap.FetchOptions) error {
	if s.stub.drops(&s.stub.fetches) {
		return s.conn.NetConn().Close()
	}
	return s.UserSession.Fetch(w, numSet, options)
}

// Append implements imapserver.Session and keeps what arrived.
func (s *session) Append(folder string, r imap.LiteralReader, options *imap.AppendOptions) (*imap.AppendData, error) {
	raw, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	if s.stub.drops(&s.stub.appends) {
		return nil, s.conn.NetConn().Close()
	}
	data, err := s.UserSession.Append(folder, literal{bytes.NewReader(raw)}, options)
	if err == nil {
		s.stub.mu.Lock()
		defer s.stub.mu.Unlock()
		s.stub.saved = append(s.stub.saved, Saved{Folder: folder, Raw: raw, Flags: options.Flags})
	}
	return data, err
}

// Create implements imapserver.Session. List answers from the folders of the stub.
func (s *session) Create(name string, _ *imap.CreateOptions) error {
	return s.stub.CreateFolder(name)
}

// Close implements imapserver.Session, also for a connection that never signed in.
func (s *session) Close() error {
	if s.UserSession == nil {
		return nil
	}
	return s.UserSession.Close()
}

// Login implements imapserver.Session.
func (s *session) Login(username, password string) error {
	s.stub.Logins.Add(1)
	s.stub.mu.Lock()
	refusal, hook := s.stub.refusal, s.stub.onLogin
	s.stub.onLogin = nil
	s.stub.mu.Unlock()
	valid := password == s.stub.password.Load()
	if hook != nil {
		hook()
	}
	if refusal != "" {
		return &imap.Error{Type: imap.StatusResponseTypeNo, Code: refusal, Text: "refused"}
	}
	if !strings.EqualFold(username, s.stub.options.Username) || !valid {
		return imapserver.ErrAuthFailed
	}
	s.UserSession = imapmemserver.NewUserSession(s.stub.user)
	return nil
}

// List implements imapserver.Session. The memory server cannot mark a folder with a special use.
func (s *session) List(w *imapserver.ListWriter, _ string, patterns []string, _ *imap.ListOptions) error {
	if len(patterns) == 0 {
		return w.WriteList(&imap.ListData{Attrs: []imap.MailboxAttr{imap.MailboxAttrNoSelect}, Delim: '/'})
	}
	s.stub.mu.Lock()
	defer s.stub.mu.Unlock()
	for _, name := range s.stub.folders {
		data := &imap.ListData{Mailbox: name, Delim: '/'}
		switch {
		case slices.Contains(s.stub.junk, name):
			data.Attrs = []imap.MailboxAttr{imap.MailboxAttrJunk}
		case name == Archive && !s.stub.options.NoArchive:
			data.Attrs = []imap.MailboxAttr{imap.MailboxAttrArchive}
		case name == Trash:
			data.Attrs = []imap.MailboxAttr{imap.MailboxAttrTrash}
		case name == Drafts:
			data.Attrs = []imap.MailboxAttr{imap.MailboxAttrDrafts}
		}
		if err := w.WriteList(data); err != nil {
			return err
		}
	}
	return nil
}
