// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"context"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/mail-manager/internal/api/gen"
	"github.com/ostendorf-cloud/mail-manager/internal/db"
	"github.com/ostendorf-cloud/mail-manager/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/mail-manager/internal/events"
	"github.com/ostendorf-cloud/mail-manager/internal/rules"
)

// ownAction checks the kind and folder of an action a person chose.
func ownAction(kind gen.ActionKind, folder *string) (*string, error) {
	switch kind {
	case gen.ActionKindArchive, gen.ActionKindMarkRead:
		if folder != nil && *folder != "" {
			return nil, invalid("Only move takes a folder.")
		}
		return nil, nil
	case gen.ActionKindMove:
		if folder == nil || *folder == "" || len([]rune(*folder)) > 500 || strings.EqualFold(*folder, "INBOX") {
			return nil, invalid("Move needs a folder.")
		}
		return folder, nil
	}
	return nil, invalid("The action is not one of the list.")
}

// abilities are what a mailbox can carry out.
func abilities(box sqlcgen.Mailbox) rules.Mailbox {
	return rules.Mailbox{Move: box.MoveSupported, Archive: box.ArchiveFolder != nil}
}

// possible says why the mailbox cannot carry out an action, or nothing.
func possible(kind string, box sqlcgen.Mailbox) gen.ResultResult {
	return gen.ResultResult(rules.Missing(kind, abilities(box)))
}

// choose confirms an action of the person for one message. It returns the action or the reason why
// there is none.
func (a *api) choose(ctx context.Context, q *sqlcgen.Queries, messageID uuid.UUID, kind string, folder *string) (uuid.UUID, gen.ResultResult, error) {
	user := a.user(ctx)
	m, err := q.GetMessage(ctx, sqlcgen.GetMessageParams{UserID: user, ID: messageID})
	if db.IsNoRows(err) {
		return uuid.Nil, gen.ResultResultNotFound, nil
	}
	if err != nil {
		return uuid.Nil, "", err
	}
	if !m.InInbox {
		return uuid.Nil, gen.ResultResultNotOpen, nil
	}
	box, err := q.GetMailbox(ctx, sqlcgen.GetMailboxParams{UserID: user, ID: m.MailboxID})
	if err != nil {
		return uuid.Nil, "", err
	}
	if reason := possible(kind, box); reason != "" {
		return uuid.Nil, reason, nil
	}
	now := a.s.Now()
	if err := q.DismissOpenProposal(ctx, sqlcgen.DismissOpenProposalParams{UserID: user, MessageID: m.ID, Now: &now}); err != nil {
		return uuid.Nil, "", err
	}
	id := uuid.Must(uuid.NewV7())
	n, err := q.InsertAction(ctx, sqlcgen.InsertActionParams{
		ID: id, UserID: user, MessageID: m.ID, Kind: kind, TargetFolder: folder, ProposedBy: "person",
		State: "confirmed", DecidedAt: &now, CreatedAt: now,
	})
	if err != nil {
		return uuid.Nil, "", err
	}
	if n == 0 {
		return uuid.Nil, gen.ResultResultActionOpen, nil
	}
	if err := q.EndEmptyHolds(ctx, user); err != nil {
		return uuid.Nil, "", err
	}
	return id, gen.ResultResultConfirmed, nil
}

// CreateAction implements gen.StrictServerInterface.
func (a *api) CreateAction(ctx context.Context, r gen.CreateActionRequestObject) (gen.CreateActionResponseObject, error) {
	folder, err := ownAction(r.Body.Kind, r.Body.TargetFolder)
	if err != nil {
		return nil, err
	}
	var id uuid.UUID
	err = a.tx(ctx, func(q *sqlcgen.Queries) error {
		var result gen.ResultResult
		var err error
		id, result, err = a.choose(ctx, q, r.MessageId, string(r.Body.Kind), folder)
		if err != nil {
			return err
		}
		switch result {
		case gen.ResultResultConfirmed:
			return nil
		case gen.ResultResultNotFound:
			return errNotFound
		case gen.ResultResultNotOpen:
			return refuse(http.StatusConflict, gen.ProblemCodeMessageGone, "The mail is no longer in the inbox")
		case gen.ResultResultMoveNotSupported:
			return refuse(http.StatusConflict, gen.ProblemCodeMoveNotSupported, "The server cannot move mail")
		case gen.ResultResultArchiveUnknown:
			return refuse(http.StatusConflict, gen.ProblemCodeArchiveUnknown, "Choose an archive folder first")
		case gen.ResultResultActionOpen, gen.ResultResultDismissed, gen.ResultResultUndoRequested:
		}
		return refuse(http.StatusConflict, gen.ProblemCodeActionOpen, "An action of this mail is not done yet")
	})
	if err != nil {
		return nil, err
	}
	a.publish(ctx, events.Messages)
	return gen.CreateAction201JSONResponse{
		Id: id, Kind: r.Body.Kind, TargetFolder: folder, ProposedBy: gen.ActionProposedByPerson, State: gen.ActionStateConfirmed,
	}, nil
}

func idsOK(n int) error {
	if n < 1 || n > 100 {
		return invalid("Send 1 to 100 ids.")
	}
	return nil
}

