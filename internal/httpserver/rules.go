// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"context"
	"encoding/hex"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/mail-manager/internal/api/gen"
	"github.com/ostendorf-cloud/mail-manager/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/mail-manager/internal/events"
	"github.com/ostendorf-cloud/mail-manager/internal/mailbox"
	"github.com/ostendorf-cloud/mail-manager/internal/rules"
	"github.com/ostendorf-cloud/mail-manager/internal/worker"
)

const (
	// maxPreviewMessages is far above the mail of one person in worker.RuleWindow.
	maxPreviewMessages = 50000
	previewSample      = 5
)

func value[T ~string](p *T) string {
	if p == nil {
		return ""
	}
	return string(*p)
}

// ruleFrom checks a rule of a request.
func ruleFrom(in gen.RuleInput) (rules.Rule, error) {
	r := rules.Rule{
		Conditions: rules.Conditions{
			Sender: value(in.Sender), Recipient: value(in.Recipient), Subject: value(in.Subject), ListID: value(in.ListId),
			GithubOwner: value(in.GithubOwner), GithubRepository: value(in.GithubRepository),
			GithubReason: value(in.GithubReason), GithubKind: value(in.GithubKind),
		},
		Category: string(in.Category), Action: string(in.Action), Folder: value(in.TargetFolder),
	}
	if in.MailboxId != nil {
		r.MailboxID = *in.MailboxId
	}
	r.Notify = in.Notify != nil && *in.Notify
	if in.AlsoMarkRead != nil {
		r.AlsoMarkRead = *in.AlsoMarkRead
	}
	r, err := rules.Normalize(r)
	var wrong rules.Invalid
	if errors.As(err, &wrong) {
		return rules.Rule{}, invalid(string(wrong))
	}
	return r, err
}

func nullable(id uuid.UUID) *uuid.UUID {
	if id == uuid.Nil {
		return nil
	}
	return &id
}

func toRuleInput(r rules.Rule) gen.RuleInput {
	out := gen.RuleInput{
		MailboxId: nullable(r.MailboxID), Sender: optional(r.Sender), Recipient: optional(r.Recipient), Subject: optional(r.Subject),
		ListId: optional(r.ListID), GithubOwner: optional(r.GithubOwner), GithubRepository: optional(r.GithubRepository),
		GithubReason: optional(r.GithubReason), Category: gen.Category(r.Category), Action: gen.RuleAction(r.Action),
		TargetFolder: optional(r.Folder),
	}
	if r.GithubKind != "" {
		kind := gen.GitHubKind(r.GithubKind)
		out.GithubKind = &kind
	}
	if r.Notify {
		out.Notify = &r.Notify
	}
	if r.AlsoMarkRead {
		out.AlsoMarkRead = &r.AlsoMarkRead
	}
	return out
}

// toRule is a rule of the API. waiting is the number of mails that wait for a held rule.
func toRule(r rules.Rule, waiting int) gen.Rule {
	in := toRuleInput(r)
	out := gen.Rule{
		Id: r.ID, MailboxId: in.MailboxId, Sender: in.Sender, Recipient: in.Recipient, Subject: in.Subject, ListId: in.ListId,
		GithubOwner: in.GithubOwner, GithubRepository: in.GithubRepository, GithubReason: in.GithubReason,
		GithubKind: in.GithubKind, Category: in.Category, Action: in.Action, TargetFolder: in.TargetFolder, Notify: in.Notify,
		AlsoMarkRead: in.AlsoMarkRead, Automatic: r.Automatic,
	}
	if r.Held {
		out.HeldCount = &waiting
	}
	return out
}

