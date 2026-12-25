// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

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

func newAutomated(t *testing.T, o options) automated {
	t.Helper()
	e := newEnv(t, o)
	if err := e.mail.CreateFolder(folderGitHub); err != nil {
		t.Fatal(err)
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
	e.drain()
	e.mails(map[string]int{folderGitHub: 0})
	e.sync()
	e.mails(map[string]int{folderGitHub: 1})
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
}
