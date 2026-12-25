// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/ostendorf-cloud/mail-manager/internal/api/gen"
	"github.com/ostendorf-cloud/mail-manager/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/mail-manager/internal/mailstub"
)

const folderGitHub = "GitHub"

// automated is a person with a connected mailbox and a folder for GitHub mail.
type automated struct {
	e   *env
	c   *browser
	box gen.Mailbox
}

func newAutomated(t *testing.T, o options, before ...func(*env)) automated {
	t.Helper()
	e := newEnv(t, o)
	if err := e.mail.CreateFolder(folderGitHub); err != nil {
		t.Fatal(err)
	}
	for _, f := range before {
		f(e)
	}
	c := e.signIn(ada)
	box := c.connectMailbox()
	e.drain()
	return automated{e, c, box}
}

// moveRule files the mail of the owner into the folder for GitHub.
func (a automated) moveRule(owner string, more ...map[string]any) gen.Rule {
	a.e.t.Helper()
	input := map[string]any{"github_owner": owner, "category": "automated", "action": "move", "target_folder": folderGitHub, "mailbox_id": a.box.Id}
	for _, m := range more {
		for k, v := range m {
			input[k] = v
		}
	}
	return a.c.rule(input)
}

func (c *browser) ruleCall(id uuid.UUID, operation string, status int) gen.Rule {
	c.e.t.Helper()
	var out gen.Rule
	var into any
	if status == http.StatusOK {
		into = &out
	}
	c.call(http.MethodPost, "/v1/rules/"+id.String()+"/"+operation, nil, status, into)
	return out
}

func (c *browser) switchOn(id uuid.UUID) gen.Rule {
	c.e.t.Helper()
	return c.ruleCall(id, "switch-on", http.StatusOK)
}

// pulls puts n mails about pull requests of the owner into the inbox.
func (e *env) pulls(owner string, from, n int) {
	e.t.Helper()
	for i := from; i < from+n; i++ {
		e.github(owner, "tool", fmt.Sprintf("pull/%d", i), fmt.Sprintf("Pull %d", i))
	}
}

// look reads the mailboxes without carrying anything out.
func (e *env) look() {
	e.t.Helper()
	e.clock.Advance(16 * time.Minute)
	e.run(e.worker.SyncNext)
}

func (e *env) run(step func(context.Context) (bool, error)) {
	e.t.Helper()
	for i := 0; ; i++ {
		busy, err := step(e.t.Context())
		if err != nil {
			e.t.Fatal(err)
		}
		if !busy {
			return
		}
		if i > 100 {
			e.t.Fatal("the work does not end")
		}
	}
}

func (e *env) mails(want map[string]int) {
	e.t.Helper()
	got := map[string]int{}
	for folder := range want {
		got[folder] = e.mail.Count(folder)
	}
	if diff := cmp.Diff(want, got); diff != "" {
		e.t.Errorf("mails per folder:\n%s", diff)
	}
}

// A day of GitHub mail goes away by itself, without the model and without a click.
func TestAutomaticRuleFilesADayOfMail(t *testing.T) {
	t.Parallel()
	a := newAutomated(t, options{})
	e, c := a.e, a.c
	rule := a.moveRule("acme")
	if rule.Automatic || rule.HeldCount != nil {
		t.Fatalf("a new rule: %+v", rule)
	}
	e.pulls("acme", 0, 2)
	e.sync()
	// Off by default.
	e.mails(map[string]int{mailstub.Inbox: 2, folderGitHub: 0})

	if !c.switchOn(rule.Id).Automatic {
		t.Fatal("the rule is not on")
	}
	e.sync()
	// Stored mail stays a proposal.
	e.mails(map[string]int{mailstub.Inbox: 2, folderGitHub: 0})

	e.pulls("acme", 2, 600)
	e.sync()
	e.mails(map[string]int{mailstub.Inbox: 2, folderGitHub: 600})
	e.sync()
	e.mails(map[string]int{mailstub.Inbox: 2, folderGitHub: 600})
	if asked := len(e.model.asked()); asked != 0 {
		t.Errorf("the model is asked %d times", asked)
	}
	if n := e.count("SELECT count(*) FROM actions WHERE automatic AND state = 'done' AND decided_at IS NULL"); n != 600 {
		t.Errorf("%d automatic actions", n)
	}
	// What a rule did by itself is no decision of the person.
	if s := c.suggestions(); len(s) != 0 {
		t.Errorf("suggestions: %+v", s)
	}
}