// ruleList reads the rules as the API shows them.
func (a *api) ruleList(ctx context.Context) (gen.RuleList, error) {
	out := gen.RuleList{Items: []gen.Rule{}}
	err := a.tx(ctx, func(q *sqlcgen.Queries) error {
		sorting, err := worker.LoadRules(ctx, q, a.user(ctx))
		if err != nil {
			return err
		}
		held, err := q.CountHeld(ctx, a.user(ctx))
		if err != nil {
			return err
		}
		waiting := map[uuid.UUID]int{}
		for _, h := range held {
			if h.RuleID != nil {
				waiting[*h.RuleID] = int(h.Total)
			}
		}
		for _, r := range sorting {
			out.Items = append(out.Items, toRule(r, waiting[r.ID]))
		}
		return nil
	})
	return out, err
}

// ownMailbox answers 404 for a mailbox that is not one of the person.
func (a *api) ownMailbox(ctx context.Context, q *sqlcgen.Queries, id uuid.UUID) error {
	if id == uuid.Nil {
		return nil
	}
	_, err := q.GetMailbox(ctx, sqlcgen.GetMailboxParams{UserID: a.user(ctx), ID: id})
	return found(err)
}

func indexOf(sorting []rules.Rule, id uuid.UUID) (int, error) {
	i := slices.IndexFunc(sorting, func(r rules.Rule) bool { return r.ID == id })
	if i < 0 {
		return 0, errNotFound
	}
	return i, nil
}

// notTrash refuses a rule that moves mail to the trash, because a rule never deletes. Only the
// server knows which folder that is, so this runs before the transaction of the change.
func (a *api) notTrash(ctx context.Context, rule rules.Rule) error {
	if rule.Action != rules.Move {
		return nil
	}
	box, err := a.mailbox(ctx, rule.MailboxID)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, liveTimeout)
	defer cancel()
	session, err := a.live(ctx, box)
	if err != nil {
		return err
	}
	defer session.Close()
	folders, err := session.Folders()
	if err != nil {
		return mailError(err)
	}
	if slices.ContainsFunc(folders, func(f mailbox.Folder) bool { return f.Trash && f.Name == rule.Folder }) {
		return invalid("A rule cannot move mail to the trash.")
	}
	return nil
}

// changeRules runs one change of the rules. It locks the person, lets change store it, numbers the
// positions again and applies the new rules to the stored mail. change gets the rules as they are
// and returns them as they will be. after runs when the mail is up to date.
func (a *api) changeRules(ctx context.Context, change func(q *sqlcgen.Queries, before []rules.Rule) ([]rules.Rule, error),
	after func(q *sqlcgen.Queries) error,
) error {
	user := a.user(ctx)
	err := a.tx(ctx, func(q *sqlcgen.Queries) error {
		if err := q.LockUser(ctx, user); err != nil {
			return err
		}
		// What waits without a click is looked at again, like every proposal.
		requeued, err := q.RequeueAutomatic(ctx, sqlcgen.RequeueAutomaticParams{UserID: user, Now: a.s.Now()})
		if err != nil {
			return err
		}
		// A count is of the rules as they were.
		if _, err := q.DeleteUnconfirmedRuns(ctx, sqlcgen.DeleteUnconfirmedRunsParams{UserID: user}); err != nil {
			return err
		}
		before, err := worker.LoadRules(ctx, q, user)
		if err != nil {
			return err
		}
		sorting, err := change(q, before)
		if err != nil {
			return err
		}
		if err := worker.ReapplyRules(ctx, q, user, a.s.Now(), before, sorting); err != nil {
			return err
		}
		// What did not change was counted against the limit or answered by the person before, so
		// it does not wait for the next look to count it again.
		if err := q.ConfirmRequeued(ctx, sqlcgen.ConfirmRequeuedParams{UserID: user, Ids: requeued}); err != nil {
			return err
		}
		if after != nil {
			if err := after(q); err != nil {
				return err
			}
		}
		// A change can take the last waiting mail from a held rule.
		if err := q.EndEmptyHolds(ctx, user); err != nil {
			return err
		}
		ids := make([]uuid.UUID, 0, len(sorting))
		for _, r := range sorting {
			ids = append(ids, r.ID)
		}
		return q.NumberRules(ctx, sqlcgen.NumberRulesParams{UserID: user, Ids: ids})
	})
	if err == nil {
		a.publish(ctx, events.Messages)
	}
	return err
}

