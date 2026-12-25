// SPDX-License-Identifier: Elastic-2.0

// Package worker does what happens without a request: it reads the mailboxes, asks the model,
// carries out confirmed actions, cleanups, runs of rules and undos and deletes what is too old. Every piece of work is claimed with a
// lease and then runs as the person it belongs to. No call to a mail server or a model runs inside
// a database transaction.
package worker

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/mail-manager/internal/db"
	"github.com/ostendorf-cloud/mail-manager/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/mail-manager/internal/events"
	"github.com/ostendorf-cloud/mail-manager/internal/mailbox"
	"github.com/ostendorf-cloud/mail-manager/internal/metrics"
	"github.com/ostendorf-cloud/mail-manager/internal/push"
	"github.com/ostendorf-cloud/mail-manager/internal/seal"
	"github.com/ostendorf-cloud/mail-manager/internal/triage"
)

const (
	// Retention is how long a message stays after it was stored, and a scan and a cleanup after they
	// were made.
	Retention = 90 * 24 * time.Hour
	// previewRetention is how long a preview of a cleanup waits for its click.
	previewRetention = 24 * time.Hour

	// parallelMailboxes is how many mailboxes are read at a time.
	parallelMailboxes = 4
	// summariesPerRun is the most mails one run asks the model about, so a full mailbox does not
	// hold up the others.
	summariesPerRun = 25
	mailboxLease    = 3 * time.Minute
	actionLease     = 2 * time.Minute
	runTimeout      = time.Hour
	maxAttempts     = 3
	maxRetryPause   = time.Hour
	// AutomaticLimit leaves room above 600 mails of one rule, also when a whole day arrives at once.
	AutomaticLimit = 1000
)

// Options are the inputs of a Worker.
type Options struct {
	Pool   *pgxpool.Pool
	Cipher *seal.Cipher
	Dialer *mailbox.Dialer
	// Triage asks the model. Without it every mail is listed as not summarized.
	Triage  *triage.Triage
	Logger  *slog.Logger
	Metrics *metrics.Metrics
	Now     func() time.Time
	// SyncInterval is the time between two looks for new mail.
	SyncInterval time.Duration
	// DailyMessages is the most mails of one person the model sees in a day.
	DailyMessages int
	// Push notifies browsers. Without it no notification is sent.
	Push *push.Sender
	// Allowed reports whether a person with this address may still use the service. It is needed
	// with Push.
	Allowed func(email string) bool
	// AutomaticLimit is the most mails a rule changes by itself per look, AutomaticLimit when 0.
	AutomaticLimit int
}

// Worker does the background work.
type Worker struct{ Options }

// New builds a Worker.
func New(o Options) *Worker {
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Logger == nil {
		o.Logger = slog.Default()
	}
	if o.SyncInterval <= 0 {
		o.SyncInterval = 15 * time.Minute
	}
	if o.AutomaticLimit <= 0 {
		o.AutomaticLimit = AutomaticLimit
	}
	return &Worker{o}
}

// errPasswordChanged says that the person stored a new password while the old one was tried.
var errPasswordChanged = errors.New("the password changed during the sign-in")

// Password is the context that binds a sealed mailbox password to its row.
func Password(mailboxID uuid.UUID) string { return "mailbox " + mailboxID.String() }

// Run works until ctx ends.
func (w *Worker) Run(ctx context.Context) {
	var jobs sync.WaitGroup
	for range parallelMailboxes {
		jobs.Go(func() { w.loop(ctx, 2*time.Second, w.SyncNext) })
	}
	// The actions have a loop of their own, so a click is carried out while mailboxes are read.
	jobs.Go(func() { w.loop(ctx, time.Second, w.ActNext) })
	// A scan and a cleanup take long, so neither waits for the other.
	jobs.Go(func() { w.loop(ctx, time.Second, w.ScanNext) })
	jobs.Go(func() { w.loop(ctx, time.Second, w.CleanNext) })
	jobs.Go(func() { w.loop(ctx, time.Second, w.UndoNext) })
	jobs.Go(func() { w.loop(ctx, time.Second, w.RunNext) })
	jobs.Go(func() {
		w.loop(ctx, time.Hour, func(ctx context.Context) (bool, error) { return false, w.DeleteOld(ctx) })
	})
	jobs.Wait()
}