func TestSwitchingOffAndChanging(t *testing.T) {
	t.Parallel()
	a := newAutomated(t, options{})
	e, c := a.e, a.c
	rule := a.moveRule("acme")
	for name, change := range map[string]func(){
		"switched off": func() { c.ruleCall(rule.Id, "switch-off", http.StatusOK) },
		"changed": func() {
			c.call(http.MethodPut, "/v1/rules/"+rule.Id.String(), map[string]any{
				"github_owner": "acme", "category": "automated", "action": "move", "target_folder": folderGitHub,
				"mailbox_id": a.box.Id, "also_mark_read": true,
			}, http.StatusOK, nil)
		},
	} {
		c.switchOn(rule.Id)
		e.github("acme", "tool", name, name)
		e.look()
		if n := e.count("SELECT count(*) FROM actions WHERE state = 'confirmed'"); n != 1 {
			t.Fatalf("%s: %d wait", name, n)
		}
		change()
		e.drain()
		if c.rules()[0].Automatic {
			t.Errorf("%s: the rule is still on", name)
		}
		if n := e.mail.Count(folderGitHub); n != 0 {
			t.Errorf("%s: %d mails moved", name, n)
		}
		if n := e.count("SELECT count(*) FROM actions WHERE automatic AND state IN ('proposed', 'confirmed')"); n != 0 {
			t.Errorf("%s: %d actions would run", name, n)
		}
	}
}

// The order of the rules keeps the switch, and what waits still runs.
func TestOrderKeepsTheSwitch(t *testing.T) {
	t.Parallel()
	a := newAutomated(t, options{})
	e, c := a.e, a.c
	rule := a.moveRule("acme")
	other := a.moveRule("other")
	c.switchOn(rule.Id)
	e.pulls("acme", 0, 1)
	e.look()
	c.call(http.MethodPost, "/v1/rules/"+other.Id.String()+"/move", map[string]any{"index": 0}, http.StatusOK, nil)
	// What waited and did not change still runs.
	e.drain()
	e.mails(map[string]int{folderGitHub: 1})
	if !c.rules()[1].Automatic {
		t.Error("the order switched the rule off")
	}
}

func TestALimitHoldsTheRule(t *testing.T) {
	t.Parallel()
	for name, answer := range map[string]struct {
		operation string
		moved     int
	}{"continue": {"continue", 5}, "switch off": {"switch-off", 0}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newAutomated(t, options{limit: 3})
			e, c := a.e, a.c
			rule := a.moveRule("acme")
			c.switchOn(rule.Id)
			e.pulls("acme", 0, 3)
			e.sync()
			e.mails(map[string]int{folderGitHub: 3})

			e.pulls("acme", 3, 4)
			e.sync()
			// What matches while the rule is held waits too.
			e.pulls("acme", 7, 1)
			e.sync()
			e.mails(map[string]int{folderGitHub: 3})
			if held := c.rules()[0].HeldCount; held == nil || *held != 5 {
				t.Fatalf("held: %v", held)
			}
			got := c.ruleCall(rule.Id, answer.operation, http.StatusOK)
			if got.HeldCount != nil || got.Automatic != (answer.moved > 0) {
				t.Errorf("the rule: %+v", got)
			}
			e.sync()
			e.mails(map[string]int{folderGitHub: 3 + answer.moved})
			if n := e.count("SELECT count(*) FROM actions WHERE state = 'proposed' AND NOT automatic"); n != 5-answer.moved {
				t.Errorf("%d proposals", n)
			}
		})
	}
}