// ListRules implements gen.StrictServerInterface.
func (a *api) ListRules(ctx context.Context, _ gen.ListRulesRequestObject) (gen.ListRulesResponseObject, error) {
	out, err := a.ruleList(ctx)
	if err != nil {
		return nil, err
	}
	return gen.ListRules200JSONResponse(out), nil
}

// CreateRule implements gen.StrictServerInterface.
func (a *api) CreateRule(ctx context.Context, r gen.CreateRuleRequestObject) (gen.CreateRuleResponseObject, error) {
	b := r.Body
	rule, err := ruleFrom(gen.RuleInput{
		MailboxId: b.MailboxId, Sender: b.Sender, Recipient: b.Recipient, Subject: b.Subject, ListId: b.ListId,
		GithubOwner: b.GithubOwner, GithubRepository: b.GithubRepository, GithubReason: b.GithubReason,
		GithubKind: b.GithubKind, Category: b.Category, Action: b.Action, TargetFolder: b.TargetFolder, Notify: b.Notify, AlsoMarkRead: b.AlsoMarkRead,
	})
	if err != nil {
		return nil, err
	}
	if b.Place != gen.First && b.Place != gen.Last {
		return nil, invalid("The place is first or last.")
	}
	if err := a.notTrash(ctx, rule); err != nil {
		return nil, err
	}
	rule.ID = uuid.Must(uuid.NewV7())
	err = a.changeRules(ctx, func(q *sqlcgen.Queries, before []rules.Rule) ([]rules.Rule, error) {
		if len(before) >= rules.Limit {
			return nil, refuse(http.StatusConflict, gen.ProblemCodeRuleLimit, "A person has at most 200 rules")
		}
		if err := a.ownMailbox(ctx, q, rule.MailboxID); err != nil {
			return nil, err
		}
		if err := q.InsertRule(ctx, sqlcgen.InsertRuleParams{
			ID: rule.ID, UserID: a.user(ctx), MailboxID: nullable(rule.MailboxID), Sender: optional(rule.Sender),
			Recipient: optional(rule.Recipient), Subject: optional(rule.Subject), ListID: optional(rule.ListID),
			GithubOwner: optional(rule.GithubOwner), GithubRepository: optional(rule.GithubRepository),
			GithubReason: optional(rule.GithubReason), GithubKind: optional(rule.GithubKind),
			Category: rule.Category, Action: rule.Action, TargetFolder: optional(rule.Folder), Notify: rule.Notify, AlsoMarkRead: rule.AlsoMarkRead,
		}); err != nil {
			return nil, err
		}
		if b.Place == gen.First {
			return append([]rules.Rule{rule}, before...), nil
		}
		return append(slices.Clone(before), rule), nil
	}, nil)
	if err != nil {
		return nil, err
	}
	return gen.CreateRule201JSONResponse(toRule(rule, 0)), nil
}

