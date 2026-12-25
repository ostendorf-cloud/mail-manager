// SPDX-License-Identifier: Elastic-2.0

package db

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/mail-manager/internal/db/sqlcgen"
)

// InTx runs fn in one transaction. It commits when fn returns nil and rolls back otherwise. It sets
// no person: use it for the global tables. A query on a table with a policy runs inside InUserTx,
// or row-level security hides every row from it.
func InTx(ctx context.Context, pool *pgxpool.Pool, fn func(q *sqlcgen.Queries) error) error {
	return inTx(ctx, pool, func(tx pgx.Tx) error { return fn(sqlcgen.New(tx)) })
}

// InUserTx runs fn in one transaction that sees and writes only the rows of one person. The setting
// is local to the transaction, so a pooled connection does not keep it. This is the only place that
// sets it.
func InUserTx(ctx context.Context, pool *pgxpool.Pool, userID uuid.UUID, fn func(q *sqlcgen.Queries) error) error {
	return inTx(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT set_config('app.user_id', $1, true)", userID.String()); err != nil {
			return fmt.Errorf("set the person of the transaction: %w", err)
		}
		return fn(sqlcgen.New(tx))
	})
}

// InUser is InUserTx for a function that returns a value.
func InUser[T any](ctx context.Context, pool *pgxpool.Pool, userID uuid.UUID, fn func(q *sqlcgen.Queries) (T, error)) (T, error) {
	var out T
	err := InUserTx(ctx, pool, userID, func(q *sqlcgen.Queries) error {
		var err error
		out, err = fn(q)
		return err
	})
	return out, err
}

func inTx(ctx context.Context, pool *pgxpool.Pool, fn func(tx pgx.Tx) error) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback(context.WithoutCancel(ctx))
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}
	return nil
}

// ErrRole says that the role of the server could get around the row-level policies.
var ErrRole = errors.New("the database role of the server must have no SUPERUSER and no BYPASSRLS and own no table")

// CheckRole refuses a role that row-level security does not bind.
func CheckRole(ctx context.Context, pool *pgxpool.Pool) error {
	var unbound bool
	err := pool.QueryRow(ctx, `
		SELECT rolsuper OR rolbypassrls OR EXISTS (
			SELECT FROM pg_class c WHERE c.relkind IN ('r', 'p') AND c.relnamespace = 'public'::regnamespace
			   AND pg_has_role(current_user, c.relowner, 'USAGE'))
		FROM pg_roles WHERE rolname = current_user`).Scan(&unbound)
	if err != nil {
		return fmt.Errorf("check the database role: %w", err)
	}
	if unbound {
		return ErrRole
	}
	return nil
}

// IsNoRows reports whether a query found no row.
func IsNoRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

// IsUniqueViolation reports whether err breaks a unique constraint.
func IsUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