// A held rule with nothing left to answer for is not held, and acts again.
func TestAHoldEndsWithTheLastWaitingMail(t *testing.T) {
	t.Parallel()
	for name, answer := range map[string]struct {
		give  func(a automated, ids []uuid.UUID)
		moved int
	}{
		"confirm": {func(a automated, ids []uuid.UUID) { a.c.confirm(ids...) }, 5},
		"dismiss": {func(a automated, ids []uuid.UUID) {
			a.c.call(http.MethodPost, "/v1/actions/dismiss", map[string]any{"ids": ids}, http.StatusOK, nil)
		}, 0},
		"gone": {func(a automated, _ []uuid.UUID) {
			session := a.e.session()
			if _, err := session.SelectInbox(false); err != nil {
				a.e.t.Fatal(err)
			}
			if err := session.Move([]uint32{1, 2, 3, 4, 5}, mailstub.Invoices); err != nil {
				a.e.t.Fatal(err)
			}
			a.e.sync()
		}, 0},
		"delete the mailbox": {nil, 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newAutomated(t, options{limit: 3})
			e, c := a.e, a.c
			rule := a.moveRule("acme")
			if answer.give == nil {
				// Only a rule of every mailbox outlives its mailbox.
				rule = c.rule(map[string]any{"github_owner": "acme", "category": "automated", "action": "mark_read", "place": "first"})
			}
			c.switchOn(rule.Id)
			e.pulls("acme", 0, 5)
			e.sync()
			if held := c.rules()[0].HeldCount; held == nil || *held != 5 {
				t.Fatalf("held: %v", held)
			}
			if answer.give == nil {
				c.call(http.MethodDelete, "/v1/mailboxes/"+a.box.Id.String(), nil, http.StatusNoContent, nil)
				if held := c.rules()[0].HeldCount; held != nil {
					t.Errorf("still held: %d", *held)
				}
				return
			}
			var ids []uuid.UUID
			for _, m := range c.messages() {
				ids = append(ids, m.Action.Id)
			}
			answer.give(a, ids)
			e.drain()
			if got := c.rules()[0]; got.HeldCount != nil || !got.Automatic {
				t.Fatalf("the rule: %+v", got)
			}
			// The next mail is filed without a click.
			e.pulls("acme", 5, 1)
			e.sync()
			e.mails(map[string]int{folderGitHub: answer.moved + 1})
		})
	}
}

// The answer to a held rule holds for all that waits, also when the rules change before it is
// carried out. What the change takes from the rule does not run.
func TestContinueOutlivesAChangeOfTheRules(t *testing.T) {
	t.Parallel()
	a := newAutomated(t, options{limit: 3})
	e, c := a.e, a.c
	rule := a.moveRule("acme")
	c.switchOn(rule.Id)
	e.pulls("acme", 0, 5)
	e.sync()
	c.ruleCall(rule.Id, "continue", http.StatusOK)

	c.rule(map[string]any{"subject": "Pull 4", "place": "first"})
	e.sync()
	e.sync()
	e.mails(map[string]int{mailstub.Inbox: 1, folderGitHub: 4})
	if got := c.rules(); got[1].Id != rule.Id || got[1].HeldCount != nil {
		t.Errorf("held again: %+v", got)
	}
}

// A look is stored in parts. When it breaks off, nothing runs before the next one read the rest.
func TestAutomaticAfterABrokenLook(t *testing.T) {
	t.Parallel()
	a := newAutomated(t, options{})
	e, c := a.e, a.c
	c.switchOn(a.moveRule("acme").Id)
	e.pulls("acme", 0, 250)
	e.mail.DropAtFetch(2)
	e.sync()
	e.mails(map[string]int{mailstub.Inbox: 250, folderGitHub: 0})
	e.sync()
	e.mails(map[string]int{mailstub.Inbox: 0, folderGitHub: 250})
}

