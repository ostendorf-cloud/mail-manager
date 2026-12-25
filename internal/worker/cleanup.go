// SPDX-License-Identifier: Elastic-2.0

package worker

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/mail-manager/internal/db"
	"github.com/ostendorf-cloud/mail-manager/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/mail-manager/internal/events"
	"github.com/ostendorf-cloud/mail-manager/internal/mailbox"
)

const (
	// cleanupBatch is how many mails one command changes.
	cleanupBatch = 100
	// turnBatches is how many batches a scan or a cleanup does before it gives up its turn, so that
	// other mailboxes get theirs.
	turnBatches = 25
	// failedPause is how long a scan or a cleanup waits after a mailbox failed.
	failedPause = 2 * time.Minute
)

// CodeScanNeeded says that the overview of the inbox does not fit it anymore.
const CodeScanNeeded = "scan_needed"

var errScanNeeded = errors.New("the mails of the inbox have new numbers")

// job is a claimed scan or cleanup.
type job struct{ id, userID, mailboxID uuid.UUID }

// signIn connects to a mailbox, unless its sign-in was refused before.
func (w *Worker) signIn(ctx context.Context, box sqlcgen.Mailbox) (*mailbox.Session, error) {
	if box.State != "active" {
		return nil, mailbox.ErrSignIn
	}
	return w.connect(ctx, box)
}

// open signs in and opens the inbox of a scan or a cleanup.
func (w *Worker) open(ctx context.Context, box sqlcgen.Mailbox, readOnly bool) (*mailbox.Session, mailbox.Inbox, error) {
	session, err := w.signIn(ctx, box)
	if err != nil {
		return nil, mailbox.Inbox{}, err
	}
	inbox, err := session.SelectInbox(readOnly)
	if err != nil {
		session.Close()
		return nil, mailbox.Inbox{}, err
	}
	return session, inbox, nil
}

// detached is for what is stored also when the shutdown began meanwhile.
func detached(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
}

// outcome says what becomes of a scan or a cleanup that an error stopped: it waits until next with
// the number of failures, or it fails with code. attempts counts this turn too.
func (w *Worker) outcome(ctx context.Context, cause error, attempts int32) (next time.Time, failures int32, code string) {
	switch {
	case ctx.Err() != nil, errors.Is(cause, errPasswordChanged):
		// No failure of the mailbox.
		return w.Now(), max(attempts-1, 0), ""
	case errors.Is(cause, errScanNeeded):
		return time.Time{}, 0, CodeScanNeeded
	case errors.Is(cause, errRunOutdated):
		return time.Time{}, 0, codeRunOutdated
	case errors.Is(cause, errFolderNotAllowed):
		return time.Time{}, 0, CodeFolderNotAllowed
	case attempts < maxAttempts && slices.ContainsFunc(mailboxFailures, func(target error) bool { return errors.Is(cause, target) }):
		return w.Now().Add(failedPause), attempts, ""
	}
	return time.Time{}, 0, mailbox.Code(cause)
}

// ScanNext claims the next inbox scan that is due and reads a part of the inbox. It reports false
// when none is due. A scan reads headers only, stores no subject and asks no model.
func (w *Worker) ScanNext(ctx context.Context) (bool, error) {
	now := w.Now()
	claimed, err := sqlcgen.New(w.Pool).ClaimScan(ctx, sqlcgen.ClaimScanParams{Now: now, LeaseUntil: now.Add(mailboxLease)})
	if err != nil || len(claimed) == 0 {
		return false, err
	}
	j := job{claimed[0].ID, claimed[0].UserID, claimed[0].MailboxID}
	ctx, cancel := context.WithTimeout(ctx, runTimeout)
	defer cancel()
	box, _, err := w.load(ctx, j.userID, j.mailboxID)
	var scan sqlcgen.GetScanRow
	if err == nil {
		scan, err = db.InUser(ctx, w.Pool, j.userID, func(q *sqlcgen.Queries) (sqlcgen.GetScanRow, error) {
			return q.GetScan(ctx, sqlcgen.GetScanParams{UserID: j.userID, ID: j.id})
		})
	}
	// Stopped, or the mailbox is gone.
	if db.IsNoRows(err) {
		return true, nil
	}
	if err != nil {
		return true, err
	}
	if err = w.scan(ctx, j, box, scan); err == nil {
		return true, nil
	}

	release, done := detached(ctx)
	defer done()
	// The turn counts as a failure only when no batch was done in it.
	attempts := scan.Attempts
	if current, readErr := db.InUser(release, w.Pool, j.userID, func(q *sqlcgen.Queries) (sqlcgen.GetScanRow, error) {
		return q.GetScan(release, sqlcgen.GetScanParams{UserID: j.userID, ID: j.id})
	}); readErr == nil && current.LastUid != scan.LastUid {
		attempts = 1
	}
	next, failures, code := w.outcome(ctx, err, attempts)
	finished := w.Now()
	storeErr := db.InUserTx(release, w.Pool, j.userID, func(q *sqlcgen.Queries) error {
		if code == "" {
			return q.DeferScan(release, sqlcgen.DeferScanParams{UserID: j.userID, ID: j.id, NextRunAt: next, Attempts: failures})
		}
		_, err := q.FinishScan(release, sqlcgen.FinishScanParams{UserID: j.userID, ID: j.id, State: "failed", ErrorCode: &code, Now: &finished})
		return err
	})
	w.publish(release, j.userID, events.Cleanup)
	if code == mailbox.CodeInternal {
		return true, errors.Join(fmt.Errorf("scan %s: %w", j.id, err), storeErr)
	}
	return true, storeErr
}

