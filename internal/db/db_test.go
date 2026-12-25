// SPDX-License-Identifier: Elastic-2.0

package db_test

import (
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"testing"
	"testing/fstest"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/ostendorf-cloud/mail-manager/internal/db"
	"github.com/ostendorf-cloud/mail-manager/internal/db/dbtest"
	"github.com/ostendorf-cloud/mail-manager/internal/db/sqlcgen"
)

func TestMain(m *testing.M) { os.Exit(dbtest.Run(m)) }

// globalTables have no row-level policy: they are read before a person is known.
var globalTables = []string{"goose_db_version", "login_attempts", "users", "web_sessions"}

func pool(t *testing.T, url string) *pgxpool.Pool {
	t.Helper()
	p, err := db.Connect(t.Context(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	return p
}

func column(t *testing.T, p *pgxpool.Pool, query string, args ...any) []string {
	t.Helper()
	rows, err := p.Query(t.Context(), query, args...)
	if err != nil {
		t.Fatal(err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return out
}

const tables = `SELECT relname FROM pg_class WHERE relnamespace = 'public'::regnamespace AND relkind IN ('r', 'p') ORDER BY 1`

func policyTables(t *testing.T, p *pgxpool.Pool) []string {
	t.Helper()
	return slices.DeleteFunc(column(t, p, tables), func(name string) bool { return slices.Contains(globalTables, name) })
}

// A table added later is found by the catalog: it is global by name or has a forced policy.
func TestEveryTableIsGlobalOrHasAForcedPolicy(t *testing.T) {
	t.Parallel()
	p := pool(t, dbtest.NewMigrated(t).Owner)
	protected := column(t, p, `SELECT relname FROM pg_class c WHERE relnamespace = 'public'::regnamespace
		AND relrowsecurity AND relforcerowsecurity AND EXISTS (SELECT FROM pg_policy p WHERE p.polrelid = c.oid) ORDER BY 1`)
	if diff := cmp.Diff(policyTables(t, p), protected); diff != "" {
		t.Errorf("tables without a forced policy:\n%s", diff)
	}
}

func TestEveryTableHasTimesAndAnIndexPerForeignKey(t *testing.T) {
	t.Parallel()
	p := pool(t, dbtest.NewMigrated(t).Owner)
	for _, table := range column(t, p, tables) {
		if table == "goose_db_version" {
			continue
		}
		times := column(t, p, `SELECT column_name FROM information_schema.columns WHERE table_name = $1
			AND column_name IN ('created_at', 'updated_at') AND is_nullable = 'NO' AND column_default = 'now()'
			AND data_type = 'timestamp with time zone' ORDER BY 1`, table)
		if diff := cmp.Diff([]string{"created_at", "updated_at"}, times); diff != "" {
			t.Errorf("%s:\n%s", table, diff)
		}
	}
	// A foreign key is served by an index that begins with its columns.
	bare := column(t, p, `SELECT c.conname::text FROM pg_constraint c WHERE c.contype = 'f' AND NOT EXISTS (
		SELECT FROM pg_index i WHERE i.indrelid = c.conrelid AND i.indpred IS NULL
		   AND (string_to_array(i.indkey::text, ' ')::smallint[])[1:cardinality(c.conkey)] @> c.conkey)`)
	if len(bare) > 0 {
		t.Errorf("foreign keys without an index: %v", bare)
	}
}

type person struct{ user, mailbox, message, action, scan, scanMail, cleanup uuid.UUID }

func seed(t *testing.T, p *pgxpool.Pool, name string) person {
	t.Helper()
	ids := person{uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()}
	insert(t, p, []statement{
		{`INSERT INTO users (id, issuer, subject, email) VALUES ($1, 'i', $2, $2)`, []any{ids.user, name}},
		{`INSERT INTO mailboxes (id, user_id, name, host, port, security, username, password, key_id)
			VALUES ($1, $2, 'm', 'h', 993, 'tls', 'u', 'x', 'k')`, []any{ids.mailbox, ids.user}},
		{`INSERT INTO messages (id, user_id, mailbox_id, uid_validity, uid, message_id_hash, received_at)
			VALUES ($1, $2, $3, 1, 1, 'h', now())`, []any{ids.message, ids.user, ids.mailbox}},
		{`INSERT INTO actions (id, user_id, message_id, kind, proposed_by, state)
			VALUES ($1, $2, $3, 'mark_read', 'model', 'proposed')`, []any{ids.action, ids.user, ids.message}},
	})
	return ids
}

type statement struct {
	sql  string
	args []any
}

func insert(t *testing.T, p *pgxpool.Pool, statements []statement) {
	t.Helper()
	for _, step := range statements {
		if _, err := p.Exec(t.Context(), step.sql, step.args...); err != nil {
			t.Fatal(err)
		}
	}
}

// seedCleanup adds a row to each table of the cleanup, for a person that seed made.
func seedCleanup(t *testing.T, p *pgxpool.Pool, ids person) {
	t.Helper()
	insert(t, p, []statement{
		{`INSERT INTO inbox_scans (id, user_id, mailbox_id) VALUES ($1, $2, $3)`, []any{ids.scan, ids.user, ids.mailbox}},
		{`INSERT INTO scan_mails (id, user_id, scan_id, uid, received_at, seen, unsubscribable)
			VALUES ($1, $2, $3, 1, now(), false, false)`, []any{ids.scanMail, ids.user, ids.scan}},
		{`INSERT INTO cleanups (id, user_id, mailbox_id, kind, sender_address, uid_validity, uids, total_count)
			VALUES ($1, $2, $3, 'mark_read', 'a@example.com', 1, '{1}', 1)`, []any{ids.cleanup, ids.user, ids.mailbox}},
	})
}

// seedPush adds one browser that gets notifications.
func seedPush(t *testing.T, p *pgxpool.Pool, ids person) {
	t.Helper()
	insert(t, p, []statement{
		{
			`INSERT INTO push_subscriptions (id, user_id, endpoint, p256dh, auth, label)
			VALUES ($1, $2, 'https://push.example.com/a', decode(repeat('04', 65), 'hex'), decode(repeat('00', 16), 'hex'), 'Firefox, Linux')`,
			[]any{uuid.New(), ids.user},
		},
	})
}

// seedRuns adds a run of a rule with one mail, for a person that seed made.
func seedRuns(t *testing.T, p *pgxpool.Pool, ids person) {
	t.Helper()
	run := uuid.New()
	insert(t, p, []statement{
		{
			`INSERT INTO rule_runs (id, user_id, mailbox_id, kind) VALUES ($1, $2, $3, 'mark_read')`,
			[]any{run, ids.user, ids.mailbox},
		},
		{`INSERT INTO rule_run_mails (id, user_id, run_id, uid, message_id_hash, was_unread)
			VALUES ($1, $2, $3, 1, sha256('m'), true)`, []any{uuid.New(), ids.user, run}},
		{`UPDATE actions SET state = 'confirmed', automatic = true WHERE id = $1`, []any{ids.action}},
	})
}

// seedRules adds what the migration of the rules brought, with a mail that a rule decided.
func seedRules(t *testing.T, p *pgxpool.Pool, ids person) {
	t.Helper()
	rule := uuid.New()
	insert(t, p, []statement{
		{`INSERT INTO rules (id, user_id, mailbox_id, position, sender, category, action)
			VALUES ($1, $2, $3, 1, 's', 'info', 'mark_read')`, []any{rule, ids.user, ids.mailbox}},
		{`INSERT INTO refused_suggestions (id, user_id, mailbox_id, fingerprint)
			VALUES ($1, $2, $3, sha256('f'))`, []any{uuid.New(), ids.user, ids.mailbox}},
		{`UPDATE messages SET rule_id = $1, state = 'ruled' WHERE id = $2`, []any{rule, ids.message}},
		{`UPDATE actions SET proposed_by = 'rule' WHERE id = $1`, []any{ids.action}},
	})
}

// The role of the server reads and changes only the rows of the person of the transaction, also
// with a query without a filter.
func TestRowLevelSecurity(t *testing.T) {
	t.Parallel()
	database := dbtest.NewMigrated(t)
	owner, app := pool(t, database.Owner), pool(t, database.App)
	alice, bob := seed(t, owner, "alice"), seed(t, owner, "bob")
	seedCleanup(t, owner, alice)
	seedCleanup(t, owner, bob)
	seedRules(t, owner, alice)
	seedRules(t, owner, bob)
	seedPush(t, owner, alice)
	seedPush(t, owner, bob)
	seedRuns(t, owner, alice)
	seedRuns(t, owner, bob)

	asUser := func(user uuid.UUID, fn func(tx pgx.Tx)) {
		tx, err := app.Begin(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(t.Context()) }()
		if user != uuid.Nil {
			if _, err := tx.Exec(t.Context(), "SELECT set_config('app.user_id', $1, true)", user.String()); err != nil {
				t.Fatal(err)
			}
		}
		fn(tx)
	}
	protected := policyTables(t, owner)
	if len(protected) == 0 {
		t.Fatal("no table has a policy")
	}
	for _, table := range protected {
		count := func(tx pgx.Tx, where string, args ...any) int {
			var n int
			if err := tx.QueryRow(t.Context(), "SELECT count(*) FROM "+table+where, args...).Scan(&n); err != nil {
				t.Fatal(err)
			}
			return n
		}
		asUser(uuid.Nil, func(tx pgx.Tx) {
			if n := count(tx, ""); n != 0 {
				t.Errorf("%s: %d rows without a person", table, n)
			}
		})
		asUser(alice.user, func(tx pgx.Tx) {
			if n := count(tx, ""); n != 1 {
				t.Errorf("%s: alice reads %d rows", table, n)
			}
			for _, statement := range []string{"UPDATE " + table + " SET updated_at = now() WHERE user_id = $1", "DELETE FROM " + table + " WHERE user_id = $1"} {
				tag, err := tx.Exec(t.Context(), statement, bob.user)
				if err != nil || tag.RowsAffected() != 0 {
					t.Errorf("%s: alice changes %d rows of bob, %v", table, tag.RowsAffected(), err)
				}
			}
		})
		// A row cannot be written for another person: not inserted and not handed over.
		for _, statement := range []string{
			"UPDATE " + table + " SET user_id = $1",
			"INSERT INTO " + table + " SELECT * FROM jsonb_populate_record(NULL::" + table + ", (SELECT to_jsonb(x) || jsonb_build_object('id', gen_random_uuid(), 'user_id', $1::uuid) FROM " + table + " x LIMIT 1))",
		} {
			asUser(alice.user, func(tx pgx.Tx) {
				_, err := tx.Exec(t.Context(), statement, bob.user)
				if err == nil {
					t.Errorf("%s: %q succeeded", table, statement)
				}
			})
		}
	}
}

func TestCheckRole(t *testing.T) {
	t.Parallel()
	database := dbtest.NewMigrated(t)
	if err := db.CheckRole(t.Context(), pool(t, database.App)); err != nil {
		t.Errorf("the role of the server: %v", err)
	}
	for name, url := range map[string]string{"superuser": database.Admin, "owner": database.Owner} {
		if err := db.CheckRole(t.Context(), pool(t, url)); !errors.Is(err, db.ErrRole) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// The functions of the background work return ids, look across people and are all the role of the
// server can do there.
func TestBackgroundFunctions(t *testing.T) {
	t.Parallel()
	database := dbtest.NewMigrated(t)
	owner, app := pool(t, database.Owner), pool(t, database.App)
	alice, bob := seed(t, owner, "alice"), seed(t, owner, "bob")
	q := sqlcgen.New(app)
	now := time.Now().Add(time.Minute)
	claimed := map[uuid.UUID]uuid.UUID{}
	for range 3 {
		rows, err := q.ClaimMailbox(t.Context(), sqlcgen.ClaimMailboxParams{Now: now, LeaseUntil: now.Add(time.Minute)})
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range rows {
			claimed[r.ID] = r.UserID
		}
	}
	if diff := cmp.Diff(map[uuid.UUID]uuid.UUID{alice.mailbox: alice.user, bob.mailbox: bob.user}, claimed); diff != "" {
		t.Errorf("claimed:\n%s", diff)
	}
	// A proposal is not claimed.
	rows, err := q.ClaimAction(t.Context(), sqlcgen.ClaimActionParams{Now: now, LeaseUntil: now.Add(time.Minute)})
	if err != nil || len(rows) != 0 {
		t.Errorf("a proposal is claimed: %v %v", rows, err)
	}
	if _, err := owner.Exec(t.Context(), "UPDATE actions SET state = 'confirmed' WHERE id = $1", alice.action); err != nil {
		t.Fatal(err)
	}
	for i, want := range []int{1, 0} {
		rows, err := q.ClaimAction(t.Context(), sqlcgen.ClaimActionParams{Now: now, LeaseUntil: now.Add(time.Minute)})
		if err != nil || len(rows) != want {
			t.Errorf("claim %d: %v %v", i, rows, err)
		}
	}
	for _, tc := range []struct {
		before time.Time
		want   int64
	}{{time.Now().Add(-time.Hour), 0}, {now, 2}} {
		n, err := q.DeleteOldMessages(t.Context(), tc.before)
		if err != nil || n != tc.want {
			t.Errorf("delete before %v: %d %v", tc.before, n, err)
		}
	}
	if left := column(t, owner, "SELECT id::text FROM actions"); len(left) != 0 {
		t.Errorf("actions are left: %v", left)
	}
}

// snapshot lists what the migrations create, with the rows of the tables.
func snapshot(t *testing.T, p *pgxpool.Pool) []string {
	t.Helper()
	return column(t, p, `
		SELECT 'column ' || table_name || '.' || column_name || ' ' || data_type || ' ' || is_nullable || ' ' || coalesce(column_default, '')
		  FROM information_schema.columns WHERE table_schema = 'public' AND table_name <> 'goose_db_version'
		UNION ALL SELECT 'index ' || indexdef FROM pg_indexes WHERE schemaname = 'public' AND tablename <> 'goose_db_version'
		UNION ALL SELECT 'constraint ' || conrelid::regclass::text || ' ' || pg_get_constraintdef(oid)
		  FROM pg_constraint WHERE connamespace = 'public'::regnamespace AND conrelid::regclass::text <> 'goose_db_version'
		UNION ALL SELECT 'function ' || proname FROM pg_proc WHERE pronamespace = 'public'::regnamespace
		ORDER BY 1`)
}

// Every migration goes up, down and up again, with rows in the tables.
func TestMigrationsUpDownUp(t *testing.T) {
	t.Parallel()
	database := dbtest.New(t)
	conn, err := sql.Open("pgx", database.Owner)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	p := pool(t, database.Owner)
	provider, err := goose.NewProvider(goose.DialectPostgres, conn, os.DirFS("migrations"))
	if err != nil {
		t.Fatal(err)
	}
	for i, source := range provider.ListSources() {
		before := snapshot(t, p)
		apply := func(up bool) {
			if _, err := provider.ApplyVersion(t.Context(), source.Version, up); err != nil {
				t.Fatalf("%d up=%v: %v", source.Version, up, err)
			}
		}
		apply(true)
		up := snapshot(t, p)
		// "Down" of the first migration empties the database, so each one gets rows of its own.
		ids := seed(t, p, fmt.Sprintf("rows %d", i))
		switch i {
		case 1:
			seedRules(t, p, ids)
		case 2:
			seedCleanup(t, p, ids)
		case 4:
			seedPush(t, p, ids)
		case 5:
			seedRules(t, p, ids)
			seedRuns(t, p, ids)
		}
		apply(false)
		if diff := cmp.Diff(before, snapshot(t, p)); diff != "" {
			t.Errorf("down %d does not restore the schema:\n%s", source.Version, diff)
		}
		apply(true)
		if diff := cmp.Diff(up, snapshot(t, p)); diff != "" {
			t.Errorf("up again %d differs:\n%s", source.Version, diff)
		}
		// The first migration took its rows with it. The later ones run over these.
		if i == 0 {
			seed(t, p, "kept")
		}
	}
	if err := db.Migrate(t.Context(), database.Owner, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatal(err)
	}
}

// A migration that merges late has a lower version than one the database already has.
func TestMigrateAppliesALowerVersionLate(t *testing.T) {
	t.Parallel()
	database := dbtest.New(t)
	conn, err := sql.Open("pgx", database.Owner)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	logger := slog.New(slog.DiscardHandler)
	files := fstest.MapFS{"20260102000000_later.sql": {Data: []byte("-- +goose Up\nCREATE TABLE later (id uuid PRIMARY KEY);\n")}}
	if err := db.ApplyMigrations(t.Context(), conn, files, logger); err != nil {
		t.Fatal(err)
	}
	files["20260101000000_earlier.sql"] = &fstest.MapFile{Data: []byte("-- +goose Up\nCREATE TABLE earlier (id uuid PRIMARY KEY);\n")}
	if err := db.ApplyMigrations(t.Context(), conn, files, logger); err != nil {
		t.Fatalf("apply the lower version: %v", err)
	}
	if got := column(t, pool(t, database.Owner), "SELECT to_regclass('earlier') IS NOT NULL || ''"); got[0] != "true" {
		t.Error("the lower version is not applied")
	}
}

func TestBackgroundFunctionsOfTheCleanup(t *testing.T) {
	t.Parallel()
	database := dbtest.NewMigrated(t)
	owner, app := pool(t, database.Owner), pool(t, database.App)
	alice, bob := seed(t, owner, "alice"), seed(t, owner, "bob")
	seedCleanup(t, owner, alice)
	seedCleanup(t, owner, bob)
	q := sqlcgen.New(app)
	now := time.Now().Add(time.Minute)
	lease := now.Add(time.Minute)

	scans := map[uuid.UUID]uuid.UUID{}
	for range 3 {
		rows, err := q.ClaimScan(t.Context(), sqlcgen.ClaimScanParams{Now: now, LeaseUntil: lease})
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range rows {
			scans[r.ID] = r.UserID
		}
	}
	if diff := cmp.Diff(map[uuid.UUID]uuid.UUID{alice.scan: alice.user, bob.scan: bob.user}, scans); diff != "" {
		t.Errorf("claimed scans:\n%s", diff)
	}

	claim := func() []sqlcgen.ClaimCleanupRow {
		rows, err := q.ClaimCleanup(t.Context(), sqlcgen.ClaimCleanupParams{Now: now, LeaseUntil: lease})
		if err != nil {
			t.Fatal(err)
		}
		return rows
	}
	if rows := claim(); len(rows) != 0 {
		t.Errorf("a preview is claimed: %v", rows)
	}
	if _, err := owner.Exec(t.Context(), "UPDATE cleanups SET state = 'running' WHERE id = $1", alice.cleanup); err == nil {
		t.Error("a cleanup runs without a click")
	}
	if _, err := owner.Exec(t.Context(), "UPDATE cleanups SET state = 'running', confirmed_at = now() WHERE id = $1", alice.cleanup); err != nil {
		t.Fatal(err)
	}
	want := []sqlcgen.ClaimCleanupRow{{ID: alice.cleanup, UserID: alice.user, MailboxID: alice.mailbox}}
	if diff := cmp.Diff(want, claim()); diff != "" {
		t.Errorf("claimed cleanup:\n%s", diff)
	}
	if rows := claim(); len(rows) != 0 {
		t.Errorf("claimed twice: %v", rows)
	}

	gone := func(before, previewsBefore time.Time) int64 {
		n, err := q.DeleteOldCleanup(t.Context(), sqlcgen.DeleteOldCleanupParams{Before: before, PreviewsBefore: previewsBefore})
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	past := time.Now().Add(-time.Hour)
	if n := gone(past, past); n != 0 {
		t.Errorf("new rows are deleted: %d", n)
	}
	// The preview of bob goes, the running cleanup of alice stays.
	if n := gone(past, now); n != 1 {
		t.Errorf("previews: %d", n)
	}
	if n := gone(now, past); n != 3 {
		t.Errorf("old rows: %d", n)
	}
	if left := column(t, owner, "SELECT id::text FROM scan_mails"); len(left) != 0 {
		t.Errorf("mails of a scan are left: %v", left)
	}
}

// Down of the automatic rules leaves nothing for an older program to carry out by itself.
func TestDownOfAutomaticRulesKeepsProposals(t *testing.T) {
	t.Parallel()
	database := dbtest.NewMigrated(t)
	conn, err := sql.Open("pgx", database.Owner)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	p := pool(t, database.Owner)
	seedRuns(t, p, seed(t, p, "alice"))
	provider, err := goose.NewProvider(goose.DialectPostgres, conn, os.DirFS("migrations"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.ApplyVersion(t.Context(), 20261225195500, false); err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff([]string{"proposed"}, column(t, p, "SELECT state FROM actions")); diff != "" {
		t.Error(diff)
	}
}

func TestBackgroundFunctionsOfTheAutomaticRules(t *testing.T) {
	t.Parallel()
	database := dbtest.NewMigrated(t)
	owner, app := pool(t, database.Owner), pool(t, database.App)
	alice, bob := seed(t, owner, "alice"), seed(t, owner, "bob")
	seedRuns(t, owner, alice)
	seedRuns(t, owner, bob)
	q := sqlcgen.New(app)
	now := time.Now().Add(time.Minute)
	lease := now.Add(time.Minute)

	runs := map[uuid.UUID]uuid.UUID{}
	for range 3 {
		rows, err := q.ClaimRun(t.Context(), sqlcgen.ClaimRunParams{Now: now, LeaseUntil: lease})
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range rows {
			runs[r.MailboxID] = r.UserID
		}
	}
	if diff := cmp.Diff(map[uuid.UUID]uuid.UUID{alice.mailbox: alice.user, bob.mailbox: bob.user}, runs); diff != "" {
		t.Errorf("claimed runs:\n%s", diff)
	}
	if _, err := owner.Exec(t.Context(), "UPDATE rule_runs SET state = 'running' WHERE user_id = $1", alice.user); err == nil {
		t.Error("a run works without a click")
	}

	undo := func() []sqlcgen.ClaimUndoRow {
		rows, err := q.ClaimUndo(t.Context(), sqlcgen.ClaimUndoParams{Now: now, LeaseUntil: lease})
		if err != nil {
			t.Fatal(err)
		}
		return rows
	}
	if rows := undo(); len(rows) != 0 {
		t.Errorf("claimed without a request: %v", rows)
	}
	if _, err := owner.Exec(t.Context(), `UPDATE actions SET state = 'done', undo_state = 'requested', undo_requested_at = now()
		WHERE id = $1`, alice.action); err != nil {
		t.Fatal(err)
	}
	want := []sqlcgen.ClaimUndoRow{{ID: alice.action, UserID: alice.user, MailboxID: alice.mailbox}}
	if diff := cmp.Diff(want, undo()); diff != "" {
		t.Errorf("claimed undo:\n%s", diff)
	}
	if rows := undo(); len(rows) != 0 {
		t.Errorf("claimed twice: %v", rows)
	}

	gone := func(before, previewsBefore time.Time) int64 {
		n, err := q.DeleteOldRuleRuns(t.Context(), sqlcgen.DeleteOldRuleRunsParams{Before: before, PreviewsBefore: previewsBefore})
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	past := time.Now().Add(-time.Hour)
	if _, err := owner.Exec(t.Context(), "UPDATE rule_runs SET state = 'running', confirmed_at = now() WHERE user_id = $1", alice.user); err != nil {
		t.Fatal(err)
	}
	if n := gone(past, past); n != 0 {
		t.Errorf("new rows are deleted: %d", n)
	}
	// The run of bob that nobody confirmed goes, the one of alice stays.
	if n := gone(past, now); n != 1 {
		t.Errorf("without a click: %d", n)
	}
	if n := gone(now, past); n != 1 {
		t.Errorf("old rows: %d", n)
	}
	if left := column(t, owner, "SELECT id::text FROM rule_run_mails"); len(left) != 0 {
		t.Errorf("mails of a run are left: %v", left)
	}
}
