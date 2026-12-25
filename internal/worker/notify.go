// SPDX-License-Identifier: Elastic-2.0

package worker

import (
	"context"
	"sync"
	"time"

	"github.com/ostendorf-cloud/mail-manager/internal/db"
	"github.com/ostendorf-cloud/mail-manager/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/mail-manager/internal/push"
)

const (
	// notifyTimeout is how long one look takes at most to notify.
	notifyTimeout = 10 * time.Second
	// forgetTimeout is how long removing an ended subscription may take.
	forgetTimeout = 5 * time.Second
)

// notify tells every browser of a person about the new mails of one look, in one notification. A
// push that fails is not repeated, so no mail notifies twice, and it never fails the look.
func (w *Worker) notify(ctx context.Context, user sqlcgen.GetUserRow, mails []push.Mail) {
	if w.Push == nil || len(mails) == 0 || !w.Allowed(user.Email) {
		return
	}
	// A shutdown does not cancel it: the mails are stored, so nothing would send it later.
	ctx = context.WithoutCancel(ctx)
	send, cancel := context.WithTimeout(ctx, notifyTimeout)
	defer cancel()
	var browsers []sqlcgen.PushSubscription
	err := db.InUserTx(send, w.Pool, user.ID, func(q *sqlcgen.Queries) error {
		var err error
		browsers, err = q.ListPushSubscriptions(send, user.ID)
		return err
	})
	if err != nil {
		w.Logger.ErrorContext(ctx, "loading the browsers to notify failed", "error", err)
		return
	}
	if len(browsers) == 0 {
		return
	}
	payload, err := push.Payload(user.Locale, mails)
	if err != nil {
		w.Logger.ErrorContext(ctx, "building a notification failed", "error", err)
		return
	}
	var jobs sync.WaitGroup
	for _, b := range browsers {
		jobs.Go(func() {
			result, status := w.Push.Send(send, push.Subscription{Endpoint: b.Endpoint, P256dh: b.P256dh, Auth: b.Auth}, payload)
			w.Metrics.Notification(ctx, string(result))
			switch result {
			case push.OK:
			case push.Failed:
				w.Logger.WarnContext(ctx, "a notification was not sent", "subscription_id", b.ID, "status", status)
			case push.Gone:
				w.forget(ctx, b)
			}
		})
	}
	jobs.Wait()
}

// forget deletes a subscription that the push service reports as ended.
func (w *Worker) forget(ctx context.Context, b sqlcgen.PushSubscription) {
	ctx, cancel := context.WithTimeout(ctx, forgetTimeout)
	defer cancel()
	err := db.InUserTx(ctx, w.Pool, b.UserID, func(q *sqlcgen.Queries) error {
		_, err := q.DeletePushSubscription(ctx, sqlcgen.DeletePushSubscriptionParams{UserID: b.UserID, ID: b.ID})
		return err
	})
	if err != nil {
		w.Logger.ErrorContext(ctx, "removing an ended subscription failed", "subscription_id", b.ID, "error", err)
	}
}