// CreateActions implements gen.StrictServerInterface.
func (a *api) CreateActions(ctx context.Context, r gen.CreateActionsRequestObject) (gen.CreateActionsResponseObject, error) {
	folder, err := ownAction(r.Body.Kind, r.Body.TargetFolder)
	if err != nil {
		return nil, err
	}
	if err := idsOK(len(r.Body.MessageIds)); err != nil {
		return nil, err
	}
	out := gen.CreateActions200JSONResponse{Items: []gen.Result{}}
	err = a.tx(ctx, func(q *sqlcgen.Queries) error {
		for _, id := range r.Body.MessageIds {
			_, result, err := a.choose(ctx, q, id, string(r.Body.Kind), folder)
			if err != nil {
				return err
			}
			out.Items = append(out.Items, gen.Result{Id: id, Result: result})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	a.publish(ctx, events.Messages)
	return out, nil
}

// decide confirms or dismisses one proposal.
func (a *api) decide(ctx context.Context, q *sqlcgen.Queries, id uuid.UUID, confirm bool) (gen.ResultResult, error) {
	user := a.user(ctx)
	action, err := q.GetAction(ctx, sqlcgen.GetActionParams{UserID: user, ID: id})
	if db.IsNoRows(err) {
		return gen.ResultResultNotFound, nil
	}
	if err != nil {
		return "", err
	}
	if action.State != "proposed" {
		return gen.ResultResultNotOpen, nil
	}
	now := a.s.Now()
	var n int64
	result := gen.ResultResultDismissed
	if confirm {
		m, err := q.GetMessage(ctx, sqlcgen.GetMessageParams{UserID: user, ID: action.MessageID})
		if err != nil {
			return "", err
		}
		box, err := q.GetMailbox(ctx, sqlcgen.GetMailboxParams{UserID: user, ID: m.MailboxID})
		if err != nil {
			return "", err
		}
		if reason := possible(action.Kind, box); reason != "" {
			return reason, nil
		}
		result = gen.ResultResultConfirmed
		n, err = q.ConfirmAction(ctx, sqlcgen.ConfirmActionParams{UserID: user, ID: id, Now: &now})
		if err != nil {
			return "", err
		}
	} else {
		n, err = q.DismissAction(ctx, sqlcgen.DismissActionParams{UserID: user, ID: id, Now: &now})
		if err != nil {
			return "", err
		}
	}
	if n == 0 {
		return gen.ResultResultNotOpen, nil
	}
	return result, nil
}

func (a *api) decideAll(ctx context.Context, ids []uuid.UUID, confirm bool) ([]gen.Result, error) {
	if err := idsOK(len(ids)); err != nil {
		return nil, err
	}
	results := []gen.Result{}
	err := a.tx(ctx, func(q *sqlcgen.Queries) error {
		for _, id := range ids {
			result, err := a.decide(ctx, q, id, confirm)
			if err != nil {
				return err
			}
			results = append(results, gen.Result{Id: id, Result: result})
		}
		return q.EndEmptyHolds(ctx, a.user(ctx))
	})
	if err != nil {
		return nil, err
	}
	a.publish(ctx, events.Messages)
	return results, nil
}

// ConfirmActions implements gen.StrictServerInterface.
func (a *api) ConfirmActions(ctx context.Context, r gen.ConfirmActionsRequestObject) (gen.ConfirmActionsResponseObject, error) {
	results, err := a.decideAll(ctx, r.Body.Ids, true)
	if err != nil {
		return nil, err
	}
	return gen.ConfirmActions200JSONResponse{Items: results}, nil
}

// DismissActions implements gen.StrictServerInterface.
func (a *api) DismissActions(ctx context.Context, r gen.DismissActionsRequestObject) (gen.DismissActionsResponseObject, error) {
	results, err := a.decideAll(ctx, r.Body.Ids, false)
	if err != nil {
		return nil, err
	}
	return gen.DismissActions200JSONResponse{Items: results}, nil
}

// UndoActions implements gen.StrictServerInterface.
func (a *api) UndoActions(ctx context.Context, r gen.UndoActionsRequestObject) (gen.UndoActionsResponseObject, error) {
	if err := idsOK(len(r.Body.Ids)); err != nil {
		return nil, err
	}
	user := a.user(ctx)
	out := gen.UndoActions200JSONResponse{Items: []gen.Result{}}
	if err := a.tx(ctx, func(q *sqlcgen.Queries) error {
		for _, id := range r.Body.Ids {
			result := gen.ResultResultUndoRequested
			n, err := q.RequestUndo(ctx, sqlcgen.RequestUndoParams{UserID: user, ID: id, Now: a.s.Now()})
			if err != nil {
				return err
			}
			if n == 0 {
				result = gen.ResultResultNotOpen
				if _, err := q.GetAction(ctx, sqlcgen.GetActionParams{UserID: user, ID: id}); db.IsNoRows(err) {
					result = gen.ResultResultNotFound
				} else if err != nil {
					return err
				}
			}
			out.Items = append(out.Items, gen.Result{Id: id, Result: result})
		}
		return nil
	}); err != nil {
		return nil, err
	}
	a.publish(ctx, events.Messages)
	return out, nil
}
