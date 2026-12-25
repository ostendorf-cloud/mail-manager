// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/ostendorf-cloud/mail-manager/internal/api/gen"
	"github.com/ostendorf-cloud/mail-manager/internal/mailstub"
)

// github puts a mail of GitHub into the inbox, about part of the repository, for example pull/1.
func (e *env) github(owner, repository, part, subject string) {
	e.t.Helper()
	raw := "From: " + owner + " <notifications@github.com>\nTo: " + owner + "/" + repository + " <" + repository + "@noreply.github.com>\n" +
		"Cc: Subscribed <subscribed@noreply.github.com>\nSubject: " + subject + "\n" +
		"Message-ID: <" + owner + "/" + repository + "/" + part + "@github.com>\n" +
		"List-ID: " + owner + "/" + repository + " <" + repository + "." + owner + ".github.com>\n" +
		"X-GitHub-Reason: subscribed\nContent-Type: text/plain; charset=utf-8\n\nx\n"
	if _, err := e.mail.Append(mailstub.Inbox, []byte(raw), e.clock.Now()); err != nil {
		e.t.Fatal(err)
	}
}

func (c *browser) rule(input map[string]any) gen.Rule {
	c.e.t.Helper()
	body := map[string]any{"category": "info", "action": "keep", "place": "last"}
	for k, v := range input {
		body[k] = v
	}
	var out gen.Rule
	c.call(http.MethodPost, "/v1/rules", body, http.StatusCreated, &out)
	return out
}

func (c *browser) rules() []gen.Rule {
	c.e.t.Helper()
	var out gen.RuleList
	c.call(http.MethodGet, "/v1/rules", nil, http.StatusOK, &out)
	return out.Items
}

func (c *browser) suggestions() []gen.RuleSuggestion {
	c.e.t.Helper()
	var out gen.RuleSuggestionList
	c.call(http.MethodGet, "/v1/rule-suggestions", nil, http.StatusOK, &out)
	return out.Items
}

// proposal says what is proposed for a mail, "" without an open proposal.
func proposal(m gen.Message) string {
	if m.Action == nil || m.Action.State != gen.ActionStateProposed {
		return ""
	}
	out := string(m.Action.ProposedBy) + " " + string(m.Action.Kind)
	if m.Action.TargetFolder != nil {
		out += " " + *m.Action.TargetFolder
	}
	return out
}

// look says in one line what became of a mail.
func look(m gen.Message) string {
	category := gen.Category("-")
	if m.Category != nil {
		category = *m.Category
	}
	return strings.TrimSpace(fmt.Sprintf("%s %s %s", m.State, category, proposal(m)))
}

func (c *browser) looks() map[string]string {
	c.e.t.Helper()
	out := map[string]string{}
	for subject, m := range c.messages() {
		out[subject] = look(m)
	}
	return out
}