// scan reads the headers above the position of the scan. It returns nil when the scan is done,
// stopped or gives up its turn.
func (w *Worker) scan(ctx context.Context, j job, box sqlcgen.Mailbox, scan sqlcgen.GetScanRow) error {
	session, inbox, err := w.open(ctx, box, true)
	if err != nil {
		return err
	}
	defer session.Close()
	validity := int64(inbox.UIDValidity)
	switch scan.UidValidity {
	case 0:
		if err := db.InUserTx(ctx, w.Pool, j.userID, func(q *sqlcgen.Queries) error {
			return q.SetScanValidity(ctx, sqlcgen.SetScanValidityParams{UserID: j.userID, ID: j.id, UidValidity: validity})
		}); err != nil {
			return err
		}
	case validity:
	default:
		return errScanNeeded
	}
	uids, err := session.SearchAbove(uint32(scan.LastUid)) //nolint:gosec // A UID has 32 bits.
	if err != nil {
		return err
	}
	read, last := scan.ReadCount, scan.LastUid
	total := read + int32(len(uids)) //nolint:gosec // At most the UIDs of one search.
	turns := 0
	for chunk := range slices.Chunk(uids, batch) {
		if turns == turnBatches {
			release, done := detached(ctx)
			defer done()
			return db.InUserTx(release, w.Pool, j.userID, func(q *sqlcgen.Queries) error {
				return q.DeferScan(release, sqlcgen.DeferScanParams{UserID: j.userID, ID: j.id, NextRunAt: w.Now()})
			})
		}
		turns++
		headers, err := session.Headers(chunk)
		if err != nil {
			return err
		}
		stored, err := w.storeScanned(ctx, j, headers, last, int64(chunk[len(chunk)-1]), read, total)
		if err != nil || !stored {
			return err
		}
		read += int32(len(headers)) //nolint:gosec // At most a batch.
		last = int64(chunk[len(chunk)-1])
		w.publish(ctx, j.userID, events.Cleanup)
	}

	now := w.Now()
	if err := db.InUserTx(ctx, w.Pool, j.userID, func(q *sqlcgen.Queries) error {
		n, err := q.FinishScan(ctx, sqlcgen.FinishScanParams{UserID: j.userID, ID: j.id, State: "done", Now: &now})
		if err != nil || n == 0 {
			return err
		}
		return q.DeleteOtherScans(ctx, sqlcgen.DeleteOtherScansParams{UserID: j.userID, MailboxID: j.mailboxID, Keep: j.id})
	}); err != nil {
		return err
	}
	w.publish(ctx, j.userID, events.Cleanup)
	return nil
}

