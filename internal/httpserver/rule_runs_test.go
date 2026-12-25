// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/ostendorf-cloud/mail-manager/internal/api/gen"
	"github.com/ostendorf-cloud/mail-manager/internal/mailstub"
)

func (c *browser) startRun(rule, box uuid.UUID) gen.RuleRun {
	c.e.t.Helper()
	var out gen.RuleRun
	c.call(http.MethodPost, "/v1/rules/"+rule.String()+"/runs", map[string]any{"mailbox_id": box}, http.StatusCreated, &out)
	return out
}

func (c *browser) runs() []gen.RuleRun {
	c.e.t.Helper()
	var out gen.RuleRunList
	c.call(http.MethodGet, "/v1/rule-runs", nil, http.StatusOK, &out)
	return out.Items
}

func (c *browser) runCall(id uuid.UUID, operation string, status int) gen.RuleRun {
	c.e.t.Helper()
	var out gen.RuleRun
	var into any
	if status == http.StatusOK {
		into = &out
	}
	c.call(http.MethodPost, "/v1/rule-runs/"+id.String()+"/"+operation, nil, status, into)
	return out
}

// ancient puts n mails of GitHub into the inbox that arrived long before the first look.
func (e *env) ancient(n int) {
	e.t.Helper()
	e.clock.Advance(-30 * 24 * time.Hour)
	e.pulls("acme", 0, n)
	e.clock.Advance(30 * 24 * time.Hour)
}

func TestApplyARuleToTheInbox(t *testing.T) {
	t.Parallel()
	// Older than the first look, so only the server knows these mails.
	a := newAutomated(t, options{}, func(e *env) { e.ancient(250) })
	e, c := a.e, a.c
	first := c.rule(map[string]any{"subject": "Pull 249", "action": "keep"})
	rule := a.moveRule("acme", map[string]any{"also_mark_read": true})
	e.sync()

	run := c.startRun(rule.Id, a.box.Id)
	if run.State != gen.RuleRunStateCounting {
		t.Fatalf("run: %+v", run)
	}
	e.drain()
	run = c.runs()[0]
	// The mail an earlier rule decides does not count.
	if run.State != gen.RuleRunStatePreview || run.TotalCount != 249 || run.ReadCount != 250 || run.InboxCount != 250 {
		t.Fatalf("counted: %+v (%s)", run, first.Id)
	}
	var sample gen.RuleRunSample
	c.call(http.MethodGet, "/v1/rule-runs/"+run.Id.String()+"/sample", nil, http.StatusOK, &sample)
	if len(sample.Items) != 10 {
		t.Errorf("sample: %d", len(sample.Items))
	}
	// Nothing happens before the click.
	e.sync()
	e.mails(map[string]int{mailstub.Inbox: 250, folderGitHub: 0})

	// The connection ends in the second batch, and the run goes on later.
	e.mail.DropAtMove(2)
	c.runCall(run.Id, "confirm", http.StatusOK)
	e.drain()
	e.clock.Advance(5 * time.Minute)
	e.drain()
	run = c.runs()[0]
	if run.State != gen.RuleRunStateDone || run.ProcessedCount != 249 || run.SkippedCount != 0 {
		t.Fatalf("run: %+v", run)
	}
	e.mails(map[string]int{mailstub.Inbox: 1, folderGitHub: 249})
	if n := e.mail.Unseen(folderGitHub); n != 0 {
		t.Errorf("%d unread", n)
	}

	c.runCall(run.Id, "undo", http.StatusOK)
	e.drain()
	e.sync()
	run = c.runs()[0]
	if run.UndoState == nil || *run.UndoState != gen.RuleRunUndoStateDone || run.UndoneCount != 249 || run.LostCount != 0 {
		t.Fatalf("undone: %+v", run)
	}
	e.mails(map[string]int{mailstub.Inbox: 250, folderGitHub: 0})
	if n := e.mail.Unseen(mailstub.Inbox); n != 250 {
		t.Errorf("%d unread", n)
	}
	// What the undo put back is neither stored, nor asked about, nor moved again.
	if n := e.count("SELECT count(*) FROM messages"); n != 0 {
		t.Errorf("%d stored", n)
	}
	if asked := len(e.model.asked()); asked != 0 {
		t.Errorf("the model is asked %d times", asked)
	}
}

