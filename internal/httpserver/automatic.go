// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"context"
	"net/http"
	"slices"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/mail-manager/internal/api/gen"
	"github.com/ostendorf-cloud/mail-manager/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/mail-manager/internal/events"
	"github.com/ostendorf-cloud/mail-manager/internal/mailbox"
	"github.com/ostendorf-cloud/mail-manager/internal/rules"
	"github.com/ostendorf-cloud/mail-manager/internal/worker"
)

// effectSample is the most mails the preview of a switch lists.
const effectSample = 100

var errFolderNotAllowed = refuse(http.StatusConflict, gen.ProblemCodeFolderNotAllowed, "A rule cannot move mail to the trash or to junk")

// ownRule reads the rules of the person and the one with the id.
func (a *api) ownRule(ctx context.Context, q *sqlcgen.Queries, id uuid.UUID) ([]rules.Rule, rules.Rule, error) {
	sorting, err := worker.LoadRules(ctx, q, a.user(ctx))
	if err != nil {
		return nil, rules.Rule{}, err
	}
	i, err := indexOf(sorting, id)
	if err != nil {
		return nil, rules.Rule{}, err
	}
	return sorting, sorting[i], nil
}

func (a *api) rule(ctx context.Context, id uuid.UUID) (rules.Rule, error) {
	var rule rules.Rule
	err := a.tx(ctx, func(q *sqlcgen.Queries) error {
		var err error
		_, rule, err = a.ownRule(ctx, q, id)
		return err
	})
	return rule, err
}

// ruleAnswer is the rule with the id as the list shows it.
func (a *api) ruleAnswer(ctx context.Context, id uuid.UUID) (gen.Rule, error) {
	list, err := a.ruleList(ctx)
	if err != nil {
		return gen.Rule{}, err
	}
	i := slices.IndexFunc(list.Items, func(r gen.Rule) bool { return r.Id == id })
	if i < 0 {
		return gen.Rule{}, errNotFound
	}
	return list.Items[i], nil
}

// allowedTarget asks the server of the mailbox whether the folder may get mail without a click.
func (a *api) allowedTarget(ctx context.Context, box sqlcgen.Mailbox, folder string) error {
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
	if mailbox.TrashOrJunk(folders, folder) {
		return errFolderNotAllowed
	}
	return nil
}

// allowedTargets checks every folder a rule would move to. Right before mail moves the worker
// checks again, so a mailbox that does not work now is left to that.
func (a *api) allowedTargets(ctx context.Context, rule rules.Rule) error {
	switch rule.Action {
	case rules.Move:
		box, err := a.mailbox(ctx, rule.MailboxID)
		if err != nil {
			return err
		}
		return a.allowedTarget(ctx, box, rule.Folder)
	case rules.Archive:
		var boxes []sqlcgen.Mailbox
		if err := a.tx(ctx, func(q *sqlcgen.Queries) error {
			var err error
			boxes, err = q.ListMailboxes(ctx, a.user(ctx))
			return err
		}); err != nil {
			return err
		}
		for _, box := range boxes {
			if (rule.MailboxID != uuid.Nil && box.ID != rule.MailboxID) || box.ArchiveFolder == nil || box.State != "active" {
				continue
			}
			if err := a.allowedTarget(ctx, box, *box.ArchiveFolder); err != nil {
				return err
			}
		}
	}
	return nil
}

// SwitchRuleOn implements gen.StrictServerInterface.
func (a *api) SwitchRuleOn(ctx context.Context, r gen.SwitchRuleOnRequestObject) (gen.SwitchRuleOnResponseObject, error) {
	rule, err := a.rule(ctx, r.RuleId)
	if err != nil {
		return nil, err
	}
	if rule.Action == rules.Keep {
		return nil, invalid("A rule that leaves mail in the inbox has nothing to do by itself.")
	}
	if !rule.Automatic {
		if err := a.allowedTargets(ctx, rule); err != nil {
			return nil, err
		}
		user := a.user(ctx)
		if err := a.tx(ctx, func(q *sqlcgen.Queries) error {
			if err := q.LockUser(ctx, user); err != nil {
				return err
			}
			_, now, err := a.ownRule(ctx, q, rule.ID)
			if err != nil {
				return err
			}
			// The folder that was checked is the one that is switched on.
			if now.Action != rule.Action || now.Folder != rule.Folder || now.MailboxID != rule.MailboxID {
				return invalid("The rule changed. Try again.")
			}
			return q.SwitchRuleOn(ctx, sqlcgen.SwitchRuleOnParams{UserID: user, ID: rule.ID})
		}); err != nil {
			return nil, err
		}
	}
	out, err := a.ruleAnswer(ctx, rule.ID)
	if err != nil {
		return nil, err
	}
	return gen.SwitchRuleOn200JSONResponse(out), nil
}