func TestTrashAndJunkGetNothingByItself(t *testing.T) {
	t.Parallel()
	a := newAutomated(t, options{mail: mailstub.Options{Junk: true}})
	e, c := a.e, a.c
	junk := c.rule(map[string]any{"github_owner": "junk", "action": "move", "target_folder": mailstub.Junk, "mailbox_id": a.box.Id})
	c.ruleCall(junk.Id, "switch-on", http.StatusConflict)
	keep := c.rule(map[string]any{"subject": "keep"})
	c.ruleCall(keep.Id, "switch-on", http.StatusBadRequest)
	archive := c.rule(map[string]any{"github_owner": "old", "category": "automated", "action": "archive"})
	path := "/v1/mailboxes/" + a.box.Id.String()
	c.call(http.MethodPatch, path, map[string]any{"archive_folder": mailstub.Trash}, http.StatusOK, nil)
	c.ruleCall(archive.Id, "switch-on", http.StatusConflict)
	c.call(http.MethodPatch, path, map[string]any{"archive_folder": mailstub.Archive}, http.StatusOK, nil)

	// The folder becomes the archive or gets the mark after the switch.
	c.switchOn(archive.Id)
	c.switchOn(a.moveRule("acme").Id)
	c.call(http.MethodPatch, path, map[string]any{"archive_folder": mailstub.Trash}, http.StatusOK, nil)
	e.mail.MarkJunk(folderGitHub)
	e.pulls("acme", 0, 1)
	e.pulls("old", 1, 1)
	e.sync()
	e.mails(map[string]int{mailstub.Inbox: 2, folderGitHub: 0, mailstub.Trash: 0})
	if n := e.count("SELECT count(*) FROM actions WHERE state = 'failed' AND error_code = 'folder_not_allowed'"); n != 2 {
		t.Errorf("%d refused", n)
	}
}

func TestAlsoMarkRead(t *testing.T) {
	t.Parallel()
	a := newAutomated(t, options{})
	e, c := a.e, a.c
	c.call(http.MethodPost, "/v1/rules", map[string]any{
		"subject": "x", "category": "info", "action": "mark_read", "also_mark_read": true, "place": "last",
	}, http.StatusBadRequest, nil)
	rule := a.moveRule("acme", map[string]any{"also_mark_read": true})
	// Also when a person confirms the proposal.
	e.pulls("acme", 0, 1)
	e.sync()
	c.confirm(c.messages()["Pull 0"].Action.Id)
	e.drain()
	c.switchOn(rule.Id)
	e.pulls("acme", 1, 1)
	e.sync()
	if e.mail.Count(folderGitHub) != 2 || e.mail.Unseen(folderGitHub) != 0 {
		t.Errorf("folder %d, unread %d", e.mail.Count(folderGitHub), e.mail.Unseen(folderGitHub))
	}
	if m := c.messages()["Pull 1"]; !m.Seen || m.InInbox {
		t.Errorf("message: %+v", m)
	}
}

// The preview of the switch counts the mail the rule decides, also what left the inbox or was
// decided.
func TestPreviewOfTheSwitch(t *testing.T) {
	t.Parallel()
	a := newAutomated(t, options{})
	e, c := a.e, a.c
	first := c.rule(map[string]any{"subject": "Pull 0"})
	rule := a.moveRule("acme")
	e.pulls("acme", 0, 3)
	e.sync()
	c.confirm(c.messages()["Pull 1"].Action.Id)
	e.drain()
	for id, want := range map[uuid.UUID]int{first.Id: 1, rule.Id: 2} {
		var out gen.RuleEffect
		c.call(http.MethodGet, "/v1/rules/"+id.String()+"/preview", nil, http.StatusOK, &out)
		if out.Matches != want || len(out.Items) != want {
			t.Errorf("%+v, want %d", out, want)
		}
	}
}

// A click is carried out before what waits without one, in the same and in another mailbox.
func TestClicksGoFirst(t *testing.T) {
	t.Parallel()
	a := newAutomated(t, options{})
	e, c := a.e, a.c
	input := mailboxInput(mailPass)
	input["username"] = strings.ToUpper(mailUser)
	var other gen.Mailbox
	c.call(http.MethodPost, "/v1/mailboxes", input, http.StatusCreated, &other)
	e.sync()
	c.switchOn(a.moveRule("acme").Id)
	e.pulls("acme", 0, 3)
	e.deliver("q", "Question", "x")
	e.look()

	var ids []uuid.UUID
	for _, box := range []uuid.UUID{a.box.Id, other.Id} {
		var page gen.MessagePage
		c.call(http.MethodGet, "/v1/messages?date="+c.today()+"&category=needs_you&mailbox_id="+box.String(), nil, http.StatusOK, &page)
		if len(page.Items) != 1 {
			t.Fatalf("%v", c.looks())
		}
		var action gen.Action
		c.call(http.MethodPost, "/v1/messages/"+page.Items[0].Id.String()+"/actions", map[string]any{"kind": "mark_read"}, http.StatusCreated, &action)
		ids = append(ids, action.Id)
	}
	claim := func() uuid.UUID {
		now := e.clock.Now()
		rows, err := sqlcgen.New(e.app).ClaimAction(t.Context(), sqlcgen.ClaimActionParams{Now: now, LeaseUntil: now.Add(time.Minute)})
		if err != nil || len(rows) != 1 {
			t.Fatalf("claim: %v %v", rows, err)
		}
		return rows[0].ID
	}
	if diff := cmp.Diff(ids, []uuid.UUID{claim(), claim()}); diff != "" {
		t.Errorf("claimed first:\n%s", diff)
	}
}

