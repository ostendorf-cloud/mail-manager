// SPDX-License-Identifier: Elastic-2.0

package worker

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/mail-manager/internal/db"
	"github.com/ostendorf-cloud/mail-manager/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/mail-manager/internal/events"
	"github.com/ostendorf-cloud/mail-manager/internal/mailbox"
	"github.com/ostendorf-cloud/mail-manager/internal/rules"
)

const (
	// actionsPerConnection is the most actions one connection carries out.
	actionsPerConnection = 500
	// automaticPerConnection is the most of them without a click, so that a click in another mailbox
	// gets its turn soon.
	automaticPerConnection = 50
)

type claim = sqlcgen.ClaimActionRow

// CodeFolderNotAllowed says that the target is the trash or the folder for junk.
const CodeFolderNotAllowed = "folder_not_allowed"

// errUnreachable ends the work on one mailbox, after its actions were paused.
var errUnreachable = errors.New("the mailbox cannot be reached")

// mailboxFailures are the errors that every action of a mailbox would meet.
var mailboxFailures = []error{mailbox.ErrConnect, mailbox.ErrTLS, mailbox.ErrInbox, mailbox.ErrHostNotAllowed}

func (w *Worker) claimAction(ctx context.Context, mailboxID *uuid.UUID) (claim, bool, error) {
	now := w.Now()
	claimed, err := sqlcgen.New(w.Pool).ClaimAction(ctx, sqlcgen.ClaimActionParams{Now: now, LeaseUntil: now.Add(actionLease), Mailbox: mailboxID})
	if err != nil || len(claimed) == 0 {
		return claim{}, false, err
	}
	return claimed[0], true, nil
}

// ActNext claims the next confirmed action and carries it out, together with the other confirmed
// actions of the same mailbox. It reports false when there is none. An inbox that cannot be opened
// pauses the actions of its mailbox and puts it behind the others, so it does not hold them up.
func (w *Worker) ActNext(ctx context.Context) (bool, error) {
	c, ok, err := w.claimAction(ctx, nil)
	if err != nil || !ok {
		return false, err
	}
	box, _, err := w.load(ctx, c.UserID, c.MailboxID)
	if err != nil {
		return true, err
	}
	if box.State != "active" {
		return true, w.finish(ctx, c, "failed", "sign_in_failed", nil)
	}
	session, err := w.connect(ctx, box)
	if errors.Is(err, errPasswordChanged) {
		// The action stays confirmed and is tried again when its lease ends.
		return true, nil
	}
	var inbox mailbox.Inbox
	if err == nil {
		defer session.Close()
		inbox, err = session.SelectInbox(false)
	}
	if err != nil {
		return true, reached(w.give(ctx, c, err))
	}
	if box.ActionsPausedUntil != nil {
		if err := w.pause(ctx, c, nil); err != nil {
			return true, err
		}
	}
	// The folders of the server, read once per connection when an automatic action needs them.
	var folders []mailbox.Folder
	automatic := 0
	for n := 1; ; n++ {
		byRule, err := w.act(ctx, session, inbox, box, c, &folders)
		if err != nil {
			return true, reached(err)
		}
		if byRule {
			automatic++
		}
		if n == actionsPerConnection || automatic == automaticPerConnection || ctx.Err() != nil {
			return true, nil
		}
		if c, ok, err = w.claimAction(ctx, &box.ID); err != nil || !ok {
			return true, err
		}
	}
}

// reached drops errUnreachable, which is handled and no failure of the server.
func reached(err error) error {
	if errors.Is(err, errUnreachable) {
		return nil
	}
	return err
}

// give ends an action that could not be tried. A failure of the whole mailbox pauses it and gives
// errUnreachable, and only the action that was tried uses up one of its maxAttempts. An error that
// is not one of the mail server fails the action and is returned, so it is logged.
func (w *Worker) give(ctx context.Context, c claim, cause error) error {
	code := mailbox.Code(cause)
	if !slices.ContainsFunc(mailboxFailures, func(target error) bool { return errors.Is(cause, target) }) {
		err := w.finish(ctx, c, "failed", code, nil)
		if code == mailbox.CodeInternal {
			return errors.Join(fmt.Errorf("carry out action %s: %w", c.ID, cause), err)
		}
		return err
	}
	until := w.Now().Add(actionLease)
	if err := w.pause(ctx, c, &until); err != nil {
		return err
	}
	var attempts int32
	err := db.InUserTx(ctx, w.Pool, c.UserID, func(q *sqlcgen.Queries) error {
		if err := q.ReleaseAction(ctx, sqlcgen.ReleaseActionParams{UserID: c.UserID, ID: c.ID}); err != nil {
			return err
		}
		a, err := q.GetAction(ctx, sqlcgen.GetActionParams{UserID: c.UserID, ID: c.ID})
		attempts = a.Attempts
		return err
	})
	if err == nil && attempts >= maxAttempts {
		err = w.finish(ctx, c, "failed", code, nil)
	}
	if err != nil {
		return err
	}
	return errUnreachable
}

// pause sets until when the mailbox of the action waits. Nil marks it as working again.
func (w *Worker) pause(ctx context.Context, c claim, until *time.Time) error {
	return db.InUserTx(ctx, w.Pool, c.UserID, func(q *sqlcgen.Queries) error {
		return q.PauseMailboxActions(ctx, sqlcgen.PauseMailboxActionsParams{UserID: c.UserID, ID: c.MailboxID, Until: until})
	})
}

