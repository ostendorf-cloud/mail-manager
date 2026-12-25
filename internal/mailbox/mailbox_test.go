// SPDX-License-Identifier: Elastic-2.0

package mailbox

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/google/go-cmp/cmp"

	"github.com/ostendorf-cloud/mail-manager/internal/mailstub"
	"github.com/ostendorf-cloud/mail-manager/internal/secret"
)

type names map[string][]string

func (n names) LookupNetIP(_ context.Context, _, host string) ([]netip.Addr, error) {
	var out []netip.Addr
	for _, a := range n[host] {
		out = append(out, netip.MustParseAddr(a))
	}
	return out, nil
}

func TestInternalAddressesAreRefused(t *testing.T) {
	t.Parallel()
	resolver := names{"public.example": {"93.184.215.14"}, "inside.example": {"10.0.0.5"}, "mixed.example": {"93.184.215.14", "127.0.0.1"}}
	for _, host := range []string{
		"127.0.0.1", "127.8.8.8", "0.0.0.0", "10.1.2.3", "172.16.0.1", "192.168.1.1", "169.254.169.254", "100.64.0.1",
		"224.0.0.1", "255.255.255.255", "::1", "::", "fe80::1", "fd00::1", "fc00::1", "ff02::1", "::ffff:127.0.0.1",
		"::ffff:10.0.0.1", "::ffff:169.254.169.254", "64:ff9b::a00:1", "2002:a00:1::", "inside.example", "mixed.example",
	} {
		if _, err := resolve(t.Context(), resolver, host, nil); !errors.Is(err, ErrHostNotAllowed) {
			t.Errorf("%s: %v", host, err)
		}
		if _, err := resolve(t.Context(), resolver, host, []string{strings.ToUpper(host)}); err != nil {
			t.Errorf("%s as a private mail host: %v", host, err)
		}
	}
	for _, host := range []string{"93.184.215.14", "2606:2800:21f:cb07:6820:80da:af6b:8b2c", "public.example"} {
		if _, err := resolve(t.Context(), resolver, host, nil); err != nil {
			t.Errorf("%s: %v", host, err)
		}
	}
	if _, err := resolve(t.Context(), resolver, "unknown.example", nil); !errors.Is(err, ErrConnect) {
		t.Errorf("unknown name: %v", err)
	}
}

func start(t *testing.T, o mailstub.Options) (*mailstub.Server, *Dialer, Login) {
	t.Helper()
	o.Username, o.Password = "u", "p"
	server, err := mailstub.Start(o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(server.Close)
	roots := x509.NewCertPool()
	roots.AppendCertsFromPEM(server.CA)
	security := SecurityTLS
	if o.StartTLS {
		security = SecurityStartTLS
	}
	return server, &Dialer{PrivateHosts: []string{"127.0.0.1"}, Roots: roots, Timeout: 2 * time.Second},
		Login{Host: "127.0.0.1", Port: server.Port(), Security: security, Username: "u", Password: secret.String("p")}
}

func connect(t *testing.T, d *Dialer, l Login) *Session {
	t.Helper()
	s, err := d.Connect(t.Context(), l)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s
}

func TestReadAMail(t *testing.T) {
	t.Parallel()
	for name, startTLS := range map[string]bool{"tls": false, "starttls": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			server, dialer, login := start(t, mailstub.Options{StartTLS: startTLS})
			if _, err := server.Append(mailstub.Inbox, []byte("From: =?utf-8?q?J=C3=BCrgen?= <j@example.com>\n"+
				"Subject: =?iso-8859-1?q?Gr=FC=DFe?=\nMessage-ID: <1@x>\nList-Id: The list <list.example.com>\n"+
				"X-GitHub-Reason: mention\n\nHello\n"), time.Now()); err != nil {
				t.Fatal(err)
			}
			s := connect(t, dialer, login)
			inbox, err := s.SelectInbox(true)
			if err != nil || inbox.UIDValidity == 0 {
				t.Fatal(inbox, err)
			}
			uids, err := s.SearchAbove(0)
			if err != nil || len(uids) != 1 {
				t.Fatal(uids, err)
			}
			if again, err := s.SearchAbove(uids[0]); err != nil || len(again) != 0 {
				t.Fatal(again, err)
			}
			h, err := s.Headers(uids)
			if err != nil {
				t.Fatal(err)
			}
			got := h[0]
			if got.Subject != "Grüße" || got.SenderName != "Jürgen" || got.SenderAddress != "j@example.com" ||
				got.ListID != "list.example.com" || got.GitHubReason != "mention" || !got.Automated || got.Seen {
				t.Errorf("%+v", got)
			}
			if text, _, err := s.Text(uids[0]); err != nil || text != "Hello" {
				t.Errorf("%q %v", text, err)
			}
			if server.Unseen(mailstub.Inbox) != 1 {
				t.Error("reading marked the mail as read")
			}
			folders, err := s.Folders()
			want := []Folder{{Name: mailstub.Archive, Archive: true}, {Name: mailstub.Drafts, Drafts: true}, {Name: mailstub.Invoices}, {Name: mailstub.Trash, Trash: true}}
			if diff := cmp.Diff(want, folders); err != nil || diff != "" {
				t.Errorf("%v %s", err, diff)
			}
		})
	}
}