// GitHub mail goes away with one click, and a release of another owner stays visible.
func TestRulesFileGitHubMail(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	c := e.signIn(ada)
	box := c.connectMailbox()

	var folder gen.Folder
	path := "/v1/mailboxes/" + box.Id.String() + "/folders"
	c.call(http.MethodPost, path, map[string]any{"name": "GitHub"}, http.StatusCreated, &folder)
	c.call(http.MethodPost, path, map[string]any{"name": "Own", "parent": folder.Name}, http.StatusCreated, &folder)
	c.call(http.MethodPost, path, map[string]any{"name": "a/b"}, http.StatusBadRequest, nil)
	if folder.Name != "GitHub/Own" {
		t.Fatalf("folder: %q", folder.Name)
	}
	c.rule(map[string]any{"github_owner": "Acme", "category": "automated", "action": "move", "target_folder": folder.Name, "mailbox_id": box.Id})
	c.rule(map[string]any{"sender": "notifications@github.com", "github_kind": "release"})

	e.github("acme", "tool", "pull/1", "Own pull request")
	e.github("acme", "site", "releases/2", "Own release")
	e.github("other", "tofu", "releases/3", "A new release")
	e.github("other", "tofu", "pull/4", "Their pull request")
	e.drain()

	want := map[string]string{
		"A new release":      "ruled info",
		"Own pull request":   "grouped automated rule move GitHub/Own",
		"Own release":        "grouped automated rule move GitHub/Own",
		"Their pull request": "grouped automated",
	}
	if diff := cmp.Diff(want, c.looks()); diff != "" {
		t.Errorf("mails:\n%s", diff)
	}
	release := c.messages()["A new release"]
	if release.RuleId == nil || *release.GithubKind != gen.Release || *release.GithubOwner != "other" || *release.GithubRepository != "tofu" {
		t.Errorf("release: %+v", release)
	}
	if asked := len(e.model.asked()); asked != 0 {
		t.Errorf("the model is asked %d times", asked)
	}
	day := c.day()
	if want := (gen.DayCounts{Info: 1, Automated: 3}); day.Counts != want {
		t.Errorf("counts: %+v", day.Counts)
	}
	open := map[string]int{}
	var ids []uuid.UUID
	for _, l := range day.Lists {
		open[l.ListId] = l.OpenProposals
		var page gen.MessagePage
		c.call(http.MethodGet, "/v1/messages?date="+c.today()+"&list_id="+l.ListId, nil, http.StatusOK, &page)
		for _, m := range page.Items {
			if proposal(m) == "rule move GitHub/Own" {
				ids = append(ids, m.Action.Id)
			}
		}
	}
	if diff := cmp.Diff(map[string]int{"tool.acme.github.com": 1, "site.acme.github.com": 1, "tofu.other.github.com": 0}, open); diff != "" {
		t.Errorf("open proposals:\n%s", diff)
	}
	if e.mail.Count(mailstub.Inbox) != 4 || e.mail.Count("GitHub/Own") != 0 {
		t.Fatal("a mail moved without a click")
	}
	c.confirm(ids...)
	e.drain()
	if e.mail.Count(mailstub.Inbox) != 2 || e.mail.Count("GitHub/Own") != 2 {
		t.Errorf("inbox %d, folder %d", e.mail.Count(mailstub.Inbox), e.mail.Count("GitHub/Own"))
	}
}

// A personal mail that is filed never goes to the model. One that stays is summarized, and the
// rule wins over what the model says about it.
func TestRulesAndTheModel(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	c := e.signIn(ada)
	c.rule(map[string]any{"subject": "Report", "category": "newsletter", "action": "archive"})
	c.rule(map[string]any{"subject": "Question", "recipient": "example.org", "category": "info"})
	e.deliver("r", "Report", "x")
	e.deliver("q", "Question", "x")
	c.connectMailbox()
	e.drain()
	want := map[string]string{"Report": "ruled newsletter rule archive", "Question": "summarized info"}
	if diff := cmp.Diff(want, c.looks()); diff != "" {
		t.Error(diff)
	}
	if asked := e.model.asked(); len(asked) != 1 || !strings.Contains(asked[0].User, "Subject: Question") {
		t.Errorf("asked: %d", len(asked))
	}
}

// A model answer that arrives while a rule is created does not win.
func TestRuleDuringTheModelCall(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct{ action, want string }{
		"stays": {"keep", "summarized newsletter"},
		"filed": {"mark_read", "ruled newsletter rule mark_read"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, options{})
			c := e.signIn(ada)
			e.deliver("n", "News", "x")
			c.connectMailbox()
			e.model.during(func() { c.rule(map[string]any{"subject": "News", "category": "newsletter", "action": tc.action}) })
			e.drain()
			if got := look(c.messages()["News"]); got != tc.want {
				t.Errorf("%q, want %q", got, tc.want)
			}
		})
	}
}

