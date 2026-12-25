// SPDX-License-Identifier: Elastic-2.0

package worker

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/mail-manager/internal/ai"
	"github.com/ostendorf-cloud/mail-manager/internal/db"
	"github.com/ostendorf-cloud/mail-manager/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/mail-manager/internal/events"
	"github.com/ostendorf-cloud/mail-manager/internal/mailbox"
	"github.com/ostendorf-cloud/mail-manager/internal/rules"
	"github.com/ostendorf-cloud/mail-manager/internal/triage"
)

// retryPause grows from one minute with every failure of the provider, up to an hour.
func retryPause(failures int) time.Duration {
	return min(time.Minute<<min(failures, 10), maxRetryPause)
}

// summarize asks the model about pending mails, personal mail first. Mail of programs takes at most
// half of the daily limit, so it never takes the place of the mail of people. more says that mails
// are left for another run at once, retry when a failed one is due again.
func (w *Worker) summarize(ctx context.Context, session *mailbox.Session, box sqlcgen.Mailbox, user sqlcgen.GetUserRow) (more bool, retry *time.Time, err error) {
	if w.Triage == nil {
		return false, nil, nil
	}
	inbox, err := session.SelectInbox(true)
	if err != nil {
		return false, nil, nil //nolint:nilerr // The next look reports it.
	}
	since := dayStart(w.Now(), location(user.TimeZone))
	var pending []sqlcgen.ListPendingMessagesRow
	var total, automated int
	err = db.InUserTx(ctx, w.Pool, box.UserID, func(q *sqlcgen.Queries) error {
		asked, err := q.CountAsked(ctx, sqlcgen.CountAskedParams{UserID: box.UserID, Since: &since})
		if err != nil {
			return err
		}
		total, automated = int(asked.Total), int(asked.Automated)
		now := w.Now()
		pending, err = q.ListPendingMessages(ctx, sqlcgen.ListPendingMessagesParams{
			UserID: box.UserID, MailboxID: box.ID, UidValidity: int64(inbox.UIDValidity), Now: &now,
			WithAutomated: automated < w.DailyMessages/2, MaxRows: summariesPerRun + 1,
		})
		return err
	})
	if err != nil {
		return false, nil, err
	}
	folders := slices.Clone(box.ProposalFolders)
	handled := 0
	for _, m := range pending {
		if handled == summariesPerRun {
			more = true
			break
		}
		if total >= w.DailyMessages || (m.Automated && automated >= w.DailyMessages/2) || ctx.Err() != nil {
			break
		}
		text, _, err := session.Text(uint32(m.Uid)) //nolint:gosec // A UID has 32 bits.
		if errors.Is(err, mailbox.ErrGone) {
			// The next look marks it as gone.
			continue
		}
		if errors.Is(err, mailbox.ErrTooMuch) {
			// The answer for this mail is too large. It counts as tried, so it does not stop the
			// others for good. The connection is closed, so the next run goes on.
			w.Logger.WarnContext(ctx, "a mail is too large to read", "mailbox_id", box.ID)
			if err := w.unusable(ctx, box.UserID, m.ID); err != nil {
				return false, nil, err
			}
			return true, nil, nil
		}
		if err != nil {
			break
		}
		verdict, err := w.Triage.Ask(ctx, triage.Mail{
			SenderName: m.SenderName, SenderAddress: m.SenderAddress, Subject: m.Subject,
			Date: m.ReceivedAt.In(location(user.TimeZone)), Text: text, Locale: user.Locale, Folders: folders,
		})
		if ctx.Err() != nil {
			break
		}
		handled++
		switch {
		case errors.Is(err, ai.ErrAnswer):
			w.Metrics.Summary(ctx, "unusable")
			total++
			if m.Automated {
				automated++
			}
			if err := w.unusable(ctx, box.UserID, m.ID); err != nil {
				return false, nil, err
			}
			// The one retry happens in the next run.
			more = more || m.Attempts == 0
		case err != nil:
			// The provider is down: the mail stays pending and keeps its retry.
			w.Metrics.Summary(ctx, "provider_error")
			w.Logger.WarnContext(ctx, "asking the model failed", "error", err)
			at := w.Now().Add(retryPause(int(m.ProviderErrors)))
			err := db.InUserTx(ctx, w.Pool, box.UserID, func(q *sqlcgen.Queries) error {
				return q.SaveProviderError(ctx, sqlcgen.SaveProviderErrorParams{UserID: box.UserID, ID: m.ID, RetryAt: &at})
			})
			return false, &at, err
		default:
			w.Metrics.Summary(ctx, "ok")
			total++
			if m.Automated {
				automated++
			}
			if err := w.save(ctx, box, m.ID, verdict); err != nil {
				return false, nil, err
			}
			w.publish(ctx, box.UserID, events.Messages)
		}
	}
	if total >= w.DailyMessages {
		more = false
	}
	return more, nil, nil
}

func (w *Worker) unusable(ctx context.Context, userID, id uuid.UUID) error {
	now := w.Now()
	return db.InUserTx(ctx, w.Pool, userID, func(q *sqlcgen.Queries) error {
		return q.SaveUnusableAnswer(ctx, sqlcgen.SaveUnusableAnswerParams{UserID: userID, ID: id, Now: &now})
	})
}

// save stores the summary and, when the answer names an action, a proposal. Nothing the model
// returns confirms it. Of a mail that a rule decided, only the summary is stored.
func (w *Worker) save(ctx context.Context, box sqlcgen.Mailbox, id uuid.UUID, v triage.Verdict) error {
	now := w.Now()
	return db.InUserTx(ctx, w.Pool, box.UserID, func(q *sqlcgen.Queries) error {
		// A change of the rules that runs now is done first, so the model never wins over it.
		if err := q.LockUser(ctx, box.UserID); err != nil {
			return err
		}
		saved, err := q.SaveSummary(ctx, sqlcgen.SaveSummaryParams{
			UserID: box.UserID, ID: id, Category: &v.Category, Summary: v.Summary, Model: w.Triage.Model(), Now: &now,
		})
		if err != nil || len(saved) == 0 || saved[0] != nil {
			return err
		}
		// The mailbox may have been read since the run began.
		current, err := q.GetMailbox(ctx, sqlcgen.GetMailboxParams{UserID: box.UserID, ID: box.ID})
		if err != nil {
			return err
		}
		kind, folder := proposal(v, current)
		if kind == "" {
			return nil
		}
		_, err = q.InsertAction(ctx, sqlcgen.InsertActionParams{
			ID: uuid.Must(uuid.NewV7()), UserID: box.UserID, MessageID: id, Kind: kind, TargetFolder: folder,
			ProposedBy: "model", State: "proposed", CreatedAt: now,
		})
		return err
	})
}

// abilities are what a mailbox can carry out.
func abilities(box sqlcgen.Mailbox) rules.Mailbox {
	return rules.Mailbox{Move: box.MoveSupported, Archive: box.ArchiveFolder != nil}
}

// proposal turns a checked answer into what may be proposed for this mailbox.
func proposal(v triage.Verdict, box sqlcgen.Mailbox) (kind string, folder *string) {
	if v.Category == triage.NeedsYou || v.Action == triage.ActionNone || rules.Missing(v.Action, abilities(box)) != "" {
		return "", nil
	}
	if v.Action == triage.ActionMove {
		if !slices.Contains(box.ProposalFolders, v.Folder) {
			return "", nil
		}
		return v.Action, &v.Folder
	}
	return v.Action, nil
}
