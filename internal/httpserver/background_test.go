// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/ostendorf-cloud/mail-manager/internal/mailstub"
)

// act runs the action loop until it has nothing left to do.
func (e *env) act() {
	e.t.Helper()
	for range 100 {
		busy, err := e.worker.ActNext(e.t.Context())
		if err != nil {
			e.t.Fatal(err)
		}
		if !busy {
			return
		}
	}
	e.t.Fatal("the work does not end")
}

// confirmAll confirms every open proposal of the person.
func (c *browser) confirmAll() {
	c.e.t.Helper()
	var ids []uuid.UUID
	for _, m := range c.messages() {
		ids = append(ids, m.Action.Id)
	}
	c.confirm(ids...)
}

// A server that cannot be reached is tried once, uses one attempt of one action and does not hold
// up the actions of another person.
func TestUnreachableServerDoesNotHoldUpOthers(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	slow, other := e.signIn(ada), e.signIn(grace)
	for _, id := range []string{"1", "2", "3", "4", "5"} {
		e.deliver(id, "Mail "+id, id)
	}
	slow.connectMailbox()
	e.drain()
	other.connectMailbox()
	e.drain()

	listener, err := net.Listen("tcp", "127.0.0.1:0") //nolint:noctx // A test.
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	var connections atomic.Int64
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			connections.Add(1)
			_ = conn.Close()
		}
	}()
	e.dead = listener.Addr().(*net.TCPAddr).Port
	if _, err := e.admin.Exec(t.Context(), `UPDATE mailboxes SET port = 143, security = 'starttls'
		WHERE user_id = (SELECT id FROM users WHERE email = $1)`, ada); err != nil {
		t.Fatal(err)
	}

	slow.confirmAll()
	// Both people share the mails of the stub, so this one changes nothing for the first.
	other.call(http.MethodPost, "/v1/messages/"+other.messages()["Mail 1"].Id.String()+"/actions",
		map[string]any{"kind": "mark_read"}, http.StatusCreated, nil)
	e.act()

	attempts := func() int { return e.count("SELECT sum(attempts) FROM actions WHERE state = 'confirmed'") }
	if n := connections.Load(); n != 1 {
		t.Errorf("%d connections", n)
	}
	if n := e.count("SELECT count(*) FROM actions WHERE state = 'done'"); n != 1 || attempts() != 1 {
		t.Errorf("done %d, attempts %d", n, attempts())
	}

	// The first action is given up after three tries. The others keep theirs.
	for range 2 {
		e.clock.Advance(3 * time.Minute)
		e.act()
	}
	if n := e.count("SELECT count(*) FROM actions WHERE state = 'failed' AND error_code = 'connect_failed'"); n != 1 || attempts() != 0 {
		t.Errorf("failed %d, attempts %d, connections %d", n, attempts(), connections.Load())
	}

	if _, err := e.admin.Exec(t.Context(), "UPDATE mailboxes SET port = 993, security = 'tls'"); err != nil {
		t.Fatal(err)
	}
	e.clock.Advance(3 * time.Minute)
	e.act()
	if n := e.count("SELECT count(*) FROM actions WHERE state = 'done'"); n != 5 {
		t.Errorf("done %d", n)
	}
}

// A connection that drops in the middle of a group ends the work on that mailbox.
func TestDroppedConnectionKeepsTheAttempts(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	c := e.signIn(ada)
	for _, id := range []string{"1", "2", "3", "4", "5"} {
		e.deliver(id, "Mail "+id, id)
	}
	c.connectMailbox()
	e.drain()
	c.confirmAll()
	e.mail.DropAtMove(3)
	e.act()

	if done, tried := e.count("SELECT count(*) FROM actions WHERE state = 'done'"),
		e.count("SELECT sum(attempts) FROM actions WHERE state = 'confirmed'"); done != 2 || tried != 1 {
		t.Fatalf("done %d, attempts of the open ones %d", done, tried)
	}
	e.clock.Advance(3 * time.Minute)
	e.act()
	if done := e.count("SELECT count(*) FROM actions WHERE state = 'done'"); done != 5 {
		t.Errorf("done %d", done)
	}
}