// UpdateRule implements gen.StrictServerInterface.
func (a *api) UpdateRule(ctx context.Context, r gen.UpdateRuleRequestObject) (gen.UpdateRuleResponseObject, error) {
	rule, err := ruleFrom(*r.Body)
	if err != nil {
		return nil, err
	}
	if err := a.notTrash(ctx, rule); err != nil {
		return nil, err
	}
	rule.ID = r.RuleId
	err = a.changeRules(ctx, func(q *sqlcgen.Queries, before []rules.Rule) ([]rules.Rule, error) {
		i, err := indexOf(before, rule.ID)
		if err != nil {
			return nil, err
		}
		if err := a.ownMailbox(ctx, q, rule.MailboxID); err != nil {
			return nil, err
		}
		sorting := slices.Clone(before)
		sorting[i] = rule
		if err := q.DropAutomatic(ctx, sqlcgen.DropAutomaticParams{UserID: a.user(ctx), RuleID: &rule.ID}); err != nil {
			return nil, err
		}
		_, err = q.UpdateRule(ctx, sqlcgen.UpdateRuleParams{
			UserID: a.user(ctx), ID: rule.ID, MailboxID: nullable(rule.MailboxID), Sender: optional(rule.Sender),
			Recipient: optional(rule.Recipient), Subject: optional(rule.Subject), ListID: optional(rule.ListID),
			GithubOwner: optional(rule.GithubOwner), GithubRepository: optional(rule.GithubRepository),
			GithubReason: optional(rule.GithubReason), GithubKind: optional(rule.GithubKind),
			Category: rule.Category, Action: rule.Action, TargetFolder: optional(rule.Folder), Notify: rule.Notify, AlsoMarkRead: rule.AlsoMarkRead,
		})
		return sorting, err
	}, nil)
	if err != nil {
		return nil, err
	}
	return gen.UpdateRule200JSONResponse(toRule(rule, 0)), nil
}

// DeleteRule implements gen.StrictServerInterface.
func (a *api) DeleteRule(ctx context.Context, r gen.DeleteRuleRequestObject) (gen.DeleteRuleResponseObject, error) {
	err := a.changeRules(ctx, func(q *sqlcgen.Queries, before []rules.Rule) ([]rules.Rule, error) {
		i, err := indexOf(before, r.RuleId)
		if err != nil {
			return nil, err
		}
		// Before the rule is gone: the database then forgets which actions were its.
		if err := q.DropAutomatic(ctx, sqlcgen.DropAutomaticParams{UserID: a.user(ctx), RuleID: &r.RuleId}); err != nil {
			return nil, err
		}
		return slices.Delete(slices.Clone(before), i, i+1), nil
	}, func(q *sqlcgen.Queries) error {
		// After the mail: the database forgets which mail the rule decided.
		_, err := q.DeleteRule(ctx, sqlcgen.DeleteRuleParams{UserID: a.user(ctx), ID: r.RuleId})
		return err
	})
	if err != nil {
		return nil, err
	}
	return gen.DeleteRule204Response{}, nil
}

// MoveRule implements gen.StrictServerInterface.
func (a *api) MoveRule(ctx context.Context, r gen.MoveRuleRequestObject) (gen.MoveRuleResponseObject, error) {
	err := a.changeRules(ctx, func(_ *sqlcgen.Queries, before []rules.Rule) ([]rules.Rule, error) {
		i, err := indexOf(before, r.RuleId)
		if err != nil {
			return nil, err
		}
		if r.Body.Index < 0 || r.Body.Index >= len(before) {
			return nil, invalid("The place is not in the list.")
		}
		return slices.Insert(slices.Delete(slices.Clone(before), i, i+1), r.Body.Index, before[i]), nil
	}, nil)
	if err != nil {
		return nil, err
	}
	out, err := a.ruleList(ctx)
	if err != nil {
		return nil, err
	}
	return gen.MoveRule200JSONResponse(out), nil
}