// The connection ends during a move: the next try finishes the action.
func TestDropAtAnAutomaticMove(t *testing.T) {
	t.Parallel()
	a := newAutomated(t, options{})
	e, c := a.e, a.c
	c.switchOn(a.moveRule("acme").Id)
	e.pulls("acme", 0, 1)
	e.mail.DropAtMove(1)
	e.sync()
	e.clock.Advance(5 * time.Minute)
	e.drain()
	e.mails(map[string]int{folderGitHub: 1})
	if n := e.count("SELECT count(*) FROM actions WHERE state = 'done' AND moved_to = 'GitHub' AND was_unread"); n != 1 {
		t.Errorf("%d done", n)
	}
	c.undo(gen.ResultResultUndoRequested, c.messages()["Pull 0"].Action.Id)
	e.drain()
	e.mails(map[string]int{mailstub.Inbox: 1, folderGitHub: 0})
}

func (c *browser) undo(want gen.ResultResult, ids ...uuid.UUID) {
	c.e.t.Helper()
	var out gen.ResultList
	c.call(http.MethodPost, "/v1/actions/undo", map[string]any{"ids": ids}, http.StatusOK, &out)
	for _, r := range out.Items {
		if r.Result != want {
			c.e.t.Errorf("undo %s: %s, want %s", r.Id, r.Result, want)
		}
	}
}

func TestUndoOfWhatARuleDid(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		action       string
		alsoMarkRead bool
		read         bool
	}{
		"move":                  {action: "move"},
		"move and mark read":    {action: "move", alsoMarkRead: true},
		"move of a read mail":   {action: "move", alsoMarkRead: true, read: true},
		"archive":               {action: "archive"},
		"archive and mark read": {action: "archive", alsoMarkRead: true},
		"mark read":             {action: "mark_read"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newAutomated(t, options{})
			e, c := a.e, a.c
			input := map[string]any{"subject": "Invoice", "category": "info", "action": tc.action, "mailbox_id": a.box.Id, "also_mark_read": tc.alsoMarkRead}
			if tc.action == "move" {
				input["target_folder"] = folderGitHub
			}
			rule := c.rule(input)
			c.switchOn(rule.Id)
			var flags []imap.Flag
			unread := 1
			if tc.read {
				flags, unread = []imap.Flag{imap.FlagSeen}, 0
			}
			if _, err := e.mail.Append(mailstub.Inbox, []byte("From: a@example.net\nSubject: Invoice\n\nx\n"), e.clock.Now(), flags...); err != nil {
				t.Fatal(err)
			}
			e.sync()
			done := c.day().Automatic
			if diff := cmp.Diff([]gen.DayAutomatic{{RuleId: &rule.Id, Done: 1, Undoable: 1}}, done); diff != "" {
				t.Fatalf("day:\n%s", diff)
			}
			var page gen.MessagePage
			c.call(http.MethodGet, "/v1/messages?date="+c.today()+"&automatic_by="+rule.Id.String(), nil, http.StatusOK, &page)
			if len(page.Items) != 1 || !*page.Items[0].Action.Automatic {
				t.Fatalf("list: %+v", page.Items)
			}
			id := page.Items[0].Action.Id

			c.undo(gen.ResultResultUndoRequested, id)
			c.undo(gen.ResultResultNotOpen, id)
			e.drain()
			check := func() {
				t.Helper()
				e.mails(map[string]int{mailstub.Inbox: 1, folderGitHub: 0, mailstub.Archive: 0})
				if got := e.mail.Unseen(mailstub.Inbox); got != unread {
					t.Errorf("unread: %d, want %d", got, unread)
				}
				messages := c.messages()
				m := messages["Invoice"]
				if len(messages) != 1 || !m.InInbox || m.Seen != tc.read || m.Action.UndoState == nil || *m.Action.UndoState != gen.UndoStateDone {
					t.Errorf("messages: %+v %+v", m, m.Action)
				}
				if n := e.count("SELECT count(*) FROM messages"); n != 1 {
					t.Errorf("stored %d times", n)
				}
			}
			e.sync()
			check()
			// The rule does not touch it again by itself.
			e.sync()
			check()
			c.undo(gen.ResultResultNotOpen, id)
		})
	}
}