func TestConnectFailures(t *testing.T) {
	t.Parallel()
	server, dialer, login := start(t, mailstub.Options{})

	wrong := login
	wrong.Password = "nope"
	if _, err := dialer.Connect(t.Context(), wrong); !errors.Is(err, ErrSignIn) {
		t.Errorf("wrong password: %v", err)
	}
	if server.Logins.Load() != 1 {
		t.Errorf("%d sign-ins", server.Logins.Load())
	}
	untrusted := *dialer
	untrusted.Roots = x509.NewCertPool()
	if _, err := untrusted.Connect(t.Context(), login); !errors.Is(err, ErrTLS) {
		t.Errorf("wrong certificate: %v", err)
	}

	// A server that accepts and says nothing.
	listener, err := net.Listen("tcp", "127.0.0.1:0") //nolint:noctx // A test.
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	hanging := *dialer
	hanging.Timeout = 300 * time.Millisecond
	silent := login
	silent.Port = listener.Addr().(*net.TCPAddr).Port
	for _, security := range []string{SecurityTLS, SecurityStartTLS} {
		silent.Security = security
		started := time.Now()
		if _, err := hanging.Connect(t.Context(), silent); err == nil || time.Since(started) > 5*time.Second {
			t.Errorf("%s hangs: %v", security, err)
		}
	}
}

// Too many connections and faults of the server say nothing about the password.
func TestRefusedSignIns(t *testing.T) {
	t.Parallel()
	server, dialer, login := start(t, mailstub.Options{})
	for code, want := range map[imap.ResponseCode]error{
		imap.ResponseCodeLimit: ErrConnect, imap.ResponseCodeInUse: ErrConnect, imap.ResponseCodeServerBug: ErrConnect,
		imap.ResponseCodeContactAdmin: ErrConnect, imap.ResponseCodeUnavailable: ErrConnect,
		imap.ResponseCodeAuthenticationFailed: ErrSignIn,
	} {
		server.Refuse(code)
		if _, err := dialer.Connect(t.Context(), login); !errors.Is(err, want) {
			t.Errorf("%s: %v", code, err)
		}
	}
	// A NO without a code.
	server.Refuse("")
	login.Password = "nope"
	if _, err := dialer.Connect(t.Context(), login); !errors.Is(err, ErrSignIn) {
		t.Errorf("without a code: %v", err)
	}
}

func TestNoTrashFolder(t *testing.T) {
	t.Parallel()
	_, dialer, login := start(t, mailstub.Options{NoTrash: true})
	folders, err := connect(t, dialer, login).Folders()
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range folders {
		if f.Trash {
			t.Errorf("%+v is the trash", f)
		}
	}
}

