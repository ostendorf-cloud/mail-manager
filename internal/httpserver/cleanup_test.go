// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"context"
	"crypto/x509"
	"fmt"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/ostendorf-cloud/mail-manager/internal/api/gen"
	"github.com/ostendorf-cloud/mail-manager/internal/mailbox"
	"github.com/ostendorf-cloud/mail-manager/internal/mailstub"
	"github.com/ostendorf-cloud/mail-manager/internal/secret"
)

const (
	news  = "news@shop.example.com"
	alex  = "alex@example.net"
	token = "reader-token-8f3a" //nolint:gosec // An invented value of a test.
)

// old puts mails of a sender into the inbox that arrived days ago.
func (e *env) old(from string, n, days int, headers ...string) []uint32 {
	e.t.Helper()
	var uids []uint32
	for i := range n {
		received := e.clock.Now().AddDate(0, 0, -days)
		raw := fmt.Sprintf("From: A Sender <%s>\nTo: %s\nSubject: Private subject %d\nMessage-ID: <%s>\n%s\nText\n",
			from, mailUser, i, uuid.NewString(), strings.Join(append(headers, ""), "\n"))
		uid, err := e.mail.Append(mailstub.Inbox, []byte(raw), received)
		if err != nil {
			e.t.Fatal(err)
		}
		uids = append(uids, uid)
	}
	return uids
}

var unsubscribeHeader = "List-Unsubscribe: <https://shop.example.com/u?r=" + token + ">, <mailto:leave@shop.example.com>"

// work runs one of the two loops until nothing is due.
func (e *env) work(step func(context.Context) (bool, error)) {
	e.t.Helper()
	for range 100 {
		busy, err := step(e.t.Context())
		if err != nil {
			e.t.Fatal(err)
		}
		if !busy {
			return
		}
	}
	e.t.Fatal("the work does not end")
}

func (e *env) scanAll() {
	e.t.Helper()
	e.work(e.worker.ScanNext)
}

func (e *env) cleanAll() {
	e.t.Helper()
	e.work(e.worker.CleanNext)
}

func path(box gen.Mailbox, what string) string {
	return "/v1/mailboxes/" + box.Id.String() + "/" + what
}

func (c *browser) scan(box gen.Mailbox) {
	c.e.t.Helper()
	c.call(http.MethodPost, path(box, "scan"), nil, http.StatusAccepted, nil)
	c.e.scanAll()
}

func (c *browser) scans(box gen.Mailbox) gen.MailboxScan {
	c.e.t.Helper()
	var out gen.MailboxScan
	c.call(http.MethodGet, path(box, "scan"), nil, http.StatusOK, &out)
	return out
}

// senders returns every sender by its address, over pages of one.
func (c *browser) senders(box gen.Mailbox) map[string]gen.Sender {
	c.e.t.Helper()
	out := map[string]gen.Sender{}
	for next := ""; ; {
		var page gen.SenderPage
		c.call(http.MethodGet, path(box, "senders?limit=1")+next, nil, http.StatusOK, &page)
		for _, s := range page.Items {
			out[s.SenderAddress] = s
		}
		if page.NextCursor == nil {
			return out
		}
		next = "&cursor=" + *page.NextCursor
	}
}

func (c *browser) preview(box gen.Mailbox, body map[string]any) gen.Cleanup {
	c.e.t.Helper()
	var out gen.Cleanup
	c.call(http.MethodPost, path(box, "cleanups"), body, http.StatusCreated, &out)
	return out
}

func (c *browser) refused(method, path string, body any, status int, code gen.ProblemCode) {
	c.e.t.Helper()
	var problem gen.Problem
	c.call(method, path, body, status, &problem)
	if problem.Code != code {
		c.e.t.Errorf("%s %s: %s, want %s", method, path, problem.Code, code)
	}
}

func (c *browser) start(cleanup gen.Cleanup) {
	c.e.t.Helper()
	c.call(http.MethodPost, "/v1/cleanups/"+cleanup.Id.String()+"/confirm", nil, http.StatusOK, nil)
}

// last is the newest confirmed cleanup.
func (c *browser) last(box gen.Mailbox) gen.Cleanup {
	c.e.t.Helper()
	var list gen.CleanupList
	c.call(http.MethodGet, path(box, "cleanups"), nil, http.StatusOK, &list)
	if len(list.Items) == 0 {
		c.e.t.Fatal("no cleanup")
	}
	return list.Items[0]
}

// ready connects a mailbox, reads it once and scans it.
func ready(t *testing.T, e *env) (*browser, gen.Mailbox) {
	t.Helper()
	c := e.signIn(ada)
	box := c.connectMailbox()
	e.drain()
	c.scan(box)
	return c, box
}