// Open proposals follow the rules. What the person decided stays.
func TestRuleChangesReachStoredMail(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	c := e.signIn(ada)
	box := c.connectMailbox()
	e.deliver("n", "News", "x")
	e.deliver("d", "Decided", "x")
	e.github("acme", "tool", "pull/1", "Pull request")
	e.drain()
	c.confirm(c.messages()["Decided"].Action.Id)
	e.drain()
	// The group of a list is not in the categories.
	list := func() string {
		var page gen.MessagePage
		c.call(http.MethodGet, "/v1/messages?date="+c.today()+"&list_id=tool.acme.github.com", nil, http.StatusOK, &page)
		if len(page.Items) == 1 {
			return look(page.Items[0])
		}
		return "shown singly"
	}
	expect := func(step, news, pull string) {
		t.Helper()
		got := c.looks()
		if got["News"] != news {
			t.Errorf("%s: news %q, want %q", step, got["News"], news)
		}
		if p := list(); p != pull {
			t.Errorf("%s: pull request %q, want %q", step, p, pull)
		}
		if m := c.messages()["Decided"]; m.RuleId != nil || m.Action.State != gen.ActionStateDone {
			t.Errorf("%s: the decided mail changed: %+v", step, m.Action)
		}
	}
	expect("before", "summarized info model archive", "grouped automated")

	all := c.rule(map[string]any{"sender": "example.net", "category": "newsletter", "action": "mark_read"})
	expect("create", "summarized newsletter rule mark_read", "grouped automated")
	lists := c.rule(map[string]any{"github_owner": "acme", "category": "automated", "action": "archive"})
	expect("create for lists", "summarized newsletter rule mark_read", "grouped automated rule archive")

	c.call(http.MethodPut, "/v1/rules/"+all.Id.String(), map[string]any{"sender": "example.net", "category": "info", "action": "archive"}, http.StatusOK, nil)
	expect("change", "summarized info rule archive", "grouped automated rule archive")

	stays := c.rule(map[string]any{"subject": "News", "category": "needs_you"})
	var moved gen.RuleList
	c.call(http.MethodPost, "/v1/rules/"+stays.Id.String()+"/move", map[string]any{"index": 0}, http.StatusOK, &moved)
	if ids := []uuid.UUID{moved.Items[0].Id, moved.Items[1].Id, moved.Items[2].Id}; !slices.Equal(ids, []uuid.UUID{stays.Id, all.Id, lists.Id}) {
		t.Errorf("order: %v", ids)
	}
	c.call(http.MethodPost, "/v1/rules/"+stays.Id.String()+"/move", map[string]any{"index": 3}, http.StatusBadRequest, nil)
	expect("move", "summarized needs_you", "grouped automated rule archive")

	for _, r := range moved.Items {
		c.call(http.MethodDelete, "/v1/rules/"+r.Id.String(), nil, http.StatusNoContent, nil)
	}
	// When the first rule goes, the next one decides. After the last one the summary keeps its category.
	expect("delete", "summarized info", "grouped automated")
	if got := c.rules(); len(got) != 0 {
		t.Errorf("rules: %v", got)
	}

	// A mail that a rule filed gets its summary when the rule is gone.
	filed := c.rule(map[string]any{"subject": "Later", "action": "archive", "mailbox_id": box.Id})
	e.deliver("l", "Later", "x")
	e.sync()
	if got := look(c.messages()["Later"]); got != "ruled info rule archive" {
		t.Fatalf("filed: %q", got)
	}
	c.call(http.MethodDelete, "/v1/rules/"+filed.Id.String(), nil, http.StatusNoContent, nil)
	if got := look(c.messages()["Later"]); got != "pending -" {
		t.Errorf("after the rule: %q", got)
	}
	e.sync()
	if got := look(c.messages()["Later"]); got != "summarized info model archive" {
		t.Errorf("at the next look: %q", got)
	}
}

func TestRulePreview(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	c := e.signIn(ada)
	for i := range 7 {
		e.deliver(fmt.Sprint(i), fmt.Sprintf("News %d", i), "x")
	}
	c.connectMailbox()
	e.drain()
	first := c.rule(map[string]any{"subject": "News 1"})
	preview := func(extra map[string]any) gen.RulePreview {
		body := map[string]any{"sender": "example.net", "category": "info", "action": "keep"}
		for k, v := range extra {
			body[k] = v
		}
		var out gen.RulePreview
		c.call(http.MethodPost, "/v1/rules/preview", body, http.StatusOK, &out)
		return out
	}
	for name, tc := range map[string]struct {
		extra   map[string]any
		earlier int
	}{
		"at the end": {map[string]any{"place": "last"}, 1},
		"at the top": {map[string]any{"place": "first"}, 0},
		"the rule":   {map[string]any{"rule_id": first.Id}, 0},
	} {
		if got := preview(tc.extra); got.Matches != 7 || got.DecidedEarlier != tc.earlier || len(got.Sample) != 5 {
			t.Errorf("%s: %d %d %d", name, got.Matches, got.DecidedEarlier, len(got.Sample))
		}
	}
	c.call(http.MethodPost, "/v1/rules/preview", map[string]any{"sender": "a", "category": "info", "action": "keep"}, http.StatusBadRequest, nil)
	if got := c.rules(); len(got) != 1 {
		t.Errorf("a preview stored a rule: %v", got)
	}
}