// Several mails are moved and marked with one command, and only those.
func TestChangeSeveralMails(t *testing.T) {
	t.Parallel()
	for name, noMove := range map[string]bool{"move": false, "no move": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			server, dialer, login := start(t, mailstub.Options{NoMove: noMove})
			var uids []uint32
			for range 4 {
				uid, err := server.Append(mailstub.Inbox, []byte("Subject: x\n\nx\n"), time.Now())
				if err != nil {
					t.Fatal(err)
				}
				uids = append(uids, uid)
			}
			s := connect(t, dialer, login)
			if _, err := s.SelectInbox(false); err != nil {
				t.Fatal(err)
			}
			if err := s.MarkRead(uids[:2]); err != nil || server.Unseen(mailstub.Inbox) != 2 {
				t.Fatal(err, server.Unseen(mailstub.Inbox))
			}
			err := s.Move([]uint32{uids[0], uids[2]}, mailstub.Trash)
			if noMove {
				if !errors.Is(err, ErrMoveMissing) || server.Count(mailstub.Inbox) != 4 || server.Count(mailstub.Trash) != 0 {
					t.Fatal(err, server.Count(mailstub.Inbox), server.Count(mailstub.Trash))
				}
				return
			}
			if err != nil || server.Count(mailstub.Inbox) != 2 || server.Count(mailstub.Trash) != 2 {
				t.Fatal(err, server.Count(mailstub.Inbox), server.Count(mailstub.Trash))
			}
			present, err := s.Present(uids)
			if diff := cmp.Diff([]uint32{uids[1], uids[3]}, present); err != nil || diff != "" {
				t.Errorf("%v %s", err, diff)
			}
			if gone, err := s.Present(nil); err != nil || len(gone) != 0 {
				t.Errorf("no mail asked for: %v %v", gone, err)
			}
		})
	}
}

// A moved mail is found again by its hash, also without UIDPLUS, and can be made unread and moved
// back.
func TestFindAMovedMail(t *testing.T) {
	t.Parallel()
	server, dialer, login := start(t, mailstub.Options{})
	var want [][]byte
	// More than one batch, with two equal mails of which one is wanted.
	for i := range findBatch + 20 {
		if _, err := server.Append(mailstub.Archive, fmt.Appendf(nil, "Subject: %d\n\nx\n", i), time.Now(), imap.FlagSeen); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		if _, err := server.Append(mailstub.Archive, []byte("Subject: twice\n\nx\n"), time.Unix(0, 0), imap.FlagSeen); err != nil {
			t.Fatal(err)
		}
	}
	s := connect(t, dialer, login)
	if _, err := s.SelectFolder("Missing", false); !errors.Is(err, ErrFolder) || Code(err) != "folder_unavailable" {
		t.Errorf("a missing folder: %v", err)
	}
	if _, err := s.SelectFolder(mailstub.Archive, false); err != nil {
		t.Fatal(err)
	}
	headers, err := s.Headers([]uint32{1, findBatch + 21})
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range headers {
		want = append(want, h.MessageIDHash)
	}
	want = append(want, []byte("not there"))
	var found []uint32
	batches := 0
	if err := s.Find(want, func(batch []Found) error {
		batches++
		for _, f := range batch {
			found = append(found, f.UID)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff([]uint32{findBatch + 22, 1}, found); diff != "" || batches != 2 {
		t.Errorf("batches %d:\n%s", batches, diff)
	}
	if err := s.MarkUnread(found); err != nil {
		t.Fatal(err)
	}
	if err := s.Move(found, "INBOX"); err != nil {
		t.Fatal(err)
	}
	if server.Count(mailstub.Inbox) != 2 || server.Unseen(mailstub.Inbox) != 2 {
		t.Errorf("inbox %d, unread %d", server.Count(mailstub.Inbox), server.Unseen(mailstub.Inbox))
	}
}

// Trash and junk are known by the marks of the server only.
func TestTrashOrJunk(t *testing.T) {
	t.Parallel()
	_, dialer, login := start(t, mailstub.Options{Junk: true})
	folders, err := connect(t, dialer, login).Folders()
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]bool{mailstub.Trash: true, mailstub.Junk: true, mailstub.Archive: false, "Spam": false} {
		if got := TrashOrJunk(folders, name); got != want {
			t.Errorf("%s: %v", name, got)
		}
	}
}