// A scan counts the whole inbox by sender, without the model and without a stored message.
func TestScanOfOldAndNewMail(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	e.old(news, 3, 200, unsubscribeHeader)
	e.old("News@Shop.example.com", 1, 100)
	e.old(alex, 2, 30)
	c := e.signIn(ada)
	box := c.connectMailbox()
	e.deliver("1", "Today", "1")
	e.sync()
	asked, stored := len(e.model.asked()), e.count("SELECT count(*) FROM messages")

	c.scan(box)
	if len(e.model.asked()) != asked || e.count("SELECT count(*) FROM messages") != stored {
		t.Errorf("the scan asked the model or stored a message")
	}
	scans := c.scans(box)
	if scans.Current != nil || scans.Finished == nil || scans.Finished.ReadCount != 7 || scans.Finished.TotalCount != 7 {
		t.Fatalf("scans: %+v %+v", scans.Finished, scans.Current)
	}
	got := c.senders(box)
	counts := map[string][3]any{}
	for address, s := range got {
		counts[address] = [3]any{s.Total, s.Unread, s.Unsubscribable}
	}
	want := map[string][3]any{news: {4, 4, true}, alex: {2, 2, false}, "sender@example.net": {1, 1, false}}
	if diff := cmp.Diff(want, counts); diff != "" {
		t.Error(diff)
	}
	if s := got[news]; !s.Oldest.Before(s.Newest) {
		t.Errorf("oldest %v, newest %v", s.Oldest, s.Newest)
	}
}

// A scan that fails between two batches goes on from its position. A stopped one leaves the
// overview of the one before.
func TestScanContinuesAndStops(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	e.old(news, 450, 30)
	c := e.signIn(ada)
	box := c.connectMailbox()
	e.drain()

	c.call(http.MethodPost, path(box, "scan"), nil, http.StatusAccepted, nil)
	e.mail.DropAtFetch(2)
	e.scanAll()
	if scan := c.scans(box).Current; scan == nil || scan.State != gen.ScanStateRunning || scan.ReadCount != 200 || scan.TotalCount != 450 {
		t.Fatalf("after the drop: %+v", scan)
	}
	// A second click keeps the running scan.
	var again gen.Scan
	c.call(http.MethodPost, path(box, "scan"), nil, http.StatusAccepted, &again)
	if again.ReadCount != 200 {
		t.Errorf("a new scan: %+v", again)
	}
	e.clock.Advance(3 * time.Minute)
	e.scanAll()
	if s := c.senders(box)[news]; s.Total != 450 || e.count("SELECT count(*) FROM scan_mails") != 450 {
		t.Fatalf("after the pause: %d, %d rows", s.Total, e.count("SELECT count(*) FROM scan_mails"))
	}

	e.old(alex, 1, 30)
	c.call(http.MethodPost, path(box, "scan"), nil, http.StatusAccepted, nil)
	e.mail.DropAtFetch(2)
	e.scanAll()
	c.call(http.MethodPost, path(box, "scan/stop"), nil, http.StatusNoContent, nil)
	e.clock.Advance(3 * time.Minute)
	e.scanAll()
	scans := c.scans(box)
	if scans.Current != nil || scans.Finished.ReadCount != 450 || len(c.senders(box)) != 1 {
		t.Errorf("after the stop: %+v %+v", scans.Finished, scans.Current)
	}
	// The next finished scan replaces the one before.
	c.scan(box)
	if n := e.count("SELECT count(*) FROM inbox_scans"); n != 1 || len(c.senders(box)) != 2 {
		t.Errorf("%d scans", n)
	}
}

// A mailbox that cannot be reached is tried three times.
func TestScanOfAnUnreachableServer(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	c := e.signIn(ada)
	box := c.connectMailbox()
	e.drain()
	listener, err := net.Listen("tcp", "127.0.0.1:0") //nolint:noctx // A test.
	if err != nil {
		t.Fatal(err)
	}
	e.dead = listener.Addr().(*net.TCPAddr).Port
	_ = listener.Close()
	if _, err := e.admin.Exec(t.Context(), "UPDATE mailboxes SET port = 143, security = 'starttls'"); err != nil {
		t.Fatal(err)
	}
	c.call(http.MethodPost, path(box, "scan"), nil, http.StatusAccepted, nil)
	for i := range 3 {
		e.scanAll()
		scan := c.scans(box).Current
		if failed := i == 2; scan == nil || (scan.State == gen.ScanStateFailed) != failed {
			t.Fatalf("try %d: %+v", i+1, scan)
		}
		e.clock.Advance(3 * time.Minute)
	}
	if code := c.scans(box).Current.ErrorCode; code == nil || *code != "connect_failed" {
		t.Errorf("code %v", code)
	}
}

