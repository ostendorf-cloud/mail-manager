// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	message "github.com/emersion/go-message/mail"
	"github.com/google/go-cmp/cmp"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"

	"github.com/ostendorf-cloud/mail-manager/internal/api/gen"
	"github.com/ostendorf-cloud/mail-manager/internal/httpserver"
	"github.com/ostendorf-cloud/mail-manager/internal/mailstub"
)

const (
	proposed = "Proposed-Reply-Text"
	note     = "Zebrafant-Note"
)

// replyEnv is a signed-in person with one mail, a connected mailbox and the message of the mail.
func replyEnv(t *testing.T, o options, headers ...string) (*env, *browser, gen.Mailbox, gen.Message) {
	t.Helper()
	e := newEnv(t, o)
	c := e.signIn(ada)
	e.deliver("lunch", "Secret-Subject", "Lunch on Friday?", headers...)
	box := c.connectMailbox()
	e.drain()
	return e, c, box, c.messages()["Secret-Subject"]
}

func proposals(m gen.Message) string { return "/v1/messages/" + m.Id.String() + "/reply-proposals" }

func drafts(m gen.Message) string { return "/v1/messages/" + m.Id.String() + "/drafts" }

func draftOf(t *testing.T, raw []byte) (message.Header, string) {
	t.Helper()
	r, err := message.CreateReader(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	part, err := r.NextPart()
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(part.Body)
	if err != nil {
		t.Fatal(err)
	}
	return r.Header, string(body)
}

// From the proposal to the draft in the folder. Only the second call writes, and no note, text,
// address or subject reaches the logs, the metrics or the database.
func TestProposeAndSaveADraft(t *testing.T) {
	t.Parallel()
	e, c, box, m := replyEnv(t, options{})
	if box.DraftsFolder == nil || *box.DraftsFolder != mailstub.Drafts || box.SenderAddress == nil || *box.SenderAddress != mailUser {
		t.Fatalf("mailbox: %+v", box)
	}
	var me gen.Me
	c.call(http.MethodGet, "/v1/me", nil, http.StatusOK, &me)
	if !me.ModelConfigured {
		t.Error("no model")
	}

	var proposal gen.ReplyProposal
	c.call(http.MethodPost, proposals(m), map[string]any{"note": note}, http.StatusOK, &proposal)
	name := "Sender Person"
	want := gen.ReplyProposal{Text: proposed, RecipientName: &name, RecipientAddress: "sender@example.net", Subject: "Re: Secret-Subject"}
	if diff := cmp.Diff(want, proposal); diff != "" {
		t.Error(diff)
	}
	asked := e.model.asked()
	if last := asked[len(asked)-1]; !strings.Contains(last.User, note) || !strings.Contains(last.User, "Lunch on Friday?") {
		t.Errorf("the model got %q", last.User)
	}
	if len(e.mail.Saved()) != 0 {
		t.Fatal("a proposal wrote into the mailbox")
	}

	var draft gen.Draft
	c.call(http.MethodPost, drafts(m), map[string]any{"text": "Edited-Text: yes, Friday."}, http.StatusCreated, &draft)
	saved := e.mail.Saved()
	if draft.Folder != mailstub.Drafts || len(saved) != 1 || saved[0].Folder != mailstub.Drafts || !slices.Contains(saved[0].Flags, imap.FlagDraft) {
		t.Fatalf("%+v %+v", draft, saved)
	}
	header, body := draftOf(t, saved[0].Raw)
	to, _ := header.AddressList("To")
	from, _ := header.AddressList("From")
	subject, _ := header.Subject()
	inReplyTo, _ := header.MsgIDList("In-Reply-To")
	references, _ := header.MsgIDList("References")
	if to[0].Address != "sender@example.net" || from[0].Address != mailUser || subject != "Re: Secret-Subject" || body != "Edited-Text: yes, Friday." ||
		!cmp.Equal(inReplyTo, []string{"lunch@example.net"}) || !cmp.Equal(references, []string{"lunch@example.net"}) {
		t.Errorf("%s", saved[0].Raw)
	}
	if e.mail.Unseen(mailstub.Inbox) != 1 || e.mail.Count(mailstub.Inbox) != 1 {
		t.Error("the inbox changed")
	}

	var data metricdata.ResourceMetrics
	if err := e.metrics.Collect(t.Context(), &data); err != nil {
		t.Fatal(err)
	}
	collected, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(collected), "mail_manager.replies") {
		t.Error("replies are not counted")
	}
	for _, private := range []string{note, proposed, "Edited-Text", "sender@example.net", "Secret-Subject", mailUser, mailstub.Drafts} {
		if strings.Contains(e.logs.String(), private) || strings.Contains(string(collected), private) {
			t.Errorf("%q is in a log or a metric", private)
		}
	}
	for _, private := range []string{note, proposed, "Edited-Text"} {
		for _, table := range []string{"users", "mailboxes", "messages", "actions"} {
			if n := e.count("SELECT count(*) FROM "+table+" t WHERE strpos(t::text, $1) > 0", private); n != 0 {
				t.Errorf("%q is stored in %s", private, table)
			}
		}
	}
}

