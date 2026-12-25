// SPDX-License-Identifier: Elastic-2.0

package worker

import (
	"bytes"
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
	"github.com/ostendorf-cloud/mail-manager/internal/push"
	"github.com/ostendorf-cloud/mail-manager/internal/rules"
)

// batch is how many headers are read and stored at a time.
const batch = 200

// SyncNext claims the next mailbox that is due, reads it and asks the model about new mail. It
// reports false when none is due.
func (w *Worker) SyncNext(ctx context.Context) (bool, error) {
	now := w.Now()
	claimed, err := sqlcgen.New(w.Pool).ClaimMailbox(ctx, sqlcgen.ClaimMailboxParams{Now: now, LeaseUntil: now.Add(mailboxLease)})
	if err != nil || len(claimed) == 0 {
		return false, err
	}
	return true, w.run(ctx, claimed[0].UserID, claimed[0].ID)
}

// keepLease renews the lease of a mailbox until the result is called.
func (w *Worker) keepLease(ctx context.Context, userID, mailboxID uuid.UUID) func() {
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(mailboxLease / 3)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				until := w.Now().Add(mailboxLease)
				err := db.InUserTx(ctx, w.Pool, userID, func(q *sqlcgen.Queries) error {
					return q.RenewMailboxLease(ctx, sqlcgen.RenewMailboxLeaseParams{UserID: userID, ID: mailboxID, LeaseExpiresAt: &until})
				})
				if err != nil && ctx.Err() == nil {
					w.Logger.WarnContext(ctx, "renewing the lease of a mailbox failed", "mailbox_id", mailboxID, "error", err)
				}
			}
		}
	}()
	return func() {
		cancel()
		<-done
	}
}

func (w *Worker) run(ctx context.Context, userID, mailboxID uuid.UUID) error {
	ctx, cancel := context.WithTimeout(ctx, runTimeout)
	defer cancel()
	started := w.Now()
	box, user, err := w.load(ctx, userID, mailboxID)
	if db.IsNoRows(err) {
		return nil
	}
	if err != nil {
		return err
	}
	stop := w.keepLease(ctx, userID, mailboxID)
	defer stop()

	next, code := started.Add(w.SyncInterval), ""
	defer func() {
		var errorCode *string
		if code != "" {
			errorCode = &code
		}
		// Also after the shutdown began, so the mailbox is free for the next process.
		release, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		err := db.InUserTx(release, w.Pool, userID, func(q *sqlcgen.Queries) error {
			return q.ReleaseMailbox(release, sqlcgen.ReleaseMailboxParams{
				UserID: userID, ID: mailboxID, RunStarted: started, NextSyncAt: next, ErrorCode: errorCode,
			})
		})
		if err != nil {
			w.Logger.ErrorContext(release, "releasing a mailbox failed", "mailbox_id", mailboxID, "error", err)
		}
		w.publish(release, userID, events.Mailboxes)
	}()

	session, err := w.connect(ctx, box)
	if errors.Is(err, errPasswordChanged) {
		next = w.Now()
		return nil
	}
	if errors.Is(err, mailbox.ErrSignIn) {
		w.Metrics.Sync(ctx, "sign_in_failed")
		code = mailbox.Code(err)
		return nil
	}
	if err == nil {
		defer session.Close()
		var found []push.Mail
		found, err = w.read(ctx, session, box, user)
		// Also when a later batch failed: the next look skips the mails of the stored ones.
		w.notify(ctx, user, found)
	}
	if err != nil {
		if ctx.Err() != nil {
			return nil
		}
		w.Metrics.Sync(ctx, "failed")
		code = mailbox.Code(err)
		if code == mailbox.CodeInternal {
			// Not the mail server: the database or the stored password.
			return fmt.Errorf("read mailbox %s: %w", mailboxID, err)
		}
		w.Logger.WarnContext(ctx, "reading a mailbox failed", "mailbox_id", mailboxID, "code", code)
		return nil
	}
	w.Metrics.Sync(ctx, "ok")
	w.publish(ctx, userID, events.Messages)

	more, retry, err := w.summarize(ctx, session, box, user)
	if err != nil {
		return err
	}
	switch {
	case more:
		next = w.Now()
	case retry != nil && retry.Before(next):
		next = *retry
	}
	return nil
}