// An undo that keeps failing ends as failed and can be asked for again.
func TestUndoThatFails(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		code string
		turn func(*mailstub.Server)
		mend func(*mailstub.Server)
	}{
		"dropped moves": {"connect_failed", func(s *mailstub.Server) { s.DropAtMove(1) }, func(*mailstub.Server) {}},
		"refused move": {
			"mailbox_unavailable", func(s *mailstub.Server) { s.RefuseMoves(true) }, func(s *mailstub.Server) { s.RefuseMoves(false) },
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newAutomated(t, options{})
			e, c := a.e, a.c
			c.switchOn(a.moveRule("acme").Id)
			e.pulls("acme", 0, 2)
			e.sync()
			ids := []uuid.UUID{c.messages()["Pull 0"].Action.Id, c.messages()["Pull 1"].Action.Id}
			c.undo(gen.ResultResultUndoRequested, ids...)
			for range 3 {
				tc.turn(e.mail)
				e.drain()
				e.clock.Advance(5 * time.Minute)
			}
			if n := e.count("SELECT count(*) FROM actions WHERE undo_state = 'failed' AND undo_error_code = '" + tc.code + "'"); n != 2 {
				t.Fatalf("%d failed", n)
			}
			tc.mend(e.mail)
			c.undo(gen.ResultResultUndoRequested, ids...)
			e.drain()
			e.mails(map[string]int{mailstub.Inbox: 2, folderGitHub: 0})
			if n := e.count("SELECT count(*) FROM actions WHERE undo_state = 'done'"); n != 2 {
				t.Errorf("%d done", n)
			}
		})
	}
}

func TestUndoOfAGoneMailAndADeletedRule(t *testing.T) {
	t.Parallel()
	a := newAutomated(t, options{})
	e, c := a.e, a.c
	rule := a.moveRule("acme")
	c.switchOn(rule.Id)
	e.pulls("acme", 0, 2)
	e.sync()
	c.call(http.MethodDelete, "/v1/rules/"+rule.Id.String(), nil, http.StatusNoContent, nil)
	if diff := cmp.Diff([]gen.DayAutomatic{{Done: 2, Undoable: 2}}, c.day().Automatic); diff != "" {
		t.Fatalf("day:\n%s", diff)
	}
	var page gen.MessagePage
	c.call(http.MethodGet, "/v1/messages?date="+c.today()+"&automatic_by=deleted", nil, http.StatusOK, &page)
	if len(page.Items) != 2 {
		t.Fatalf("list: %+v", page.Items)
	}
	// One of them leaves the folder, as the person could do in a mail program.
	session := e.session()
	if _, err := session.SelectFolder(folderGitHub, false); err != nil {
		t.Fatal(err)
	}
	if err := session.Move([]uint32{1}, mailstub.Invoices); err != nil {
		t.Fatal(err)
	}
	c.undo(gen.ResultResultUndoRequested, page.Items[0].Action.Id, page.Items[1].Action.Id)
	e.drain()
	e.mails(map[string]int{mailstub.Inbox: 1, folderGitHub: 0, mailstub.Invoices: 1})
	for query, want := range map[string]int{
		"SELECT count(*) FROM actions WHERE undo_state = 'done'":                                        1,
		"SELECT count(*) FROM actions WHERE undo_state = 'failed' AND undo_error_code = 'message_gone'": 1,
	} {
		if n := e.count(query); n != want {
			t.Errorf("%s: %d", query, n)
		}
	}
	c.call(http.MethodGet, "/v1/messages?date="+c.today()+"&automatic_by=nothing", nil, http.StatusBadRequest, nil)
}