func TestReplyOfAnotherPerson(t *testing.T) {
	t.Parallel()
	e, _, _, m := replyEnv(t, options{})
	other := e.signIn(grace)
	other.refused(http.MethodPost, proposals(m), map[string]any{}, http.StatusNotFound, gen.ProblemCodeNotFound)
	other.refused(http.MethodPost, drafts(m), map[string]any{"text": "x"}, http.StatusNotFound, gen.ProblemCodeNotFound)
	if len(e.mail.Saved()) != 0 {
		t.Error("something was written")
	}
}

// Where a draft goes comes from the mail, whatever the model says.
func TestModelCannotChooseTheRecipient(t *testing.T) {
	t.Parallel()
	e, c, _, m := replyEnv(t, options{}, "Reply-To: list@example.net")
	e.model.set(false, `{"reply":"Send it","recipient_address":"mallory@evil.example","subject":"Money"}`)
	var proposal gen.ReplyProposal
	c.call(http.MethodPost, proposals(m), map[string]any{}, http.StatusOK, &proposal)
	if proposal.Text != "Send it" || proposal.RecipientAddress != "list@example.net" || !proposal.RecipientDiffers || proposal.Subject != "Re: Secret-Subject" {
		t.Errorf("%+v", proposal)
	}
}

func TestProposalFailures(t *testing.T) {
	t.Parallel()
	e, c, _, m := replyEnv(t, options{})
	c.refused(http.MethodPost, proposals(m), map[string]any{"note": strings.Repeat("ä", 1001)}, http.StatusBadRequest, gen.ProblemCodeInvalidRequest)
	e.model.set(true, "")
	c.refused(http.MethodPost, proposals(m), map[string]any{}, http.StatusServiceUnavailable, gen.ProblemCodeModelUnavailable)
	e.model.set(false, "I will not.")
	c.refused(http.MethodPost, proposals(m), map[string]any{}, http.StatusBadGateway, gen.ProblemCodeModelUnusable)
	e.model.set(false, "")
	// Ten proposals in ten minutes, the two that failed count too.
	for range 8 {
		c.call(http.MethodPost, proposals(m), map[string]any{}, http.StatusOK, nil)
	}
	c.refused(http.MethodPost, proposals(m), map[string]any{}, http.StatusTooManyRequests, gen.ProblemCodeRateLimited)
	e.clock.Advance(11 * time.Minute)
	c.call(http.MethodPost, proposals(m), map[string]any{}, http.StatusOK, nil)
}

func TestNoModel(t *testing.T) {
	t.Parallel()
	_, c, _, m := replyEnv(t, options{noModel: true})
	var me gen.Me
	c.call(http.MethodGet, "/v1/me", nil, http.StatusOK, &me)
	if me.ModelConfigured {
		t.Error("a model")
	}
	c.refused(http.MethodPost, proposals(m), map[string]any{}, http.StatusServiceUnavailable, gen.ProblemCodeModelUnavailable)
}

func TestMailWithoutARecipient(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	c := e.signIn(ada)
	if _, err := e.mail.Append(mailstub.Inbox, []byte("Subject: Nobody\nMessage-ID: <n@x>\n\nx\n"), e.clock.Now()); err != nil {
		t.Fatal(err)
	}
	c.connectMailbox()
	e.drain()
	m := c.messages()["Nobody"]
	c.refused(http.MethodPost, proposals(m), map[string]any{}, http.StatusConflict, gen.ProblemCodeRecipientUnknown)
	c.refused(http.MethodPost, drafts(m), map[string]any{"text": "x"}, http.StatusConflict, gen.ProblemCodeRecipientUnknown)
}