// The preview of each action changes nothing. The click does what was shown.
func TestEachAction(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		body                          map[string]any
		target                        string
		inbox, unread, archive, moved int
	}{
		"archive":   {body: map[string]any{"kind": "archive"}, target: mailstub.Archive, inbox: 2, unread: 2, archive: 3},
		"move":      {body: map[string]any{"kind": "move", "target_folder": mailstub.Invoices}, target: mailstub.Invoices, inbox: 2, unread: 2, moved: 3},
		"delete":    {body: map[string]any{"kind": "delete"}, target: mailstub.Trash, inbox: 2, unread: 2},
		"mark read": {body: map[string]any{"kind": "mark_read"}, inbox: 5, unread: 2},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, options{})
			e.old(news, 3, 30)
			e.old(alex, 2, 30)
			c, box := ready(t, e)
			tc.body["sender_id"] = c.senders(box)[news].Id
			preview := c.preview(box, tc.body)
			if preview.State != gen.CleanupStatePreview || preview.TotalCount != 3 || preview.Sample == nil || len(*preview.Sample) != 3 ||
				(*preview.Sample)[0].SenderAddress != news || deref(preview.TargetFolder) != tc.target {
				t.Fatalf("preview: %+v", preview)
			}
			e.cleanAll()
			if e.mail.Count(mailstub.Inbox) != 5 || e.mail.Unseen(mailstub.Inbox) != 5 {
				t.Fatal("the preview changed the mailbox")
			}
			c.start(preview)
			e.cleanAll()
			trash := 0
			if tc.target == mailstub.Trash {
				trash = 3
			}
			got := []int{
				e.mail.Count(mailstub.Inbox), e.mail.Unseen(mailstub.Inbox), e.mail.Count(mailstub.Archive),
				e.mail.Count(mailstub.Invoices), e.mail.Count(mailstub.Trash),
			}
			if diff := cmp.Diff([]int{tc.inbox, tc.unread, tc.archive, tc.moved, trash}, got); diff != "" {
				t.Errorf("inbox, unread, archive, invoices, trash:\n%s", diff)
			}
			if last := c.last(box); last.State != gen.CleanupStateDone || last.ProcessedCount != 3 || last.SkippedCount != 0 {
				t.Errorf("%+v", last)
			}
			// The overview follows without a new scan.
			s, there := c.senders(box)[news]
			if there != (tc.target == "") || (there && s.Unread != 0) {
				t.Errorf("sender: %v %+v", there, s)
			}
			if n := e.count("SELECT count(*) FROM cleanups WHERE cardinality(uids) = 0"); n != 1 {
				t.Error("the UIDs are kept")
			}
			// A second click changes nothing.
			c.start(preview)
			if c.last(box).State != gen.CleanupStateDone {
				t.Error("started again")
			}
		})
	}
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// A sender and a date are combined. The date counts from the start of the day of the person.
func TestOlderThan(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	e.old(news, 2, 100)
	e.old(news, 3, 10)
	e.old(alex, 4, 100)
	c, box := ready(t, e)
	day := e.clock.Now().AddDate(0, 0, -50).Format(time.DateOnly)
	if p := c.preview(box, map[string]any{"kind": "delete", "older_than": day}); p.TotalCount != 6 {
		t.Errorf("by date: %d", p.TotalCount)
	}
	p := c.preview(box, map[string]any{"kind": "delete", "older_than": day, "sender_id": c.senders(box)[news].Id})
	if p.TotalCount != 2 {
		t.Errorf("by both: %d", p.TotalCount)
	}
	if n := e.count("SELECT count(*) FROM cleanups"); n != 1 {
		t.Errorf("%d previews", n)
	}
	c.refused(http.MethodPost, path(box, "cleanups"), map[string]any{"kind": "delete", "older_than": "2001-01-01"}, http.StatusConflict, gen.ProblemCodeScanNeeded)
	for _, body := range []map[string]any{
		{"kind": "delete"},
		{"kind": "expunge", "older_than": day},
		{"kind": "move", "older_than": day},
		{"kind": "move", "older_than": day, "target_folder": "inbox"},
		{"kind": "delete", "older_than": day, "target_folder": "x"},
	} {
		c.refused(http.MethodPost, path(box, "cleanups"), body, http.StatusBadRequest, gen.ProblemCodeInvalidRequest)
	}
}

