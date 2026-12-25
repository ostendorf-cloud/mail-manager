// SPDX-License-Identifier: Elastic-2.0

// Package events tells the open pages that something changed. A change is announced with
// PostgreSQL NOTIFY in the transaction that makes it, so every pod hears of it.
package events

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/mail-manager/internal/db/sqlcgen"
)

const channel = "mail_manager_events"

// Topic says what changed.
type Topic string

// The topics of the event stream.
const (
	Messages  Topic = "messages"
	Mailboxes Topic = "mailboxes"
	Cleanup   Topic = "cleanup"
)

// Publish announces a change. It reaches the listeners when the transaction of q commits.
func Publish(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID, topic Topic) error {
	err := q.Notify(ctx, sqlcgen.NotifyParams{Channel: channel, Payload: userID.String() + " " + string(topic)})
	if err != nil {
		return fmt.Errorf("announce a change: %w", err)
	}
	return nil
}

// Bus hands the changes of the database to the subscribers of this process.
type Bus struct {
	pool   *pgxpool.Pool
	logger *slog.Logger

	mu     sync.Mutex
	subs   map[chan Topic]uuid.UUID
	closed bool
}

// NewBus builds a bus. Run must be running for events to arrive.
func NewBus(pool *pgxpool.Pool, logger *slog.Logger) *Bus {
	return &Bus{pool: pool, logger: logger, subs: map[chan Topic]uuid.UUID{}}
}

// Subscribe returns the changes of one person until ctx ends. A subscriber that is busy
// misses a repeated topic, never the fact that something changed.
func (b *Bus) Subscribe(ctx context.Context, userID uuid.UUID) <-chan Topic {
	ch := make(chan Topic, 8)
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		close(ch)
		return ch
	}
	b.subs[ch] = userID
	context.AfterFunc(ctx, func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		if _, ok := b.subs[ch]; ok {
			delete(b.subs, ch)
			close(ch)
		}
	})
	return ch
}

func (b *Bus) send(match func(uuid.UUID) bool, topic Topic) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for ch, id := range b.subs {
		if !match(id) {
			continue
		}
		select {
		case ch <- topic:
		default:
		}
	}
}

// Run listens until ctx ends and then closes every subscription. After a lost connection every
// subscriber is told that every topic changed, because an announcement may be lost.
func (b *Bus) Run(ctx context.Context) {
	defer func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		b.closed = true
		for ch := range b.subs {
			delete(b.subs, ch)
			close(ch)
		}
	}()
	for ctx.Err() == nil {
		if err := b.listen(ctx); err != nil && ctx.Err() == nil {
			b.logger.WarnContext(ctx, "listening for changes failed", "error", err)
			select {
			case <-ctx.Done():
			case <-time.After(time.Second):
			}
		}
	}
}

func (b *Bus) listen(ctx context.Context) error {
	pooled, err := b.pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("acquire a connection: %w", err)
	}
	// The connection leaves the pool: it keeps listening for as long as it lives.
	conn := pooled.Hijack()
	defer func() { _ = conn.Close(context.WithoutCancel(ctx)) }()
	if _, err := conn.Exec(ctx, "LISTEN "+channel); err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	all := func(uuid.UUID) bool { return true }
	b.send(all, Messages)
	b.send(all, Mailboxes)
	b.send(all, Cleanup)
	for {
		n, err := conn.WaitForNotification(ctx)
		if err != nil {
			return fmt.Errorf("wait for a notification: %w", err)
		}
		person, topic, _ := strings.Cut(n.Payload, " ")
		id, err := uuid.Parse(person)
		if err != nil {
			continue
		}
		b.send(func(sub uuid.UUID) bool { return sub == id }, Topic(topic))
	}
}