func TestDraftFailures(t *testing.T) {
	t.Parallel()
	e, c, box, m := replyEnv(t, options{})
	path := "/v1/mailboxes/" + box.Id.String()
	change := func(body map[string]any) gen.Mailbox {
		t.Helper()
		var out gen.Mailbox
		c.call(http.MethodPatch, path, body, http.StatusOK, &out)
		return out
	}
	text := map[string]any{"text": "x"}
	for _, body := range []map[string]any{{"text": ""}, {"text": " \n"}, {"text": strings.Repeat("ä", 20001)}} {
		c.refused(http.MethodPost, drafts(m), body, http.StatusBadRequest, gen.ProblemCodeInvalidRequest)
	}

	if change(map[string]any{"drafts_folder": ""}).DraftsFolder != nil {
		t.Error("the folder is not forgotten")
	}
	c.refused(http.MethodPost, drafts(m), text, http.StatusConflict, gen.ProblemCodeDraftsUnknown)
	change(map[string]any{"drafts_folder": "Gone"})
	c.refused(http.MethodPost, drafts(m), text, http.StatusConflict, gen.ProblemCodeDraftsUnknown)
	change(map[string]any{"drafts_folder": mailstub.Drafts})

	e.mail.DropAtAppend(1)
	c.refused(http.MethodPost, drafts(m), text, http.StatusBadGateway, gen.ProblemCodeDraftUnconfirmed)

	// A sign-in name that is no address.
	if _, err := e.admin.Exec(t.Context(), "UPDATE mailboxes SET username = 'login'"); err != nil {
		t.Fatal(err)
	}
	c.refused(http.MethodPost, drafts(m), text, http.StatusConflict, gen.ProblemCodeSenderUnknown)
	if len(e.mail.Saved()) != 0 {
		t.Errorf("%d drafts", len(e.mail.Saved()))
	}

	if _, err := e.admin.Exec(t.Context(), "UPDATE mailboxes SET username = $1", mailUser); err != nil {
		t.Fatal(err)
	}
	if err := e.mail.ResetInbox(); err != nil {
		t.Fatal(err)
	}
	c.refused(http.MethodPost, drafts(m), text, http.StatusConflict, gen.ProblemCodeMessageGone)
	c.refused(http.MethodPost, proposals(m), map[string]any{}, http.StatusConflict, gen.ProblemCodeMessageGone)
}

func TestSenderAddress(t *testing.T) {
	t.Parallel()
	e, c, box, m := replyEnv(t, options{})
	path := "/v1/mailboxes/" + box.Id.String()
	var changed gen.Mailbox
	c.call(http.MethodPatch, path, map[string]any{"sender_address": " alias@example.org "}, http.StatusOK, &changed)
	if changed.SenderAddress == nil || *changed.SenderAddress != "alias@example.org" {
		t.Fatalf("%+v", changed)
	}
	c.call(http.MethodPost, drafts(m), map[string]any{"text": "x"}, http.StatusCreated, nil)
	header, _ := draftOf(t, e.mail.Saved()[0].Raw)
	if from, _ := header.AddressList("From"); from[0].Address != "alias@example.org" {
		t.Errorf("%v", from)
	}
	for _, bad := range []string{"Ann <a@example.org>", "nobody", "a@example.org\r\nBcc: b@example.org"} {
		c.call(http.MethodPatch, path, map[string]any{"sender_address": bad}, http.StatusBadRequest, nil)
	}
	c.call(http.MethodPatch, path, map[string]any{"drafts_folder": "inbox"}, http.StatusBadRequest, nil)
	c.call(http.MethodPatch, path, map[string]any{"sender_address": ""}, http.StatusOK, &changed)
	if changed.SenderAddress == nil || *changed.SenderAddress != mailUser {
		t.Errorf("forgotten: %+v", changed)
	}
	if n := e.count("SELECT count(*) FROM mailboxes WHERE sender_address IS NULL"); n != 1 {
		t.Errorf("%d rows", n)
	}
}