// storeScanned stores a batch and moves the position of the scan. It reports false when the scan
// was stopped or another run is further.
func (w *Worker) storeScanned(ctx context.Context, j job, headers []mailbox.Header, from, to int64, read, total int32) (bool, error) {
	lease := w.Now().Add(mailboxLease)
	mails := sqlcgen.InsertScanMailsParams{UserID: j.userID, ScanID: j.id}
	for _, h := range headers {
		mails.Ids = append(mails.Ids, uuid.Must(uuid.NewV7()))
		mails.Uids = append(mails.Uids, int64(h.UID))
		mails.SenderNames = append(mails.SenderNames, h.SenderName)
		mails.SenderAddresses = append(mails.SenderAddresses, strings.ToLower(h.SenderAddress))
		mails.ReceivedAts = append(mails.ReceivedAts, h.ReceivedAt)
		mails.Seens = append(mails.Seens, h.Seen)
		mails.Unsubscribables = append(mails.Unsubscribables, h.UnsubscribeWeb != "" || h.UnsubscribeMail != "")
	}
	stored := false
	err := db.InUserTx(ctx, w.Pool, j.userID, func(q *sqlcgen.Queries) error {
		n, err := q.AdvanceScan(ctx, sqlcgen.AdvanceScanParams{
			UserID: j.userID, ID: j.id, ExpectedLastUid: from, LastUid: to,
			ReadCount: read + int32(len(headers)), TotalCount: total, LeaseExpiresAt: &lease, //nolint:gosec // At most a batch.
		})
		if err != nil || n == 0 {
			return err
		}
		stored = true
		return q.InsertScanMails(ctx, mails)
	})
	return stored && err == nil, err
}

// CleanNext claims the next confirmed cleanup that is due and carries out a part of it. It reports
// false when none is due.
func (w *Worker) CleanNext(ctx context.Context) (bool, error) {
	now := w.Now()
	claimed, err := sqlcgen.New(w.Pool).ClaimCleanup(ctx, sqlcgen.ClaimCleanupParams{Now: now, LeaseUntil: now.Add(mailboxLease)})
	if err != nil || len(claimed) == 0 {
		return false, err
	}
	j := job{claimed[0].ID, claimed[0].UserID, claimed[0].MailboxID}
	ctx, cancel := context.WithTimeout(ctx, runTimeout)
	defer cancel()
	box, _, err := w.load(ctx, j.userID, j.mailboxID)
	var cleanup sqlcgen.GetCleanupRow
	if err == nil {
		cleanup, err = db.InUser(ctx, w.Pool, j.userID, func(q *sqlcgen.Queries) (sqlcgen.GetCleanupRow, error) {
			return q.GetCleanup(ctx, sqlcgen.GetCleanupParams{UserID: j.userID, ID: j.id})
		})
	}
	if db.IsNoRows(err) || (err == nil && cleanup.State != "running") {
		return true, nil
	}
	if err != nil {
		return true, err
	}
	if err = w.clean(ctx, j, box, cleanup); err == nil {
		return true, nil
	}

	// The turn counts as a failure only when no batch was done in it.
	attempts := cleanup.Attempts
	release, done := detached(ctx)
	defer done()
	if current, readErr := db.InUser(release, w.Pool, j.userID, func(q *sqlcgen.Queries) (sqlcgen.GetCleanupRow, error) {
		return q.GetCleanup(release, sqlcgen.GetCleanupParams{UserID: j.userID, ID: j.id})
	}); readErr == nil && current.ProcessedCount != cleanup.ProcessedCount {
		attempts = 1
	}
	next, failures, code := w.outcome(ctx, err, attempts)
	if code == "" {
		storeErr := db.InUserTx(release, w.Pool, j.userID, func(q *sqlcgen.Queries) error {
			return q.DeferCleanup(release, sqlcgen.DeferCleanupParams{UserID: j.userID, ID: j.id, NextRunAt: next, Attempts: failures})
		})
		w.publish(release, j.userID, events.Cleanup)
		return true, storeErr
	}
	storeErr := w.endCleanup(ctx, j, "failed", code)
	if code == mailbox.CodeInternal {
		return true, errors.Join(fmt.Errorf("clean up %s: %w", j.id, err), storeErr)
	}
	return true, storeErr
}