// finish stores how an action ended. extra runs in the same transaction.
func (w *Worker) finish(ctx context.Context, c claim, state, code string, extra func(*sqlcgen.Queries) error) error {
	// A change in the mailbox is stored also when the shutdown began meanwhile.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	var errorCode *string
	if code != "" {
		errorCode = &code
	}
	now := w.Now()
	err := db.InUserTx(ctx, w.Pool, c.UserID, func(q *sqlcgen.Queries) error {
		if _, err := q.FinishAction(ctx, sqlcgen.FinishActionParams{UserID: c.UserID, ID: c.ID, State: state, ErrorCode: errorCode, Now: &now}); err != nil {
			return err
		}
		if extra != nil {
			return extra(q)
		}
		return nil
	})
	if err != nil {
		return err
	}
	w.Metrics.Action(ctx, state)
	w.publish(ctx, c.UserID, events.Messages)
	return nil
}

// act carries out one action on the open inbox. It first checks that the UID still holds the same
// mail, so nothing else is changed and nothing is moved twice after a crash. It reports whether the
// action is one without a click.
func (w *Worker) act(ctx context.Context, session *mailbox.Session, inbox mailbox.Inbox, box sqlcgen.Mailbox, c claim, folders *[]mailbox.Folder) (bool, error) {
	var action sqlcgen.GetActionRow
	var message sqlcgen.GetMessageRow
	switchedOff := false
	err := db.InUserTx(ctx, w.Pool, c.UserID, func(q *sqlcgen.Queries) error {
		var err error
		if action, err = q.GetAction(ctx, sqlcgen.GetActionParams{UserID: c.UserID, ID: c.ID}); err != nil {
			return err
		}
		// The switch may have been turned off while the action waited.
		if action.Automatic && action.State == "confirmed" {
			sorting, err := LoadRules(ctx, q, c.UserID)
			if err != nil {
				return err
			}
			if !slices.ContainsFunc(sorting, func(r rules.Rule) bool {
				return action.RuleID != nil && r.ID == *action.RuleID && r.Automatic
			}) {
				switchedOff = true
				return q.DropAutomaticAction(ctx, sqlcgen.DropAutomaticActionParams{UserID: c.UserID, ID: c.ID})
			}
		}
		message, err = q.GetMessage(ctx, sqlcgen.GetMessageParams{UserID: c.UserID, ID: action.MessageID})
		return err
	})
	if db.IsNoRows(err) {
		return false, nil
	}
	if err != nil || switchedOff || action.State != "confirmed" {
		return action.Automatic, err
	}
	return action.Automatic, w.change(ctx, session, inbox, box, c, action, message, folders)
}

// change does what an action says in the mailbox and stores how it ended.
func (w *Worker) change(ctx context.Context, session *mailbox.Session, inbox mailbox.Inbox, box sqlcgen.Mailbox, c claim,
	action sqlcgen.GetActionRow, message sqlcgen.GetMessageRow, folders *[]mailbox.Folder,
) error {
	var target *string
	switch action.Kind {
	case rules.MarkRead:
	case rules.Archive:
		if box.ArchiveFolder == nil {
			return w.finish(ctx, c, "failed", "archive_unknown", nil)
		}
		target = box.ArchiveFolder
	case rules.Move:
		target = action.TargetFolder
	default:
		return w.finish(ctx, c, "failed", "invalid_request", nil)
	}
	// Where an earlier attempt began to move the mail, the archive folder may have changed since.
	if action.MovedTo != nil {
		target = action.MovedTo
	}
	params := sqlcgen.SetMessagesSeenParams{UserID: c.UserID, Ids: []uuid.UUID{message.ID}, Seen: true}
	done := func(q *sqlcgen.Queries) error {
		if action.Kind == rules.MarkRead || action.AlsoMarkRead {
			if err := q.SetMessagesSeen(ctx, params); err != nil {
				return err
			}
		}
		if action.Kind == rules.MarkRead {
			return nil
		}
		return q.SetMessageMoved(ctx, sqlcgen.SetMessageMovedParams{UserID: c.UserID, ID: message.ID})
	}
	// An earlier attempt got as far as the move: the connection ended after the server did it.
	gone := func() error {
		if action.Automatic && action.MovedTo != nil {
			return w.finish(ctx, c, "done", "", done)
		}
		return w.finish(ctx, c, "obsolete", "message_gone", nil)
	}
	if message.UidValidity != int64(inbox.UIDValidity) {
		return gone()
	}
	uid := uint32(message.Uid) //nolint:gosec // A UID has 32 bits.
	seen, err := session.Verify(uid, message.MessageIDHash)
	switch {
	case errors.Is(err, mailbox.ErrGone):
		return gone()
	case err != nil:
		return w.give(ctx, c, err)
	}
	// Without a click nothing goes where the server may delete it by itself.
	if action.Automatic && target != nil {
		if *folders == nil {
			if *folders, err = session.Folders(); err != nil {
				return w.give(ctx, c, err)
			}
		}
		if mailbox.TrashOrJunk(*folders, *target) {
			return w.finish(ctx, c, "failed", CodeFolderNotAllowed, nil)
		}
	}
	if target != nil && !session.MoveSupported() {
		// Before the mail is marked as read.
		return w.give(ctx, c, mailbox.ErrMoveMissing)
	}
	if err := db.InUserTx(ctx, w.Pool, c.UserID, func(q *sqlcgen.Queries) error {
		return q.StartChange(ctx, sqlcgen.StartChangeParams{UserID: c.UserID, ID: c.ID, WasUnread: !seen, MovedTo: target})
	}); err != nil {
		return err
	}
	if action.Kind == rules.MarkRead || action.AlsoMarkRead {
		err = session.MarkRead([]uint32{uid})
	}
	if err == nil && target != nil {
		err = session.Move([]uint32{uid}, *target)
	}
	if err != nil {
		return w.give(ctx, c, err)
	}
	return w.finish(ctx, c, "done", "", done)
}