// Stored mail keeps one entry through a run and its undo, also with the rule switched on.
func TestUndoOfARunWithStoredMail(t *testing.T) {
	t.Parallel()
	a := newAutomated(t, options{})
	e, c := a.e, a.c
	rule := c.rule(map[string]any{"github_owner": "acme", "category": "automated", "action": "mark_read", "mailbox_id": a.box.Id})
	e.pulls("acme", 0, 3)
	e.sync()
	run := c.startRun(rule.Id, a.box.Id)
	e.drain()
	c.runCall(run.Id, "confirm", http.StatusOK)
	e.drain()
	if n := e.mail.Unseen(mailstub.Inbox); n != 0 {
		t.Fatalf("%d unread", n)
	}
	if m := c.messages()["Pull 0"]; !m.Seen {
		t.Errorf("message: %+v", m)
	}
	// Nothing is unread, so nothing counts.
	again := c.startRun(rule.Id, a.box.Id)
	e.drain()
	if got := c.runs()[0]; got.Id != again.Id || got.State != gen.RuleRunStateDone || got.TotalCount != 0 {
		t.Errorf("nothing to do: %+v", got)
	}
	c.switchOn(rule.Id)
	c.runCall(run.Id, "undo", http.StatusOK)
	e.sync()
	e.sync()
	if n := e.mail.Unseen(mailstub.Inbox); n != 3 {
		t.Errorf("%d unread", n)
	}
	if n := e.count("SELECT count(*) FROM messages"); n != 3 {
		t.Errorf("%d stored", n)
	}
}

// A mail that the rule did not mark as read stays read when the person read it in the folder.
func TestUndoKeepsWhatThePersonRead(t *testing.T) {
	t.Parallel()
	a := newAutomated(t, options{})
	e, c := a.e, a.c
	c.switchOn(a.moveRule("acme").Id)
	e.pulls("acme", 0, 1)
	e.sync()
	session := e.session()
	if _, err := session.SelectFolder(folderGitHub, false); err != nil {
		t.Fatal(err)
	}
	if err := session.MarkRead([]uint32{1}); err != nil {
		t.Fatal(err)
	}
	c.undo(gen.ResultResultUndoRequested, c.messages()["Pull 0"].Action.Id)
	e.drain()
	e.mails(map[string]int{mailstub.Inbox: 1, folderGitHub: 0})
	if n := e.mail.Unseen(mailstub.Inbox); n != 0 {
		t.Errorf("%d unread", n)
	}
}

func TestStopARun(t *testing.T) {
	t.Parallel()
	a := newAutomated(t, options{})
	e, c := a.e, a.c
	rule := a.moveRule("acme")
	e.ancient(150)
	run := c.startRun(rule.Id, a.box.Id)
	// A count that is stopped is gone.
	if got := c.runCall(run.Id, "stop", http.StatusOK); got.State != gen.RuleRunStateStopped || len(c.runs()) != 0 {
		t.Fatalf("stopped count: %+v", got)
	}
	run = c.startRun(rule.Id, a.box.Id)
	e.drain()
	// A change of the rules deletes what waits for its click.
	a.moveRule("other")
	if len(c.runs()) != 0 {
		t.Fatal("the count stays")
	}
	run = c.startRun(rule.Id, a.box.Id)
	e.drain()
	c.runCall(run.Id, "confirm", http.StatusOK)
	// One run of a mailbox works at a time.
	c.call(http.MethodPost, "/v1/rules/"+rule.Id.String()+"/runs", map[string]any{"mailbox_id": a.box.Id}, http.StatusConflict, nil)
	if got := c.runCall(run.Id, "stop", http.StatusOK); got.State != gen.RuleRunStateStopped {
		t.Fatalf("stopped: %+v", got)
	}
	e.drain()
	e.mails(map[string]int{mailstub.Inbox: 150, folderGitHub: 0})
	// A run that stopped can be undone, with nothing to put back.
	c.runCall(run.Id, "undo", http.StatusOK)
	e.drain()
	if got := c.runs()[0]; got.UndoState == nil || *got.UndoState != gen.RuleRunUndoStateDone || got.LostCount != 0 {
		t.Errorf("undone: %+v", got)
	}
}

// A mail that left the folder is shown as a number, and a failed undo can be tried again.
func TestUndoOfARunThatFailsAndLoses(t *testing.T) {
	t.Parallel()
	a := newAutomated(t, options{})
	e, c := a.e, a.c
	rule := a.moveRule("acme")
	e.ancient(3)
	run := c.startRun(rule.Id, a.box.Id)
	e.drain()
	c.runCall(run.Id, "confirm", http.StatusOK)
	e.drain()
	session := e.session()
	if _, err := session.SelectFolder(folderGitHub, false); err != nil {
		t.Fatal(err)
	}
	if err := session.Move([]uint32{1}, mailstub.Invoices); err != nil {
		t.Fatal(err)
	}
	c.runCall(run.Id, "undo", http.StatusOK)
	for range 3 {
		e.mail.DropAtMove(1)
		e.drain()
		e.clock.Advance(5 * time.Minute)
	}
	if got := c.runs()[0]; got.UndoState == nil || *got.UndoState != gen.RuleRunUndoStateFailed || *got.ErrorCode != "connect_failed" {
		t.Fatalf("failed: %+v", got)
	}
	c.runCall(run.Id, "undo", http.StatusOK)
	e.drain()
	if got := c.runs()[0]; *got.UndoState != gen.RuleRunUndoStateDone || got.UndoneCount != 2 || got.LostCount != 1 {
		t.Errorf("undone: %+v", got)
	}
	e.mails(map[string]int{mailstub.Inbox: 2, folderGitHub: 0, mailstub.Invoices: 1})
}