// clean changes the mails of a cleanup in batches, exactly those that were counted. It returns nil
// when the cleanup is done, stopped or gives up its turn.
func (w *Worker) clean(ctx context.Context, j job, box sqlcgen.Mailbox, c sqlcgen.GetCleanupRow) error {
	session, inbox, err := w.open(ctx, box, false)
	if err != nil {
		return err
	}
	defer session.Close()
	if int64(inbox.UIDValidity) != c.UidValidity {
		return errScanNeeded
	}
	processed := c.ProcessedCount
	for turns := 0; ; turns++ {
		next, err := db.InUser(ctx, w.Pool, j.userID, func(q *sqlcgen.Queries) ([]int64, error) {
			return q.NextCleanupUIDs(ctx, sqlcgen.NextCleanupUIDsParams{UserID: j.userID, ID: j.id, Batch: cleanupBatch})
		})
		if db.IsNoRows(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if len(next) == 0 {
			return w.endCleanup(ctx, j, "done", "")
		}
		if turns == turnBatches || ctx.Err() != nil {
			release, done := detached(ctx)
			defer done()
			return db.InUserTx(release, w.Pool, j.userID, func(q *sqlcgen.Queries) error {
				return q.DeferCleanup(release, sqlcgen.DeferCleanupParams{UserID: j.userID, ID: j.id, NextRunAt: w.Now()})
			})
		}
		uids := make([]uint32, len(next))
		for i, u := range next {
			uids[i] = uint32(u) //nolint:gosec // A UID has 32 bits.
		}
		present, err := session.Present(uids)
		if err != nil {
			return err
		}
		if c.Kind == "mark_read" {
			err = session.MarkRead(present)
		} else if len(present) > 0 {
			err = session.Move(present, *c.TargetFolder)
		}
		if err != nil {
			return err
		}
		state, err := w.storeCleaned(ctx, j, c, processed, next, present)
		if db.IsNoRows(err) {
			// Another run is further, or the mailbox is gone.
			return nil
		}
		if err != nil {
			return err
		}
		processed += int32(len(next)) //nolint:gosec // At most a batch.
		w.publish(ctx, j.userID, events.Cleanup)
		if state != "running" {
			return nil
		}
	}
}

// storeCleaned counts a batch and brings the scans of the mailbox up to date. It returns the state
// of the cleanup, which the person may have changed meanwhile.
func (w *Worker) storeCleaned(ctx context.Context, j job, c sqlcgen.GetCleanupRow, processed int32, batch []int64, present []uint32) (string, error) {
	ctx, cancel := detached(ctx)
	defer cancel()
	var state string
	err := db.InUserTx(ctx, w.Pool, j.userID, func(q *sqlcgen.Queries) error {
		var err error
		state, err = q.AdvanceCleanup(ctx, sqlcgen.AdvanceCleanupParams{
			UserID: j.userID, ID: j.id, ExpectedProcessed: processed, Processed: int32(len(batch)), //nolint:gosec // At most a batch.
			Skipped: int32(len(batch) - len(present)), LeaseExpiresAt: w.Now().Add(mailboxLease), //nolint:gosec // At most a batch.
		})
		if err != nil {
			return err
		}
		if c.Kind != "mark_read" {
			// Those that were skipped had left the inbox too.
			return q.DeleteMovedScanMails(ctx, sqlcgen.DeleteMovedScanMailsParams{
				UserID: j.userID, MailboxID: j.mailboxID, UidValidity: c.UidValidity, Uids: batch,
			})
		}
		seen := make([]int64, len(present))
		for i, u := range present {
			seen[i] = int64(u)
		}
		return q.SetScanMailsSeen(ctx, sqlcgen.SetScanMailsSeenParams{
			UserID: j.userID, MailboxID: j.mailboxID, UidValidity: c.UidValidity, Uids: seen,
		})
	})
	return state, err
}

// endCleanup stores how a running cleanup ended. After a done one the mailbox is read again, so
// that the day page follows.
func (w *Worker) endCleanup(ctx context.Context, j job, state, code string) error {
	ctx, cancel := detached(ctx)
	defer cancel()
	var errorCode *string
	if code != "" {
		errorCode = &code
	}
	now := w.Now()
	var ended int64
	err := db.InUserTx(ctx, w.Pool, j.userID, func(q *sqlcgen.Queries) error {
		var err error
		ended, err = q.FinishCleanup(ctx, sqlcgen.FinishCleanupParams{UserID: j.userID, ID: j.id, State: state, ErrorCode: errorCode, Now: &now})
		if err != nil || ended == 0 || state != "done" {
			return err
		}
		_, err = q.SyncMailboxNow(ctx, sqlcgen.SyncMailboxNowParams{UserID: j.userID, ID: j.mailboxID, Now: now})
		return err
	})
	if err != nil {
		return err
	}
	if ended > 0 {
		w.Metrics.Cleanup(ctx, state)
	}
	w.publish(ctx, j.userID, events.Cleanup)
	return nil
}