// loop calls step again at once while it finds work, and after a pause otherwise.
func (w *Worker) loop(ctx context.Context, pause time.Duration, step func(context.Context) (bool, error)) {
	for ctx.Err() == nil {
		busy, err := step(ctx)
		if err != nil && ctx.Err() == nil {
			w.Logger.ErrorContext(ctx, "background work failed", "error", err)
			busy = false
		}
		if busy {
			continue
		}
		select {
		case <-ctx.Done():
		case <-time.After(pause):
		}
	}
}

// DeleteOld deletes the messages that were stored longer ago than the retention, with their
// actions, and the old scans, cleanups, runs of rules and previews. It does not need the mail server.
func (w *Worker) DeleteOld(ctx context.Context) error {
	deleted, err := sqlcgen.New(w.Pool).DeleteOldMessages(ctx, w.Now().Add(-Retention))
	if err != nil {
		return err
	}
	if deleted > 0 {
		w.Logger.InfoContext(ctx, "old messages deleted", "count", deleted)
	}
	deleted, err = sqlcgen.New(w.Pool).DeleteOldCleanup(ctx, sqlcgen.DeleteOldCleanupParams{
		Before: w.Now().Add(-Retention), PreviewsBefore: w.Now().Add(-previewRetention),
	})
	if err != nil {
		return err
	}
	if deleted > 0 {
		w.Logger.InfoContext(ctx, "old scans and cleanups deleted", "count", deleted)
	}
	deleted, err = sqlcgen.New(w.Pool).DeleteOldRuleRuns(ctx, sqlcgen.DeleteOldRuleRunsParams{
		Before: w.Now().Add(-Retention), PreviewsBefore: w.Now().Add(-previewRetention),
	})
	if err != nil {
		return err
	}
	if deleted > 0 {
		w.Logger.InfoContext(ctx, "old runs of rules deleted", "count", deleted)
	}
	return nil
}

// publish tells the open pages of a person that something changed.
func (w *Worker) publish(ctx context.Context, userID uuid.UUID, topics ...events.Topic) {
	q := sqlcgen.New(w.Pool)
	for _, topic := range topics {
		if err := events.Publish(ctx, q, userID, topic); err != nil && ctx.Err() == nil {
			w.Logger.WarnContext(ctx, "announcing a change failed", "error", err)
		}
	}
}

// load reads a mailbox and the person it belongs to.
func (w *Worker) load(ctx context.Context, userID, mailboxID uuid.UUID) (sqlcgen.Mailbox, sqlcgen.GetUserRow, error) {
	var box sqlcgen.Mailbox
	var user sqlcgen.GetUserRow
	err := db.InUserTx(ctx, w.Pool, userID, func(q *sqlcgen.Queries) error {
		var err error
		if box, err = q.GetMailbox(ctx, sqlcgen.GetMailboxParams{UserID: userID, ID: mailboxID}); err != nil {
			return err
		}
		user, err = q.GetUser(ctx, userID)
		return err
	})
	return box, user, err
}

// connect signs in with the stored password. A refused password is not tried again: the mailbox
// waits until the person enters it anew, because repeated wrong sign-ins could lock out the address
// of this server. When the person did that meanwhile, it returns errPasswordChanged.
func (w *Worker) connect(ctx context.Context, box sqlcgen.Mailbox) (*mailbox.Session, error) {
	password, err := w.Cipher.Open(box.Password, box.KeyID, Password(box.ID))
	if err != nil {
		return nil, err
	}
	session, err := w.Dialer.Connect(ctx, mailbox.Login{
		Host: box.Host, Port: int(box.Port), Security: box.Security, Username: box.Username, Password: password,
	})
	if errors.Is(err, mailbox.ErrSignIn) {
		failed, failErr := db.InUser(ctx, w.Pool, box.UserID, func(q *sqlcgen.Queries) (int64, error) {
			return q.FailMailboxSignIn(ctx, sqlcgen.FailMailboxSignInParams{UserID: box.UserID, ID: box.ID, Password: box.Password})
		})
		if failErr != nil {
			return nil, failErr
		}
		if failed == 0 {
			return nil, errPasswordChanged
		}
		w.publish(ctx, box.UserID, events.Mailboxes)
	}
	return session, err
}

// location is the time zone of a person, UTC when the name is unknown.
func location(name string) *time.Location {
	l, err := time.LoadLocation(name)
	if err != nil {
		return time.UTC
	}
	return l
}

// dayStart is the start of the day of t in the zone.
func dayStart(t time.Time, zone *time.Location) time.Time {
	y, m, d := t.In(zone).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, zone)
}