// Mail that arrives after the preview stays. Mail that left counts as skipped.
func TestChangesBetweenPreviewAndClick(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	uids := e.old(news, 3, 30)
	c, box := ready(t, e)
	preview := c.preview(box, map[string]any{"kind": "delete", "sender_id": c.senders(box)[news].Id})
	e.old(news, 1, 0)
	roots := x509.NewCertPool()
	roots.AppendCertsFromPEM(e.mail.CA)
	other := mailbox.Dialer{PrivateHosts: []string{"127.0.0.1"}, Roots: roots}
	session, err := other.Connect(t.Context(), mailbox.Login{
		Host: "127.0.0.1", Port: e.mail.Port(), Security: mailbox.SecurityTLS, Username: mailUser, Password: secret.String(mailPass),
	})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if _, err := session.SelectInbox(false); err != nil {
		t.Fatal(err)
	}
	if err := session.Move(uids[:1], mailstub.Invoices); err != nil {
		t.Fatal(err)
	}
	c.start(preview)
	e.cleanAll()
	if e.mail.Count(mailstub.Inbox) != 1 || e.mail.Count(mailstub.Trash) != 2 {
		t.Errorf("inbox %d, trash %d", e.mail.Count(mailstub.Inbox), e.mail.Count(mailstub.Trash))
	}
	if last := c.last(box); last.State != gen.CleanupStateDone || last.ProcessedCount != 3 || last.SkippedCount != 1 {
		t.Errorf("%+v", last)
	}
}

// A connection that drops in the second batch ends the turn. After a pause the cleanup goes on.
// A stopped one leaves the rest where it is.
func TestCleanupContinuesAndStops(t *testing.T) {
	t.Parallel()
	for name, stop := range map[string]bool{"continued": false, "stopped": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, options{})
			e.old(news, 250, 30)
			c, box := ready(t, e)
			preview := c.preview(box, map[string]any{"kind": "delete", "sender_id": c.senders(box)[news].Id})
			c.start(preview)
			e.mail.DropAtMove(2)
			e.cleanAll()
			if last := c.last(box); last.State != gen.CleanupStateRunning || last.ProcessedCount != 100 {
				t.Fatalf("after the drop: %+v", last)
			}
			want, inbox := gen.CleanupStateDone, 0
			if stop {
				var stopped gen.Cleanup
				c.call(http.MethodPost, "/v1/cleanups/"+preview.Id.String()+"/stop", nil, http.StatusOK, &stopped)
				want, inbox = gen.CleanupStateStopped, 150
			}
			e.clock.Advance(3 * time.Minute)
			e.cleanAll()
			if e.mail.Count(mailstub.Inbox) != inbox || e.mail.Count(mailstub.Trash) != 250-inbox {
				t.Errorf("inbox %d, trash %d", e.mail.Count(mailstub.Inbox), e.mail.Count(mailstub.Trash))
			}
			if last := c.last(box); last.State != want || last.SkippedCount != 0 {
				t.Errorf("%+v", last)
			}
		})
	}
}

// New numbers of the inbox end a cleanup before anything is changed.
func TestResetInboxBetweenPreviewAndRun(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	e.old(news, 3, 30)
	c, box := ready(t, e)
	preview := c.preview(box, map[string]any{"kind": "delete", "sender_id": c.senders(box)[news].Id})
	c.start(preview)
	if err := e.mail.ResetInbox(); err != nil {
		t.Fatal(err)
	}
	e.old(alex, 3, 30)
	e.cleanAll()
	if e.mail.Count(mailstub.Inbox) != 3 || e.mail.Count(mailstub.Trash) != 0 {
		t.Error("something moved")
	}
	if last := c.last(box); last.State != gen.CleanupStateFailed || deref(last.ErrorCode) != "scan_needed" {
		t.Errorf("%+v", last)
	}
	c.refused(http.MethodPost, path(box, "cleanups"), map[string]any{"kind": "delete", "sender_id": c.senders(box)[news].Id},
		http.StatusConflict, gen.ProblemCodeScanNeeded)
}

func TestServersThatCannotDelete(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		mail mailstub.Options
		code gen.ProblemCode
	}{
		"no trash": {mailstub.Options{NoTrash: true}, gen.ProblemCodeTrashUnknown},
		"no move":  {mailstub.Options{NoMove: true}, gen.ProblemCodeMoveNotSupported},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, options{mail: tc.mail})
			e.old(news, 2, 30)
			c, box := ready(t, e)
			id := c.senders(box)[news].Id
			c.refused(http.MethodPost, path(box, "cleanups"), map[string]any{"kind": "delete", "sender_id": id}, http.StatusConflict, tc.code)
			c.start(c.preview(box, map[string]any{"kind": "mark_read", "sender_id": id}))
			e.cleanAll()
			if e.mail.Count(mailstub.Inbox) != 2 || e.mail.Unseen(mailstub.Inbox) != 0 {
				t.Errorf("inbox %d, unread %d", e.mail.Count(mailstub.Inbox), e.mail.Unseen(mailstub.Inbox))
			}
		})
	}
}