// What the mailbox cannot carry out is not proposed. The category still holds.
func TestRulesWithoutWhatTheyNeed(t *testing.T) {
	t.Parallel()
	for name, mail := range map[string]mailstub.Options{"without MOVE": {NoMove: true}, "without an archive folder": {NoArchive: true}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, options{mail: mail})
			c := e.signIn(ada)
			c.rule(map[string]any{"subject": "News", "category": "newsletter", "action": "archive"})
			e.deliver("n", "News", "x")
			c.connectMailbox()
			e.drain()
			if got := look(c.messages()["News"]); got != "ruled newsletter" {
				t.Errorf("%q", got)
			}
		})
	}
}

// A rule never deletes, so it cannot name the trash as its folder.
func TestRuleCannotMoveToTheTrash(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	c := e.signIn(ada)
	box := c.connectMailbox()
	input := map[string]any{"subject": "s", "category": "info", "action": "move", "target_folder": mailstub.Trash, "mailbox_id": box.Id, "place": "last"}
	c.call(http.MethodPost, "/v1/rules", input, http.StatusBadRequest, nil)
	if got := c.rules(); len(got) != 0 {
		t.Errorf("rules: %v", got)
	}
	rule := c.rule(map[string]any{"subject": "s", "action": "move", "target_folder": "Invoices", "mailbox_id": box.Id})
	c.call(http.MethodPut, "/v1/rules/"+rule.Id.String(), input, http.StatusBadRequest, nil)
	if got := c.rules(); len(got) != 1 || *got[0].TargetFolder != "Invoices" {
		t.Errorf("rules: %v", got)
	}
}

// decideFive delivers five mails of one sender and confirms or dismisses what is proposed.
func (c *browser) decideFive(run string, confirm bool) {
	c.e.t.Helper()
	for i := range 5 {
		c.e.deliver(fmt.Sprintf("%s-%d", run, i), fmt.Sprintf("Weekly %s %d", run, i), "x")
	}
	c.e.sync()
	var ids []uuid.UUID
	for subject, m := range c.messages() {
		if strings.HasPrefix(subject, "Weekly "+run) && m.Action != nil {
			ids = append(ids, m.Action.Id)
		}
	}
	if len(ids) != 5 {
		c.e.t.Fatalf("%d proposals", len(ids))
	}
	if confirm {
		c.confirm(ids...)
	} else {
		c.call(http.MethodPost, "/v1/actions/dismiss", map[string]any{"ids": ids}, http.StatusOK, nil)
	}
	c.e.drain()
}

func TestSuggestedRules(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	c := e.signIn(ada)
	// Before the clock moves: the provider of the sign-in has the real time.
	other := e.signIn(grace)
	box := c.connectMailbox()
	e.drain()
	c.decideFive("a", true)
	got := c.suggestions()
	if len(got) != 1 || len(got[0].Decisions) != 5 {
		t.Fatalf("suggestions: %+v", got)
	}
	rule := got[0].Rule
	if *rule.Sender != "sender@example.net" || rule.Action != gen.RuleActionArchive || rule.Category != gen.CategoryInfo ||
		*rule.MailboxId != box.Id || rule.Place != gen.First {
		t.Errorf("rule: %+v", rule)
	}
	var added gen.Rule
	c.call(http.MethodPost, "/v1/rules", rule, http.StatusCreated, &added)
	if got := c.suggestions(); len(got) != 0 {
		t.Errorf("after accepting: %+v", got)
	}

	// Five dismissals of the proposals of the rule suggest to leave the mail in the inbox.
	c.decideFive("b", false)
	got = c.suggestions()
	if len(got) != 1 || got[0].Rule.Action != gen.RuleActionKeep {
		t.Fatalf("after dismissing: %+v", got)
	}
	dismiss := "/v1/rule-suggestions/" + got[0].Id + "/dismiss"
	other.call(http.MethodPost, dismiss, nil, http.StatusNotFound, nil)
	c.call(http.MethodPost, dismiss, nil, http.StatusNoContent, nil)
	c.call(http.MethodPost, dismiss, nil, http.StatusNotFound, nil)
	c.decideFive("c", false)
	if got := c.suggestions(); len(got) != 0 {
		t.Errorf("a refused suggestion came back: %+v", got)
	}
}