// answerRule changes one rule without changing what it matches.
func (a *api) answerRule(ctx context.Context, id uuid.UUID, apply func(q *sqlcgen.Queries, rule rules.Rule) error) (gen.Rule, error) {
	user := a.user(ctx)
	if err := a.tx(ctx, func(q *sqlcgen.Queries) error {
		if err := q.LockUser(ctx, user); err != nil {
			return err
		}
		_, rule, err := a.ownRule(ctx, q, id)
		if err != nil {
			return err
		}
		return apply(q, rule)
	}); err != nil {
		return gen.Rule{}, err
	}
	a.publish(ctx, events.Messages)
	return a.ruleAnswer(ctx, id)
}

// SwitchRuleOff implements gen.StrictServerInterface.
func (a *api) SwitchRuleOff(ctx context.Context, r gen.SwitchRuleOffRequestObject) (gen.SwitchRuleOffResponseObject, error) {
	user := a.user(ctx)
	out, err := a.answerRule(ctx, r.RuleId, func(q *sqlcgen.Queries, rule rules.Rule) error {
		if _, err := q.RequeueAutomatic(ctx, sqlcgen.RequeueAutomaticParams{UserID: user, Now: a.s.Now(), RuleID: &rule.ID}); err != nil {
			return err
		}
		if err := q.DropAutomatic(ctx, sqlcgen.DropAutomaticParams{UserID: user, RuleID: &rule.ID}); err != nil {
			return err
		}
		return q.SwitchRuleOff(ctx, sqlcgen.SwitchRuleOffParams{UserID: user, ID: rule.ID})
	})
	if err != nil {
		return nil, err
	}
	return gen.SwitchRuleOff200JSONResponse(out), nil
}

// ContinueRule implements gen.StrictServerInterface.
func (a *api) ContinueRule(ctx context.Context, r gen.ContinueRuleRequestObject) (gen.ContinueRuleResponseObject, error) {
	user := a.user(ctx)
	out, err := a.answerRule(ctx, r.RuleId, func(q *sqlcgen.Queries, rule rules.Rule) error {
		released, err := q.ReleaseRule(ctx, sqlcgen.ReleaseRuleParams{UserID: user, ID: rule.ID})
		if err != nil || released == 0 {
			return err
		}
		return q.ConfirmAutomatic(ctx, sqlcgen.ConfirmAutomaticParams{UserID: user, RuleID: &rule.ID})
	})
	if err != nil {
		return nil, err
	}
	return gen.ContinueRule200JSONResponse(out), nil
}

// PreviewRuleSwitch implements gen.StrictServerInterface.
func (a *api) PreviewRuleSwitch(ctx context.Context, r gen.PreviewRuleSwitchRequestObject) (gen.PreviewRuleSwitchResponseObject, error) {
	out := gen.PreviewRuleSwitch200JSONResponse{Items: []gen.PreviewMessage{}}
	err := a.tx(ctx, func(q *sqlcgen.Queries) error {
		sorting, rule, err := a.ownRule(ctx, q, r.RuleId)
		if err != nil {
			return err
		}
		messages, err := q.ListDecidedMessages(ctx, sqlcgen.ListDecidedMessagesParams{
			UserID: a.user(ctx), Since: a.s.Now().Add(-worker.RuleWindow), MaxRows: maxPreviewMessages,
		})
		if err != nil {
			return err
		}
		for _, m := range messages {
			first, ok := rules.Match(sorting, rules.Mail{
				MailboxID: m.MailboxID, SenderAddress: m.SenderAddress, Recipients: m.Recipients, Subject: m.Subject,
				ListID: m.ListID, GithubReason: m.GithubReason, GithubKind: m.GithubKind,
			})
			if !ok || first.ID != rule.ID {
				continue
			}
			out.Matches++
			if len(out.Items) < effectSample {
				out.Items = append(out.Items, gen.PreviewMessage{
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