// The addresses are read when asked for. No table and no log keeps them.
func TestUnsubscribe(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	e.old(news, 2, 30, unsubscribeHeader)
	e.old(alex, 1, 30)
	c, box := ready(t, e)
	senders := c.senders(box)
	var out gen.Unsubscribe
	c.call(http.MethodGet, "/v1/senders/"+senders[news].Id.String()+"/unsubscribe", nil, http.StatusOK, &out)
	if deref(out.WebUrl) != "https://shop.example.com/u?r="+token || deref(out.MailUrl) != "mailto:leave@shop.example.com" {
		t.Errorf("%q %q", deref(out.WebUrl), deref(out.MailUrl))
	}
	c.refused(http.MethodGet, "/v1/senders/"+senders[alex].Id.String()+"/unsubscribe", nil, http.StatusNotFound, gen.ProblemCodeNotFound)
	c.start(c.preview(box, map[string]any{"kind": "archive", "sender_id": senders[news].Id}))
	e.cleanAll()

	for _, table := range []string{"inbox_scans", "scan_mails", "cleanups", "messages", "mailboxes"} {
		if n := e.count("SELECT count(*) FROM " + table + " t WHERE t::text LIKE '%" + token + "%' OR t::text LIKE '%Private subject%'"); n != 0 {
			t.Errorf("%s holds the address to unsubscribe or a subject", table)
		}
	}
	for _, secret := range []string{token, news, "shop.example.com", "Private subject"} {
		if strings.Contains(e.logs.String(), secret) {
			t.Errorf("the log holds %q", secret)
		}
	}
}

func TestCleanupOfAnotherPerson(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	e.old(news, 2, 30, unsubscribeHeader)
	c, box := ready(t, e)
	id := c.senders(box)[news].Id
	preview := c.preview(box, map[string]any{"kind": "delete", "sender_id": id})
	other := e.signIn(grace)
	for _, request := range []struct {
		method, path string
		body         any
	}{
		{http.MethodGet, path(box, "scan"), nil},
		{http.MethodPost, path(box, "scan"), nil},
		{http.MethodPost, path(box, "scan/stop"), nil},
		{http.MethodGet, path(box, "senders"), nil},
		{http.MethodGet, path(box, "cleanups"), nil},
		{http.MethodPost, path(box, "cleanups"), map[string]any{"kind": "delete", "sender_id": id}},
		{http.MethodPost, "/v1/cleanups/" + preview.Id.String() + "/confirm", nil},
		{http.MethodPost, "/v1/cleanups/" + preview.Id.String() + "/stop", nil},
		{http.MethodGet, "/v1/senders/" + id.String() + "/unsubscribe", nil},
	} {
		other.refused(request.method, request.path, request.body, http.StatusNotFound, gen.ProblemCodeNotFound)
	}
	// Also a sender of another person in a preview of an own mailbox.
	own := other.connectMailbox()
	other.scan(own)
	other.refused(http.MethodPost, path(own, "cleanups"), map[string]any{"kind": "delete", "sender_id": id},
		http.StatusNotFound, gen.ProblemCodeNotFound)
}

func TestOldScansAndCleanupsAreDeleted(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	e.old(news, 2, 30)
	c, box := ready(t, e)
	id := c.senders(box)[news].Id
	c.start(c.preview(box, map[string]any{"kind": "mark_read", "sender_id": id}))
	e.cleanAll()
	c.preview(box, map[string]any{"kind": "delete", "sender_id": id})
	deleteOld := func(after time.Duration, want [3]int) {
		t.Helper()
		e.clock.Advance(after)
		if err := e.worker.DeleteOld(t.Context()); err != nil {
			t.Fatal(err)
		}
		got := [3]int{e.count("SELECT count(*) FROM inbox_scans"), e.count("SELECT count(*) FROM scan_mails"), e.count("SELECT count(*) FROM cleanups")}
		if got != want {
			t.Errorf("scans, mails, cleanups: %v, want %v", got, want)
		}
	}
	deleteOld(23*time.Hour, [3]int{1, 2, 2})
	deleteOld(2*time.Hour, [3]int{1, 2, 1})
	deleteOld(90*24*time.Hour, [3]int{0, 0, 0})
}