// read brings the stored messages up to date with the inbox. It returns the new mails to notify
// about, also with an error when some were stored before it.
func (w *Worker) read(ctx context.Context, session *mailbox.Session, box sqlcgen.Mailbox, user sqlcgen.GetUserRow) ([]push.Mail, error) {
	var found []push.Mail
	inbox, err := session.SelectInbox(true)
	if err != nil {
		return nil, err
	}
	moves := session.MoveSupported()
	// The special folders that the mailbox has no choice for yet.
	var archive, drafts *string
	if box.ArchiveFolder == nil || box.DraftsFolder == nil {
		folders, err := session.Folders()
		if err != nil {
			return nil, err
		}
		archive, drafts = mailbox.Special(folders)
	}

	// What this look found counts for the rules at once, so the first one already proposes.
	current := box
	current.MoveSupported = moves
	if current.ArchiveFolder == nil {
		current.ArchiveFolder = archive
	}

	var uids []uint32
	var since time.Time
	changed := box.UidValidity != 0 && box.UidValidity != int64(inbox.UIDValidity)
	switch {
	case box.UidValidity == 0:
		// The first look starts at the beginning of yesterday.
		since = dayStart(w.Now(), location(user.TimeZone)).AddDate(0, 0, -1)
	case changed:
		since = w.Now()
		if box.LastSyncedAt != nil {
			since = *box.LastSyncedAt
		}
		since = since.Add(-24 * time.Hour)
	}
	if since.IsZero() {
		uids, err = session.SearchAbove(uint32(box.LastUid)) //nolint:gosec // A UID has 32 bits.
	} else {
		// The server compares dates in a zone of its own, so it is asked for a day more.
		uids, err = session.SearchSince(since.AddDate(0, 0, -1))
	}
	if err != nil {
		return nil, err
	}
	last := int64(0)
	if !changed {
		last = box.LastUid
	}
	for chunk := range slices.Chunk(uids, batch) {
		headers, err := session.Headers(chunk)
		if err != nil {
			return found, err
		}
		if !since.IsZero() {
			headers = slices.DeleteFunc(headers, func(h mailbox.Header) bool { return h.ReceivedAt.Before(since) })
		}
		stored, err := w.store(ctx, current, int64(inbox.UIDValidity), headers, changed)
		if err != nil {
			return found, err
		}
		// The first look at a mailbox and a folder that is read again bring no news.
		if since.IsZero() {
			found = append(found, stored...)
		}
	}
	if len(uids) > 0 {
		last = max(last, int64(uids[len(uids)-1]))
	}
	// Older mail than yesterday must not count as new at the next look.
	if !since.IsZero() && inbox.UIDNext > 0 {
		last = max(last, int64(inbox.UIDNext)-1)
	}
	seen, err := session.Seen()
	if err != nil {
		return found, err
	}
	if !since.IsZero() && inbox.UIDNext == 0 {
		for uid := range seen {
			last = max(last, int64(uid))
		}
	}
	now := w.Now()
	return found, db.InUserTx(ctx, w.Pool, box.UserID, func(q *sqlcgen.Queries) error {
		// A change of the rules waits, so nothing is confirmed by rules that are gone.
		if err := q.LockUser(ctx, box.UserID); err != nil {
			return err
		}
		if changed {
			if err := q.ObsoleteStaleMessages(ctx, sqlcgen.ObsoleteStaleMessagesParams{
				UserID: box.UserID, MailboxID: box.ID, UidValidity: int64(inbox.UIDValidity),
			}); err != nil {
				return err
			}
		}
		if err := apply(ctx, q, box, int64(inbox.UIDValidity), seen); err != nil {
			return err
		}
		if err := q.ObsoleteProposals(ctx, sqlcgen.ObsoleteProposalsParams{UserID: box.UserID, MailboxID: box.ID, Now: &now}); err != nil {
			return err
		}
		if err := w.release(ctx, q, box); err != nil {
			return err
		}
		return q.SaveMailboxPosition(ctx, sqlcgen.SaveMailboxPositionParams{
			UserID: box.UserID, ID: box.ID, UidValidity: int64(inbox.UIDValidity), LastUid: last,
			LastSyncedAt: &now, MoveSupported: moves, FoundArchiveFolder: archive, FoundDraftsFolder: drafts,
		})
	})
}