// The mail goes after 90 days. The rule the person wrote stays.
func TestRulesOutliveTheMail(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	c := e.signIn(ada)
	c.rule(map[string]any{"sender": "sender@example.net", "action": "archive"})
	e.deliver("1", "One", "x")
	c.connectMailbox()
	e.drain()
	e.clock.Advance(91 * 24 * time.Hour)
	if err := e.worker.DeleteOld(t.Context()); err != nil {
		t.Fatal(err)
	}
	if n := e.count("SELECT count(*) FROM messages"); n != 0 {
		t.Fatalf("%d messages", n)
	}
	e.deliver("2", "Two", "x")
	e.sync()
	if got := look(c.messages()["Two"]); got != "ruled info rule archive" {
		t.Errorf("%q", got)
	}
}

func TestRulesBelongToOnePerson(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	c, other := e.signIn(ada), e.signIn(grace)
	box := c.connectMailbox()
	rule := c.rule(map[string]any{"subject": "secret-condition", "action": "move", "target_folder": "Secret-Folder", "mailbox_id": box.Id})
	input := map[string]any{"subject": "s", "category": "info", "action": "keep"}
	id := "/v1/rules/" + rule.Id.String()
	other.call(http.MethodPut, id, input, http.StatusNotFound, nil)
	other.call(http.MethodDelete, id, nil, http.StatusNotFound, nil)
	other.call(http.MethodPost, id+"/move", map[string]any{"index": 0}, http.StatusNotFound, nil)
	if got := other.rules(); len(got) != 0 {
		t.Errorf("rules of another person: %v", got)
	}
	input["mailbox_id"], input["place"] = box.Id, "last"
	other.call(http.MethodPost, "/v1/rules", input, http.StatusNotFound, nil)
	other.call(http.MethodPost, "/v1/rules/preview", input, http.StatusNotFound, nil)
	other.call(http.MethodPost, "/v1/mailboxes/"+box.Id.String()+"/folders", map[string]any{"name": "x"}, http.StatusNotFound, nil)
	input["rule_id"] = rule.Id
	delete(input, "mailbox_id")
	other.call(http.MethodPost, "/v1/rules/preview", input, http.StatusNotFound, nil)

	for i := 1; i < 200; i++ {
		c.rule(map[string]any{"subject": fmt.Sprint(i)})
	}
	var problem gen.Problem
	c.call(http.MethodPost, "/v1/rules", map[string]any{"subject": "x", "category": "info", "action": "keep", "place": "first"}, http.StatusConflict, &problem)
	if problem.Code != gen.ProblemCodeRuleLimit {
		t.Errorf("%+v", problem)
	}

	if _, err := e.admin.Exec(t.Context(), `INSERT INTO refused_suggestions (id, user_id, mailbox_id, fingerprint)
		SELECT gen_random_uuid(), user_id, id, sha256('x') FROM mailboxes`); err != nil {
		t.Fatal(err)
	}
	logs := e.logs.String()
	for _, value := range []string{"secret-condition", "Secret-Folder", mailUser, "sender@example.net"} {
		if strings.Contains(logs, value) {
			t.Errorf("the logs hold %q", value)
		}
	}
	c.call(http.MethodDelete, "/v1/me", nil, http.StatusNoContent, nil)
	for _, table := range []string{"rules", "refused_suggestions"} {
		if n := e.count("SELECT count(*) FROM " + table); n != 0 {
			t.Errorf("%s: %d rows", table, n)
		}
	}
}

// The web app has an origin of its own. A browser asks before it changes a rule.
func TestRuleChangeFromTheWebApp(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	r := httptest.NewRequestWithContext(t.Context(), http.MethodOptions, apiURL+"/v1/rules/"+uuid.NewString(), nil)
	r.Header.Set("Origin", appURL)
	r.Header.Set("Access-Control-Request-Method", http.MethodPut)
	if got := e.do(r).Header().Get("Access-Control-Allow-Methods"); !strings.Contains(got, http.MethodPut) {
		t.Errorf("allowed methods: %q", got)
	}
}