// A server that marks no folder of drafts leaves the choice to the person.
func TestNoDraftsFolderUntilOneIsChosen(t *testing.T) {
	t.Parallel()
	e, c, box, m := replyEnv(t, options{mail: mailstub.Options{NoDrafts: true}})
	if box.DraftsFolder != nil {
		t.Fatalf("drafts folder %q", *box.DraftsFolder)
	}
	text := map[string]any{"text": "Yes."}
	c.refused(http.MethodPost, drafts(m), text, http.StatusConflict, gen.ProblemCodeDraftsUnknown)

	const own = "Entwürfe"
	if err := e.mail.CreateFolder(own); err != nil {
		t.Fatal(err)
	}
	c.call(http.MethodPatch, "/v1/mailboxes/"+box.Id.String(), map[string]any{"drafts_folder": own}, http.StatusOK, nil)
	var draft gen.Draft
	c.call(http.MethodPost, drafts(m), text, http.StatusCreated, &draft)
	if saved := e.mail.Saved(); draft.Folder != own || len(saved) != 1 || saved[0].Folder != own {
		t.Errorf("%+v %+v", draft, saved)
	}
}

// A mailbox from before gets its drafts folder at the next look, and a chosen one stays.
func TestDraftsFolderIsFound(t *testing.T) {
	t.Parallel()
	e, c, box, _ := replyEnv(t, options{})
	folder := func() string {
		t.Helper()
		var out gen.Mailbox
		c.call(http.MethodGet, "/v1/mailboxes/"+box.Id.String(), nil, http.StatusOK, &out)
		if out.DraftsFolder == nil {
			return ""
		}
		return *out.DraftsFolder
	}
	for _, tc := range []struct {
		stored any
		want   string
	}{{nil, mailstub.Drafts}, {mailstub.Invoices, mailstub.Invoices}} {
		if _, err := e.admin.Exec(t.Context(), "UPDATE mailboxes SET drafts_folder = $1", tc.stored); err != nil {
			t.Fatal(err)
		}
		e.sync()
		if got := folder(); got != tc.want {
			t.Errorf("%q, want %q", got, tc.want)
		}
	}
	var folders gen.FolderList
	c.call(http.MethodGet, "/v1/mailboxes/"+box.Id.String()+"/folders", nil, http.StatusOK, &folders)
	if !slices.Contains(folders.Items, gen.Folder{Name: mailstub.Drafts, Drafts: true}) {
		t.Errorf("%+v", folders.Items)
	}
}

// A slow model gets its time, every other route still ends with the timeouts of the server.
func TestSlowProposalOutlivesTheTimeouts(t *testing.T) {
	t.Parallel()
	e, c, _, m := replyEnv(t, options{})
	server := httptest.NewUnstartedServer(e.handler)
	server.Config = httpserver.NewServer("", e.handler)
	server.Config.ReadTimeout, server.Config.WriteTimeout = time.Second, time.Second
	server.Start()
	t.Cleanup(server.Close)
	call := func(method, path, body string) (int, error) {
		t.Helper()
		r, err := http.NewRequestWithContext(t.Context(), method, server.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		r.Host = "api.example.com"
		r.Header.Set("Origin", appURL)
		r.Header.Set("Content-Type", "application/json")
		r.AddCookie(c.cookies[0])
		// A new connection for each request: the client would repeat a GET that lost a kept one.
		resp, err := client.Do(r)
		if err != nil {
			return 0, err
		}
		defer func() { _ = resp.Body.Close() }()
		_, err = io.ReadAll(resp.Body)
		return resp.StatusCode, err
	}

	e.model.mu.Lock()
	e.model.delay = 2 * time.Second
	e.model.mu.Unlock()
	if status, err := call(http.MethodPost, proposals(m), "{}"); err != nil || status != http.StatusOK {
		t.Errorf("proposal: %d %v", status, err)
	}

	release := make(chan struct{})
	defer close(release)
	// The mail server takes longer than the server gives a request.
	e.mail.OnLogin(func() {
		select {
		case <-release:
		case <-time.After(2 * time.Second):
		}
	})
	started := time.Now()
	if status, err := call(http.MethodGet, "/v1/messages/"+m.Id.String()+"/content", ""); err == nil {
		t.Errorf("content: %d after %s", status, time.Since(started))
	}
}