// A run that stored mails and failed before it saved the position can be repeated.
func TestSyncRepeatedAfterAFailure(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	c := e.signIn(ada)
	// Two copies of one mail.
	e.deliver("1", "One", "1")
	e.deliver("1", "One", "1")
	c.connectMailbox()
	e.drain()
	// Both leave the inbox.
	var ids []uuid.UUID
	rows, err := e.admin.Query(t.Context(), "SELECT id FROM actions")
	if err != nil {
		t.Fatal(err)
	}
	if ids, err = pgx.CollectRows(rows, pgx.RowTo[uuid.UUID]); err != nil || len(ids) != 2 {
		t.Fatal(ids, err)
	}
	c.confirm(ids...)
	e.drain()

	// One comes back. The mail is stored, but the position is as before.
	e.deliver("1", "One", "1")
	before := e.count("SELECT last_uid FROM mailboxes")
	e.sync()
	if _, err := e.admin.Exec(t.Context(), "UPDATE mailboxes SET last_uid = $1", before); err != nil {
		t.Fatal(err)
	}
	e.sync()
	if n := e.count("SELECT count(*) FROM mailboxes WHERE error_code IS NULL"); n != 1 {
		t.Errorf("the mailbox stays on an error: %s", e.logs)
	}
	if n := e.count("SELECT count(*) FROM messages WHERE in_inbox"); n != 1 {
		t.Errorf("%d in the inbox", n)
	}
}

// An error of the database is not reported as one of the mail server.
func TestDatabaseErrorOfASync(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	c := e.signIn(ada)
	e.deliver("1", "One", "1")
	c.connectMailbox()
	if _, err := e.admin.Exec(t.Context(), "ALTER TABLE messages ADD CONSTRAINT refuse_all CHECK (false)"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.worker.SyncNext(t.Context()); err == nil || !strings.Contains(err.Error(), "refuse_all") {
		t.Errorf("error: %v", err)
	}
	if n := e.count("SELECT count(*) FROM mailboxes WHERE error_code = 'internal' AND state = 'active'"); n != 1 {
		t.Error("the error of the mailbox is not internal")
	}
}

// A sign-in that is refused does not mark a password that was stored meanwhile.
func TestNewPasswordDuringARefusedSignIn(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	c := e.signIn(ada)
	box := c.connectMailbox()
	e.drain()

	e.mail.SetPassword("new-password")
	e.mail.OnLogin(func() {
		w := c.request(http.MethodPatch, "/v1/mailboxes/"+box.Id.String(), map[string]any{"password": "new-password"})
		if w.Code != http.StatusOK {
			t.Errorf("new password: %d %s", w.Code, w.Body)
		}
	})
	e.sync()
	if n := e.count("SELECT count(*) FROM mailboxes WHERE state = 'active' AND error_code IS NULL"); n != 1 {
		t.Error("the new password is marked as refused")
	}
}

// The UID and the UIDVALIDITY of the action are right, but the mail behind them is another one.
func TestActionOnAnotherMailUnderTheSameUID(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	c := e.signIn(ada)
	e.deliver("1", "One", "1")
	c.connectMailbox()
	e.drain()
	c.confirm(c.messages()["One"].Action.Id)
	// The stored hash is that of another mail than the UID holds.
	if _, err := e.admin.Exec(t.Context(), `UPDATE messages SET message_id_hash = '\x00'`); err != nil {
		t.Fatal(err)
	}
	e.act()
	if e.mail.Count(mailstub.Inbox) != 1 || e.mail.Count(mailstub.Archive) != 0 {
		t.Error("another mail was moved")
	}
	if n := e.count("SELECT count(*) FROM actions WHERE state = 'obsolete'"); n != 1 {
		t.Errorf("obsolete: %d", n)
	}
}

// Unusable answers to automatic mail count towards its half of the daily limit.
func TestUnusableAnswersCountForAutomaticMail(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{daily: 4})
	c := e.signIn(ada)
	for _, id := range []string{"1", "2", "3"} {
		e.deliver(id, "Report "+id, id, "Auto-Submitted: auto-generated")
	}
	e.model.set(false, "no answer")
	c.connectMailbox()
	if _, err := e.worker.SyncNext(t.Context()); err != nil {
		t.Fatal(err)
	}
	if n := len(e.model.asked()); n != 2 {
		t.Errorf("asked %d times", n)
	}
}

// A stranger's mail with headers beyond the limit of a command does not stop the mailbox.
func TestHeadersTooLargeDoNotStopTheMailbox(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	c := e.signIn(ada)
	e.deliver("1", strings.Repeat("a ", 17<<20), "1")
	e.deliver("2", "Normal", "2")
	c.connectMailbox()
	e.drain()

	messages := c.messages()
	if len(messages) != 2 || messages["Normal"].SenderAddress == "" {
		t.Errorf("%d messages: %s", len(messages), e.logs)
	}
	if day := c.day(); day.Counts.NotSummarized != 1 {
		t.Errorf("%+v", day.Counts)
	}
	if n := e.count("SELECT count(*) FROM mailboxes WHERE error_code IS NULL AND last_uid = 2"); n != 1 {
		t.Errorf("the position is not saved: %s", e.logs)
	}
}