// A run that ends in its first batch has counted nothing as done, and can still have changed mail.
func TestARunThatEndsInItsFirstBatch(t *testing.T) {
	t.Parallel()
	a := newAutomated(t, options{})
	e, c := a.e, a.c
	rule := a.moveRule("acme", map[string]any{"also_mark_read": true})
	e.ancient(5)
	run := c.startRun(rule.Id, a.box.Id)
	e.drain()
	if got := c.runs()[0]; got.UndoableCount != 0 {
		t.Fatalf("counted: %+v", got)
	}
	e.mail.DropAtMove(1)
	c.runCall(run.Id, "confirm", http.StatusOK)
	e.run(e.worker.RunNext)
	c.runCall(run.Id, "stop", http.StatusOK)
	run = c.runs()[0]
	if run.ProcessedCount != 0 || run.UndoableCount != 5 || e.mail.Unseen(mailstub.Inbox) != 0 {
		t.Fatalf("stopped: %+v, %d unread", run, e.mail.Unseen(mailstub.Inbox))
	}
	c.runCall(run.Id, "undo", http.StatusOK)
	e.drain()
	run = c.runs()[0]
	if run.UndoableCount != 0 || run.UndoneCount != 5 || e.mail.Unseen(mailstub.Inbox) != 5 {
		t.Errorf("undone: %+v, %d unread", run, e.mail.Unseen(mailstub.Inbox))
	}
}

func TestARunIntoTrashOrJunk(t *testing.T) {
	t.Parallel()
	a := newAutomated(t, options{})
	e, c := a.e, a.c
	rule := a.moveRule("acme")
	keep := c.rule(map[string]any{"subject": "keep"})
	c.call(http.MethodPost, "/v1/rules/"+keep.Id.String()+"/runs", map[string]any{"mailbox_id": a.box.Id}, http.StatusBadRequest, nil)
	e.ancient(1)
	run := c.startRun(rule.Id, a.box.Id)
	e.drain()
	e.mail.MarkJunk(folderGitHub)
	c.runCall(run.Id, "confirm", http.StatusOK)
	e.drain()
	if got := c.runs()[0]; got.State != gen.RuleRunStateFailed || *got.ErrorCode != "folder_not_allowed" {
		t.Errorf("run: %+v", got)
	}
	e.mails(map[string]int{mailstub.Inbox: 1, folderGitHub: 0})
	c.call(http.MethodPost, "/v1/rules/"+rule.Id.String()+"/runs", map[string]any{"mailbox_id": a.box.Id}, http.StatusConflict, nil)
}

func TestAnotherPersonAndTheLogs(t *testing.T) {
	t.Parallel()
	a := newAutomated(t, options{})
	e, c := a.e, a.c
	// The other person signs in before the clock moves past what an ID token allows.
	other := e.signIn(grace)
	rule := a.moveRule("acme")
	c.switchOn(rule.Id)
	e.ancient(1)
	e.pulls("acme", 1, 1)
	e.sync()
	run := c.startRun(rule.Id, a.box.Id)
	e.drain()

	id := "/v1/rules/" + rule.Id.String()
	other.call(http.MethodGet, id+"/preview", nil, http.StatusNotFound, nil)
	for _, operation := range []string{"/switch-on", "/switch-off", "/continue"} {
		other.call(http.MethodPost, id+operation, nil, http.StatusNotFound, nil)
	}
	other.call(http.MethodPost, id+"/runs", map[string]any{"mailbox_id": a.box.Id}, http.StatusNotFound, nil)
	other.call(http.MethodGet, "/v1/rule-runs/"+run.Id.String()+"/sample", nil, http.StatusNotFound, nil)
	for _, operation := range []string{"confirm", "stop", "undo"} {
		other.runCall(run.Id, operation, http.StatusNotFound)
	}
	other.undo(gen.ResultResultNotFound, c.messages()["Pull 1"].Action.Id)
	if diff := cmp.Diff([]gen.RuleRun{}, other.runs()); diff != "" {
		t.Error(diff)
	}
	logs := e.logs.String()
	for _, secret := range []string{folderGitHub, "Pull ", "notifications@github.com"} {
		if strings.Contains(logs, secret) {
			t.Errorf("the logs hold %q", secret)
		}
	}
}
