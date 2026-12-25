// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/mail-manager/internal/api/gen"
	"github.com/ostendorf-cloud/mail-manager/internal/db"
	"github.com/ostendorf-cloud/mail-manager/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/mail-manager/internal/events"
	"github.com/ostendorf-cloud/mail-manager/internal/mailbox"
	"github.com/ostendorf-cloud/mail-manager/internal/rules"
)

var errRunOpen = refuse(http.StatusConflict, gen.ProblemCodeRunOpen, "A run of this mailbox is not done yet")

func toRun(r sqlcgen.GetRunRow) gen.RuleRun {
	out := gen.RuleRun{
		Id: r.ID, MailboxId: r.MailboxID, RuleId: r.RuleID, Kind: gen.ActionKind(r.Kind), TargetFolder: r.TargetFolder,
		AlsoMarkRead: r.AlsoMarkRead, State: gen.RuleRunState(r.State), ReadCount: int(r.ReadCount), InboxCount: int(r.InboxCount),
		TotalCount: int(r.TotalCount), ProcessedCount: int(r.ProcessedCount), SkippedCount: int(r.SkippedCount),
		UndoneCount: int(r.UndoneCount), LostCount: int(r.LostCount), UndoableCount: int(r.UndoableCount), CreatedAt: r.CreatedAt, FinishedAt: r.FinishedAt,
		ErrorCode: r.ErrorCode,
	}
	if r.UndoState != nil {
		state := gen.RuleRunUndoState(*r.UndoState)
		out.UndoState = &state
	}
	return out
}

func (a *api) run(ctx context.Context, q *sqlcgen.Queries, id uuid.UUID) (sqlcgen.GetRunRow, error) {
	r, err := q.GetRun(ctx, sqlcgen.GetRunParams{UserID: a.user(ctx), ID: id})
	return r, found(err)
}

// CreateRuleRun implements gen.StrictServerInterface. It changes nothing in the mailbox.
func (a *api) CreateRuleRun(ctx context.Context, r gen.CreateRuleRunRequestObject) (gen.CreateRuleRunResponseObject, error) {
	rule, err := a.rule(ctx, r.RuleId)
	if err != nil {
		return nil, err
	}
	box, err := a.mailbox(ctx, r.Body.MailboxId)
	if err != nil {
		return nil, err
	}
	switch {
	case rule.Action == rules.Keep:
		return nil, invalid("A rule that leaves mail in the inbox has nothing to apply.")
	case rule.MailboxID != uuid.Nil && rule.MailboxID != box.ID:
		return nil, invalid("The rule is for another mailbox.")
	case box.State != "active":
		return nil, refuse(http.StatusConflict, gen.ProblemCodeMailboxUnavailable, "Enter the password of the mailbox again")
	}
	var target *string
	switch rule.Action {
	case rules.Move:
		target = &rule.Folder
	case rules.Archive:
		if box.ArchiveFolder == nil {
			return nil, refuse(http.StatusConflict, gen.ProblemCodeArchiveUnknown, "Choose an archive folder first")
		}
		target = box.ArchiveFolder
	}
	if target != nil {
		if !box.MoveSupported {
			return nil, mailError(mailbox.ErrMoveMissing)
		}
		if err := a.allowedTarget(ctx, box, *target); err != nil {
			return nil, err
		}
	}

	user, id := a.user(ctx), uuid.Must(uuid.NewV7())
	var stored sqlcgen.GetRunRow
	err = a.tx(ctx, func(q *sqlcgen.Queries) error {
		if err := q.LockUser(ctx, user); err != nil {
			return err
		}
		_, now, err := a.ownRule(ctx, q, rule.ID)
		if err != nil {
			return err
		}
		if now.Action != rule.Action || now.Folder != rule.Folder || now.MailboxID != rule.MailboxID {
			return invalid("The rule changed. Try again.")
		}
		if _, err := q.DeleteUnconfirmedRuns(ctx, sqlcgen.DeleteUnconfirmedRunsParams{UserID: user, MailboxID: &box.ID}); err != nil {
			return err
		}
		at := a.s.Now()
		if err := q.InsertRun(ctx, sqlcgen.InsertRunParams{
			ID: id, UserID: user, MailboxID: box.ID, RuleID: &rule.ID, Kind: rule.Action, TargetFolder: target,
			AlsoMarkRead: now.AlsoMarkRead, NextRunAt: at, CreatedAt: at,
		}); err != nil {
			return err
		}
		stored, err = a.run(ctx, q, id)
		return err
	})
	if db.IsUniqueViolation(err) {
		return nil, errRunOpen
	}
	if err != nil {
		return nil, err
	}
	a.publish(ctx, events.Cleanup)
	return gen.CreateRuleRun201JSONResponse(toRun(stored)), nil
}

// ListRuleRuns implements gen.StrictServerInterface.
func (a *api) ListRuleRuns(ctx context.Context, _ gen.ListRuleRunsRequestObject) (gen.ListRuleRunsResponseObject, error) {
	out := gen.ListRuleRuns200JSONResponse{Items: []gen.RuleRun{}}
	if err := a.tx(ctx, func(q *sqlcgen.Queries) error {
		rows, err := q.ListRuns(ctx, a.user(ctx))
		for _, r := range rows {
			out.Items = append(out.Items, toRun(sqlcgen.GetRunRow(r)))
		}
		return err
	}); err != nil {
		return nil, err
	}
	return out, nil
}