// PreviewRule implements gen.StrictServerInterface. It stores nothing.
func (a *api) PreviewRule(ctx context.Context, r gen.PreviewRuleRequestObject) (gen.PreviewRuleResponseObject, error) {
	b := r.Body
	rule, err := ruleFrom(gen.RuleInput{
		MailboxId: b.MailboxId, Sender: b.Sender, Recipient: b.Recipient, Subject: b.Subject, ListId: b.ListId,
		GithubOwner: b.GithubOwner, GithubRepository: b.GithubRepository, GithubReason: b.GithubReason,
		GithubKind: b.GithubKind, Category: b.Category, Action: b.Action, TargetFolder: b.TargetFolder, Notify: b.Notify, AlsoMarkRead: b.AlsoMarkRead,
	})
	if err != nil {
		return nil, err
	}
	if b.RuleId == nil && (b.Place == nil || (*b.Place != gen.First && *b.Place != gen.Last)) {
		return nil, invalid("Send the place of a new rule or the id of a rule.")
	}
	out := gen.PreviewRule200JSONResponse{Sample: []gen.PreviewMessage{}}
	user := a.user(ctx)
	err = a.tx(ctx, func(q *sqlcgen.Queries) error {
		if err := a.ownMailbox(ctx, q, rule.MailboxID); err != nil {
			return err
		}
		sorting, err := worker.LoadRules(ctx, q, user)
		if err != nil {
			return err
		}
		// The rules that come before this one.
		at := 0
		switch {
		case b.RuleId != nil:
			if at, err = indexOf(sorting, *b.RuleId); err != nil {
				return err
			}
		case *b.Place == gen.Last:
			at = len(sorting)
		}
		messages, err := q.ListPreviewMessages(ctx, sqlcgen.ListPreviewMessagesParams{
			UserID: user, Since: a.s.Now().Add(-worker.RuleWindow), MaxRows: maxPreviewMessages,
		})
		if err != nil {
			return err
		}
		for _, m := range messages {
			mail := rules.Mail{
				MailboxID: m.MailboxID, SenderAddress: m.SenderAddress, Recipients: m.Recipients, Subject: m.Subject,
				ListID: m.ListID, GithubReason: m.GithubReason, GithubKind: m.GithubKind,
			}
			if _, ok := rules.Match([]rules.Rule{rule}, mail); !ok {
				continue
			}
			out.Matches++
			if _, ok := rules.Match(sorting[:at], mail); ok {
				out.DecidedEarlier++
			}
			if len(out.Sample) < previewSample {
				out.Sample = append(out.Sample, gen.PreviewMessage{
					Id: m.ID, SenderName: m.SenderName, SenderAddress: m.SenderAddress, Subject: m.Subject, ReceivedAt: m.ReceivedAt,
				})
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// suggestions works out the suggested rules from the decisions.
func (a *api) suggestions(ctx context.Context, q *sqlcgen.Queries) ([]rules.Suggestion, error) {
	user := a.user(ctx)
	decided, err := q.ListDecisions(ctx, user)
	if err != nil || len(decided) == 0 {
		return nil, err
	}
	ids := make([]uuid.UUID, 0, len(decided))
	for _, d := range decided {
		ids = append(ids, d.ID)
	}
	messages, err := q.ListSuggestionMessages(ctx, sqlcgen.ListSuggestionMessagesParams{UserID: user, Ids: ids})
	if err != nil {
		return nil, err
	}
	byID := map[uuid.UUID]sqlcgen.ListSuggestionMessagesRow{}
	for _, m := range messages {
		byID[m.ID] = m
	}
	decisions := make([]rules.Decision, 0, len(decided))
	for _, d := range decided {
		m, ok := byID[d.ID]
		if !ok {
			continue
		}
		decision := rules.Decision{
			Mail: rules.Mail{
				MailboxID: m.MailboxID, SenderAddress: m.SenderAddress, Recipients: m.Recipients, Subject: m.Subject,
				ListID: m.ListID, GithubReason: m.GithubReason, GithubKind: m.GithubKind,
			},
			MessageID: m.ID, SenderName: m.SenderName, Action: d.Action, Folder: d.Folder, DecidedAt: d.DecidedAt,
		}
		if m.Category != nil {
			decision.Category = *m.Category
		}
		decisions = append(decisions, decision)
	}
	sorting, err := worker.LoadRules(ctx, q, user)
	if err != nil {
		return nil, err
	}
	refused, err := q.ListRefusedSuggestions(ctx, user)
	if err != nil {
		return nil, err
	}
	return rules.Suggest(decisions, sorting, refused), nil
}

// suggested is a suggestion as a rule to create. It goes first, so it wins over the rule it differs
// from.
func suggested(r rules.Rule) gen.RuleCreate {
	in := toRuleInput(r)
	return gen.RuleCreate{
		MailboxId: in.MailboxId, Sender: in.Sender, Recipient: in.Recipient, Subject: in.Subject, ListId: in.ListId,
		GithubOwner: in.GithubOwner, GithubRepository: in.GithubRepository, GithubReason: in.GithubReason,
		GithubKind: in.GithubKind, Category: in.Category, Action: in.Action, TargetFolder: in.TargetFolder, Place: gen.First,
	}
}

// ListRuleSuggestions implements gen.StrictServerInterface.
func (a *api) ListRuleSuggestions(ctx context.Context, _ gen.ListRuleSuggestionsRequestObject) (gen.ListRuleSuggestionsResponseObject, error) {
	var found []rules.Suggestion
	if err := a.tx(ctx, func(q *sqlcgen.Queries) error {
		var err error
		found, err = a.suggestions(ctx, q)
		return err
	}); err != nil {
		return nil, err
	}
	out := gen.ListRuleSuggestions200JSONResponse{Items: []gen.RuleSuggestion{}}
	for _, s := range found {
		item := gen.RuleSuggestion{Id: hex.EncodeToString(s.Fingerprint), Rule: suggested(s.Rule), Decisions: []gen.RuleDecision{}}
		for _, d := range s.Decisions {
			item.Decisions = append(item.Decisions, gen.RuleDecision{
				MessageId: d.MessageID, SenderName: d.SenderName, SenderAddress: d.SenderAddress, Subject: d.Subject,
				DecidedAt: d.DecidedAt, Action: gen.RuleAction(d.Action),
			})
		}
		out.Items = append(out.Items, item)
	}
	return out, nil
}

// DismissRuleSuggestion implements gen.StrictServerInterface.
func (a *api) DismissRuleSuggestion(ctx context.Context, r gen.DismissRuleSuggestionRequestObject) (gen.DismissRuleSuggestionResponseObject, error) {
	user := a.user(ctx)
	err := a.tx(ctx, func(q *sqlcgen.Queries) error {
		if err := q.LockUser(ctx, user); err != nil {
			return err
		}
		found, err := a.suggestions(ctx, q)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(found, func(s rules.Suggestion) bool { return hex.EncodeToString(s.Fingerprint) == r.SuggestionId })
		if i < 0 {
			return errNotFound
		}
		return q.InsertRefusedSuggestion(ctx, sqlcgen.InsertRefusedSuggestionParams{
			ID: uuid.Must(uuid.NewV7()), UserID: user, MailboxID: found[i].Rule.MailboxID, Fingerprint: found[i].Fingerprint,
		})
	})
	if err != nil {
		return nil, err
	}
	a.publish(ctx, events.Messages)
	return gen.DismissRuleSuggestion204Response{}, nil
}

// CreateFolder implements gen.StrictServerInterface.
func (a *api) CreateFolder(ctx context.Context, r gen.CreateFolderRequestObject) (gen.CreateFolderResponseObject, error) {
	box, err := a.mailbox(ctx, r.MailboxId)
	if err != nil {
		return nil, err
	}
	parent := value(r.Body.Parent)
	if len([]rune(parent)) > 500 {
		return nil, invalid("The folder cannot be used.")
	}
	ctx, cancel := context.WithTimeout(ctx, liveTimeout)
	defer cancel()
	session, err := a.live(ctx, box)
	if err != nil {
		return nil, err
	}
	defer session.Close()
	name, err := session.CreateFolder(parent, strings.TrimSpace(r.Body.Name))
	if errors.Is(err, mailbox.ErrFolderName) {
		return nil, invalid("The folder cannot be created with this name.")
	}
	if err != nil {
		return nil, mailError(err)
	}
	return gen.CreateFolder201JSONResponse{Name: name}, nil
}