// release confirms the automatic actions that wait in a mailbox, once a look stored all of its mail
// and so their number is known. A rule with more than the limit is held: none of them runs until the
// person answers, and what it matches later waits too.
func (w *Worker) release(ctx context.Context, q *sqlcgen.Queries, box sqlcgen.Mailbox) error {
	// Mail that waited can be gone by now.
	if err := q.EndEmptyHolds(ctx, box.UserID); err != nil {
		return err
	}
	waiting, err := q.CountWaitingAutomatic(ctx, sqlcgen.CountWaitingAutomaticParams{UserID: box.UserID, MailboxID: box.ID})
	if err != nil || len(waiting) == 0 {
		return err
	}
	sorting, err := LoadRules(ctx, q, box.UserID)
	if err != nil {
		return err
	}
	for _, r := range waiting {
		i := slices.IndexFunc(sorting, func(x rules.Rule) bool { return r.RuleID != nil && x.ID == *r.RuleID })
		if i < 0 || !sorting[i].Automatic || sorting[i].Held {
			continue
		}
		if r.Total > int64(w.AutomaticLimit) {
			now := w.Now()
			err = q.HoldRule(ctx, sqlcgen.HoldRuleParams{UserID: box.UserID, ID: sorting[i].ID, Now: now})
		} else {
			err = q.ConfirmAutomatic(ctx, sqlcgen.ConfirmAutomaticParams{UserID: box.UserID, RuleID: r.RuleID, MailboxID: &box.ID})
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// apply stores what changed elsewhere: mails that left the inbox or were read.
func apply(ctx context.Context, q *sqlcgen.Queries, box sqlcgen.Mailbox, validity int64, seen map[uint32]bool) error {
	known, err := q.ListInboxMessages(ctx, sqlcgen.ListInboxMessagesParams{UserID: box.UserID, MailboxID: box.ID, UidValidity: validity})
	if err != nil {
		return err
	}
	var read, unread, gone []uuid.UUID
	for _, m := range known {
		isSeen, there := seen[uint32(m.Uid)] //nolint:gosec // A UID has 32 bits.
		switch {
		case !there:
			gone = append(gone, m.ID)
		case isSeen && !m.Seen:
			read = append(read, m.ID)
		case !isSeen && m.Seen:
			unread = append(unread, m.ID)
		}
	}
	if len(read) > 0 {
		if err := q.SetMessagesSeen(ctx, sqlcgen.SetMessagesSeenParams{UserID: box.UserID, Ids: read, Seen: true}); err != nil {
			return err
		}
	}
	if len(unread) > 0 {
		if err := q.SetMessagesSeen(ctx, sqlcgen.SetMessagesSeenParams{UserID: box.UserID, Ids: unread, Seen: false}); err != nil {
			return err
		}
	}
	if len(gone) > 0 {
		return q.SetMessagesGone(ctx, sqlcgen.SetMessagesGoneParams{UserID: box.UserID, Ids: gone})
	}
	return nil
}

// store adds new mails. The first rule that matches a mail decides about it. Without one a mail of a
// list is grouped with its list. A mail of a list never goes to the model. It returns the mails to
// notify about, once they are stored.
func (w *Worker) store(ctx context.Context, box sqlcgen.Mailbox, validity int64, headers []mailbox.Header, changed bool) ([]push.Mail, error) {
	added := 0
	var found []push.Mail
	err := db.InUserTx(ctx, w.Pool, box.UserID, func(q *sqlcgen.Queries) error {
		added, found = 0, nil
		// A change of the rules waits, so a mail is never stored by rules that are gone.
		if err := q.LockUser(ctx, box.UserID); err != nil {
			return err
		}
		sorting, err := LoadRules(ctx, q, box.UserID)
		if err != nil {
			return err
		}
		uids := make([]int64, 0, len(headers))
		for _, h := range headers {
			uids = append(uids, int64(h.UID))
		}
		// A run that failed before it saved the position reads the same mails again.
		stored, err := q.ListStoredUIDs(ctx, sqlcgen.ListStoredUIDsParams{UserID: box.UserID, MailboxID: box.ID, UidValidity: validity, Uids: uids})
		if err != nil {
			return err
		}
		// What an undo of a run put back has new numbers. It is not new mail.
		hashes := make([][]byte, 0, len(headers))
		for _, h := range headers {
			hashes = append(hashes, h.MessageIDHash)
		}
		returned, err := q.ListReturnedHashes(ctx, sqlcgen.ListReturnedHashesParams{UserID: box.UserID, MailboxID: box.ID, Hashes: hashes})
		if err != nil {
			return err
		}
		for _, h := range headers {
			if slices.Contains(stored, int64(h.UID)) {
				continue
			}
			if changed {
				n, err := q.MoveMessageToUID(ctx, sqlcgen.MoveMessageToUIDParams{
					UserID: box.UserID, MailboxID: box.ID, MessageIDHash: h.MessageIDHash, UidValidity: validity, Uid: int64(h.UID),
				})
				if err != nil {
					return err
				}
				if n > 0 {
					continue
				}
			}
			n, err := q.ReviveMessage(ctx, sqlcgen.ReviveMessageParams{
				UserID: box.UserID, MailboxID: box.ID, MessageIDHash: h.MessageIDHash, UidValidity: validity, Uid: int64(h.UID),
			})
			if err != nil {
				return err
			}
			if n > 0 || slices.ContainsFunc(returned, func(hash []byte) bool { return bytes.Equal(hash, h.MessageIDHash) }) {
				continue
			}
			n, mail, err := w.add(ctx, q, box, validity, h, sorting)
			if err != nil {
				return err
			}
			added += int(n)
			if mail != nil {
				found = append(found, *mail)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	w.Metrics.Messages(ctx, added)
	return found, nil
}

// add stores one new mail and, when a rule says so, its proposal. That of a rule that is switched on
// is marked as automatic, and release confirms it. It returns the mail when the person is to be
// notified about it.
func (w *Worker) add(ctx context.Context, q *sqlcgen.Queries, box sqlcgen.Mailbox, validity int64, h mailbox.Header, sorting []rules.Rule) (int64, *push.Mail, error) {
	mail := rules.Mail{
		MailboxID: box.ID, SenderAddress: h.SenderAddress, Recipients: h.Recipients, Subject: h.Subject,
		ListID: h.ListID, GithubReason: h.GitHubReason, GithubKind: h.GitHubKind, Seen: h.Seen,
	}
	var out rules.Outcome
	automatic := false
	if h.TooLarge {
		// Nothing is known to match or to tell the model about, so it is listed as not summarized.
		out.State = "failed"
	} else {
		var rule *rules.Rule
		if r, ok := rules.Match(sorting, mail); ok {
			rule, automatic = &r, r.Automatic
		}
		out = rules.Decide(rule, mail, abilities(box))
	}
	var category *string
	if out.Category != "" {
		category = &out.Category
	}
	var ruleID *uuid.UUID
	if out.RuleID != uuid.Nil {
		ruleID = &out.RuleID
	}
	id, now := uuid.Must(uuid.NewV7()), w.Now()
	n, err := q.InsertMessage(ctx, sqlcgen.InsertMessageParams{
		ID: id, UserID: box.UserID, MailboxID: box.ID, UidValidity: validity, Uid: int64(h.UID),
		MessageIDHash: h.MessageIDHash, SenderName: h.SenderName, SenderAddress: h.SenderAddress, Subject: h.Subject,
		ReceivedAt: h.ReceivedAt, Seen: h.Seen, ListID: h.ListID, GithubReason: h.GitHubReason, GithubKind: h.GitHubKind,
		Recipients: h.Recipients, Automated: h.Automated, State: out.State, Category: category, RuleID: ruleID, CreatedAt: now,
	})
	if err != nil || n == 0 {
		return n, nil, err
	}
	var note *push.Mail
	if out.Notify {
		note = &push.Mail{ID: id, SenderName: h.SenderName, SenderAddress: h.SenderAddress, Subject: h.Subject, ReceivedAt: h.ReceivedAt}
	}
	if out.Action == "" {
		return n, note, nil
	}
	var folder *string
	if out.Folder != "" {
		folder = &out.Folder
	}
	_, err = q.InsertAction(ctx, sqlcgen.InsertActionParams{
		ID: uuid.Must(uuid.NewV7()), UserID: box.UserID, MessageID: id, Kind: out.Action, TargetFolder: folder,
		ProposedBy: "rule", State: "proposed", CreatedAt: now, RuleID: ruleID, Automatic: automatic, AlsoMarkRead: out.AlsoMarkRead,
	})
	return n, note, err
}
