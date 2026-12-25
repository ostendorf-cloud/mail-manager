// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"bufio"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ostendorf-cloud/mail-manager/internal/mailstub"
)

// serveDead sends the mailboxes on port 143 to a server that handles each connection with serve. It
// counts the connections.
func (e *env) serveDead(serve func(net.Conn)) *atomic.Int64 {
	e.t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0") //nolint:noctx // A test.
	if err != nil {
		e.t.Fatal(err)
	}
	e.t.Cleanup(func() { _ = listener.Close() })
	connections := &atomic.Int64{}
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			connections.Add(1)
			serve(conn)
			_ = conn.Close()
		}
	}()
	e.dead = listener.Addr().(*net.TCPAddr).Port
	return connections
}

// move sends the mailbox of a person to the dead server or back to the stub.
func (e *env) move(email string, dead bool) {
	e.t.Helper()
	port, security := 993, "tls"
	if dead {
		port, security = 143, "starttls"
	}
	if _, err := e.admin.Exec(e.t.Context(), `UPDATE mailboxes SET port = $2, security = $3
		WHERE user_id = (SELECT id FROM users WHERE email = $1)`, email, port, security); err != nil {
		e.t.Fatal(err)
	}
}

// next carries out the next turn of the action loop.
func (e *env) next() {
	e.t.Helper()
	if _, err := e.worker.ActNext(e.t.Context()); err != nil {
		e.t.Fatal(err)
	}
}

func (c *browser) markRead(subject string) {
	c.e.t.Helper()
	c.call(http.MethodPost, "/v1/messages/"+c.messages()[subject].Id.String()+"/actions",
		map[string]any{"kind": "mark_read"}, http.StatusCreated, nil)
}

// done counts the actions of a person that were carried out.
func (e *env) done(email string) int {
	e.t.Helper()
	return e.count(`SELECT count(*) FROM actions a JOIN users u ON u.id = a.user_id
		WHERE u.email = $1 AND a.state = 'done'`, email)
}

// However many mailboxes cannot be reached, each is tried once before the click of another person,
// and afterwards that click goes first. The failed ones take turns, so one that answers again is
// not held up by those that stay down.
func TestManyUnreachableMailboxes(t *testing.T) {
	t.Parallel()
	people := []string{"1@example.com", "2@example.com", "3@example.com", "4@example.com", "5@example.com"}
	e := newEnv(t, options{allowed: append([]string{grace}, people...)})
	for _, id := range []string{"1", "2", "3", "4", "5"} {
		e.deliver(id, "Mail "+id, id)
	}
	var broken []*browser
	for _, email := range people {
		c := e.signIn(email)
		c.connectMailbox()
		e.drain()
		broken = append(broken, c)
	}
	other := e.signIn(grace)
	other.connectMailbox()
	e.drain()

	// Each attempt takes as long as the timeout of a silent server.
	connections := e.serveDead(func(net.Conn) { e.clock.Advance(30 * time.Second) })
	for i, c := range broken {
		e.move(people[i], true)
		c.confirmAll()
	}
	e.clock.Advance(time.Second)
	other.markRead("Mail 1")
	for range len(people) + 1 {
		e.next()
	}
	if n := e.done(grace); n != 1 || connections.Load() != int64(len(people)) {
		t.Fatalf("done %d after %d connections", n, connections.Load())
	}

	// All pauses are over, and the failed mailboxes have the older clicks.
	e.clock.Advance(3 * time.Minute)
	other.markRead("Mail 2")
	e.next()
	if n := e.done(grace); n != 2 || connections.Load() != int64(len(people)) {
		t.Fatalf("done %d after %d connections", n, connections.Load())
	}

	// The last one answers again. It failed last and has the newest clicks.
	e.move(people[4], false)
	for range len(people) {
		e.next()
	}
	if n := e.done(people[4]); n != 5 {
		t.Errorf("done %d of the mailbox that answers again", n)
	}
}

// A server that fails TLS or refuses the inbox is tried once, not once for each action.
func TestRefusingServerIsTriedOnce(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	c := e.signIn(ada)
	for _, id := range []string{"1", "2", "3"} {
		e.deliver(id, "Mail "+id, id)
	}
	c.connectMailbox()
	e.drain()
	// It greets and refuses STARTTLS.
	connections := e.serveDead(func(conn net.Conn) {
		_, _ = fmt.Fprint(conn, "* OK ready\r\n")
		lines := bufio.NewReader(conn)
		for {
			line, err := lines.ReadString('\n')
			if err != nil {
				return
			}
			tag, _, _ := strings.Cut(line, " ")
			_, _ = fmt.Fprintf(conn, "%s NO refused\r\n", tag)
		}
	})
	e.move(ada, true)
	c.confirmAll()
	e.act()
	if n := connections.Load(); n != 1 {
		t.Errorf("%d connections", n)
	}
	if n := e.count("SELECT count(*) FROM actions WHERE state = 'confirmed'"); n != 3 {
		t.Errorf("%d still confirmed", n)
	}
	for range 2 {
		e.clock.Advance(3 * time.Minute)
		e.act()
	}
	if n := e.count("SELECT count(*) FROM actions WHERE state = 'failed' AND error_code = 'tls_failed'"); n != 1 {
		t.Errorf("failed %d", n)
	}
}

// A new password ends the pause of the actions.
func TestNewPasswordEndsThePause(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	c := e.signIn(ada)
	e.deliver("1", "One", "1")
	box := c.connectMailbox()
	e.drain()
	e.serveDead(func(net.Conn) {})
	e.move(ada, true)
	c.confirmAll()
	e.act()

	e.move(ada, false)
	c.call(http.MethodPatch, "/v1/mailboxes/"+box.Id.String(), map[string]any{"password": mailPass}, http.StatusOK, nil)
	e.act()
	if e.mail.Count(mailstub.Archive) != 1 {
		t.Error("the action still waits")
	}
}

// An action that fails for an internal reason gives an error, which the loop logs.
func TestInternalErrorOfAnAction(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	c := e.signIn(ada)
	e.deliver("1", "One", "1")
	c.connectMailbox()
	e.drain()
	c.confirmAll()
	if _, err := e.admin.Exec(t.Context(), "UPDATE mailboxes SET key_id = 'unknown'"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.worker.ActNext(t.Context()); err == nil || !strings.Contains(err.Error(), "carry out action") {
		t.Errorf("error: %v", err)
	}
	if n := e.count("SELECT count(*) FROM actions WHERE state = 'failed' AND error_code = 'internal'"); n != 1 {
		t.Errorf("failed %d", n)
	}
}