// GetRuleRunSample implements gen.StrictServerInterface.
func (a *api) GetRuleRunSample(ctx context.Context, r gen.GetRuleRunSampleRequestObject) (gen.GetRuleRunSampleResponseObject, error) {
	var run sqlcgen.GetRunRow
	var uids []int64
	if err := a.tx(ctx, func(q *sqlcgen.Queries) error {
		var err error
		if run, err = a.run(ctx, q, r.RunId); err != nil {
			return err
		}
		uids, err = q.ListRunSample(ctx, sqlcgen.ListRunSampleParams{UserID: a.user(ctx), RunID: run.ID})
		return err
	}); err != nil {
		return nil, err
	}
	out := gen.GetRuleRunSample200JSONResponse{Items: []gen.CleanupSample{}}
	if len(uids) == 0 {
		return out, nil
	}
	box, err := a.mailbox(ctx, run.MailboxID)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, liveTimeout)
	defer cancel()
	session, err := a.live(ctx, box)
	if err != nil {
		return nil, err
	}
	defer session.Close()
	inbox, err := session.SelectInbox(true)
	if err == nil && int64(inbox.UIDValidity) != run.UidValidity {
		err = mailbox.ErrGone
	}
	if err != nil {
		return nil, mailError(err)
	}
	slices.Sort(uids)
	if out.Items, err = sample(session, uids); err != nil {
		return nil, err
	}
	return out, nil
}

// changeRun applies a click to a run and returns it. A run the click does not fit stays.
func (a *api) changeRun(ctx context.Context, id uuid.UUID, apply func(q *sqlcgen.Queries, run sqlcgen.GetRunRow, now time.Time) (sqlcgen.GetRunRow, error)) (gen.RuleRun, error) {
	user := a.user(ctx)
	var out sqlcgen.GetRunRow
	err := a.tx(ctx, func(q *sqlcgen.Queries) error {
		if err := q.LockUser(ctx, user); err != nil {
			return err
		}
		run, err := a.run(ctx, q, id)
		if err != nil {
			return err
		}
		out, err = apply(q, run, a.s.Now())
		return err
	})
	if db.IsUniqueViolation(err) {
		return gen.RuleRun{}, errRunOpen
	}
	if err != nil {
		return gen.RuleRun{}, err
	}
	a.publish(ctx, events.Cleanup)
	return toRun(out), nil
}

// ConfirmRuleRun implements gen.StrictServerInterface.
func (a *api) ConfirmRuleRun(ctx context.Context, r gen.ConfirmRuleRunRequestObject) (gen.ConfirmRuleRunResponseObject, error) {
	out, err := a.changeRun(ctx, r.RunId, func(q *sqlcgen.Queries, run sqlcgen.GetRunRow, now time.Time) (sqlcgen.GetRunRow, error) {
		if _, err := q.ConfirmRun(ctx, sqlcgen.ConfirmRunParams{UserID: a.user(ctx), ID: run.ID, Now: now}); err != nil {
			return run, err
		}
		return a.run(ctx, q, run.ID)
	})
	if err != nil {
		return nil, err
	}
	return gen.ConfirmRuleRun200JSONResponse(out), nil
}

// StopRuleRun implements gen.StrictServerInterface.
func (a *api) StopRuleRun(ctx context.Context, r gen.StopRuleRunRequestObject) (gen.StopRuleRunResponseObject, error) {
	out, err := a.changeRun(ctx, r.RunId, func(q *sqlcgen.Queries, run sqlcgen.GetRunRow, now time.Time) (sqlcgen.GetRunRow, error) {
		deleted, err := q.DeleteUnconfirmedRun(ctx, sqlcgen.DeleteUnconfirmedRunParams{UserID: a.user(ctx), ID: run.ID})
		if err != nil || deleted > 0 {
			run.State = "stopped"
			return run, err
		}
		if _, err := q.StopRun(ctx, sqlcgen.StopRunParams{UserID: a.user(ctx), ID: run.ID, Now: now}); err != nil {
			return run, err
		}
		return a.run(ctx, q, run.ID)
	})
	if err != nil {
		return nil, err
	}
	return gen.StopRuleRun200JSONResponse(out), nil
}

// UndoRuleRun implements gen.StrictServerInterface.
func (a *api) UndoRuleRun(ctx context.Context, r gen.UndoRuleRunRequestObject) (gen.UndoRuleRunResponseObject, error) {
	out, err := a.changeRun(ctx, r.RunId, func(q *sqlcgen.Queries, run sqlcgen.GetRunRow, now time.Time) (sqlcgen.GetRunRow, error) {
		n, err := q.StartRunUndo(ctx, sqlcgen.StartRunUndoParams{UserID: a.user(ctx), ID: run.ID, Now: now})
		if err != nil {
			return run, err
		}
		if n == 0 {
			// A turn of the run still works on it.
			if run.ConfirmedAt != nil && run.State != "running" && run.LeaseExpiresAt != nil && !run.LeaseExpiresAt.Before(now) &&
				(run.UndoState == nil || *run.UndoState == "failed") {
				return run, errRunOpen
			}
			return run, nil
		}
		if err := q.ReturnRunMails(ctx, sqlcgen.ReturnRunMailsParams{UserID: a.user(ctx), RunID: run.ID}); err != nil {
			return run, err
		}
		return a.run(ctx, q, run.ID)
	})
	if err != nil {
		return nil, err
	}
	return gen.UndoRuleRun200JSONResponse(out), nil
}
