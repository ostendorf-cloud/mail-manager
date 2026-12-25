// SPDX-License-Identifier: Elastic-2.0

// Package dbtest gives tests a real PostgreSQL without a container engine. It starts a private
// server with initdb and pg_ctl from the PATH (mise install) in a temporary directory, or uses the
// server at MAIL_MANAGER_TEST_DATABASE_URL, whose user is a superuser.
//
// Every database has the roles of build/postgres/roles.sql, so a test connects as the owner of the
// schema or as the role of the server, which row-level security binds.
//
// Use it from TestMain: os.Exit(dbtest.Run(m)).
package dbtest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ostendorf-cloud/mail-manager/internal/db"
)

const (
	startTimeout = 90 * time.Second
	stopTimeout  = 60 * time.Second

	urlVariable = "MAIL_MANAGER_TEST_DATABASE_URL"
	ownerRole   = "mail_manager_owner"
	appRole     = "mail_manager_app"
	// rolesLock keeps two test binaries that share one server from creating the roles at once.
	rolesLock = 7460001

	privatePrefix = "mm-pg-"
	// The port only names the socket file, the server listens on no address.
	privatePort = "5432"
	// maxSocketPath is the longest path of a Unix socket on macOS. Linux allows a few bytes more.
	maxSocketPath = 103
	admin         = "postgres"
)

// DB is one database of a test.
type DB struct {
	// Admin connects as a superuser, Owner as the owner of the schema and App as the server.
	Admin, Owner, App string
}

type server struct {
	admin    *url.URL
	template string
	stop     func(context.Context)
}

// shared is set before the tests start and only read by them.
var shared *server

// Run starts one PostgreSQL for the tests of a package, migrates a template database and runs the
// tests.
func Run(m *testing.M) int {
	ctx, cancel := context.WithTimeout(context.Background(), startTimeout)
	defer cancel()
	s, err := start(ctx)
	if err != nil {
		fmt.Fprintln(os.Stderr, "dbtest: start postgres:", err)
		return 1
	}
	defer s.stop(ctx)
	if err := s.createTemplate(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "dbtest: prepare the template database:", err)
		return 1
	}
	shared = s
	return m.Run()
}

// New returns an empty database: no migration ran.
func New(t testing.TB) DB {
	t.Helper()
	return need(t).database(t, "")
}

// NewMigrated returns a database with every migration applied.
func NewMigrated(t testing.TB) DB {
	t.Helper()
	s := need(t)
	return s.database(t, s.template)
}

func need(t testing.TB) *server {
	t.Helper()
	if shared == nil {
		t.Fatal("dbtest needs TestMain to call dbtest.Run")
	}
	return shared
}

func start(ctx context.Context) (*server, error) {
	var s *server
	var err error
	if raw := os.Getenv(urlVariable); raw != "" {
		// The errors of the parser are dropped: they can hold the password.
		u, perr := url.Parse(raw)
		if perr != nil {
			return nil, errors.New(urlVariable + " is not a URL")
		}
		s = &server{admin: u, stop: func(context.Context) {}}
	} else if s, err = startPrivate(ctx); err != nil {
		return nil, err
	}
	if err := s.createRoles(ctx); err != nil {
		s.stop(ctx)
		return nil, err
	}
	return s, nil
}

// startPrivate starts a PostgreSQL of this test binary alone. It listens only on a Unix socket in a
// directory with mode 0700, which makes "trust" safe.
func startPrivate(ctx context.Context) (*server, error) {
	initdb, errInitdb := exec.LookPath("initdb")
	pgCtl, errPgCtl := exec.LookPath("pg_ctl")
	if err := errors.Join(errInitdb, errPgCtl); err != nil {
		return nil, fmt.Errorf("no PostgreSQL: run mise install, or set %s: %w", urlVariable, err)
	}
	dir, err := os.MkdirTemp("", privatePrefix)
	if err != nil {
		return nil, fmt.Errorf("make the directory of postgres: %w", err)
	}
	if len(filepath.Join(dir, ".s.PGSQL."+privatePort)) > maxSocketPath {
		_ = os.RemoveAll(dir)
		return nil, errors.New("the path of the socket is too long: set a shorter TMPDIR")
	}
	data, log := filepath.Join(dir, "data"), filepath.Join(dir, "log")
	out, err := exec.CommandContext(ctx, initdb, "-D", data, "-U", admin, "--auth=trust", "--no-sync", //nolint:gosec // The program of the developer's PATH.
		"--encoding=UTF8", "--locale-provider=builtin", "--locale=C.UTF-8").CombinedOutput()
	if err != nil {
		_ = os.RemoveAll(dir)
		return nil, fmt.Errorf("initdb: %w\n%s", err, out)
	}
	stop := func(ctx context.Context) {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), stopTimeout)
		defer cancel()
		_ = exec.CommandContext(ctx, pgCtl, "-D", data, "-m", "immediate", "-w", "stop").Run() //nolint:gosec // See above.
		_ = os.RemoveAll(dir)
	}
	// pg_ctl hands the options to a shell. Without -l the server inherits the output pipe and
	// CombinedOutput does not return.
	options := "-c listen_addresses='' -k '" + strings.ReplaceAll(dir, "'", `'\''`) + "' -p " + privatePort +
		" -c fsync=off -c synchronous_commit=off -c full_page_writes=off"
	out, err = exec.CommandContext(ctx, pgCtl, "-D", data, "-w", "-l", log, "-o", options, "start").CombinedOutput() //nolint:gosec // See above.
	if err != nil {
		stop(ctx)
		return nil, fmt.Errorf("start postgres: %w\n%s", err, out)
	}
	query := url.Values{"host": {dir}, "port": {privatePort}, "sslmode": {"disable"}}
	return &server{
		admin: &url.URL{Scheme: "postgres", User: url.User(admin), Path: "/" + admin, RawQuery: strings.ReplaceAll(query.Encode(), "+", "%20")},
		stop:  stop,
	}, nil
}

func (s *server) url(role, database string) string {
	u := *s.admin
	if role != "" {
		u.User = url.UserPassword(role, role)
	}
	u.Path, u.RawPath = "/"+database, ""
	return u.String()
}

func (s *server) exec(ctx context.Context, database string, statements ...string) error {
	conn, err := pgx.Connect(ctx, s.url("", database))
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	defer func() { _ = conn.Close(context.WithoutCancel(ctx)) }()
	for _, statement := range statements {
		if _, err := conn.Exec(ctx, statement); err != nil {
			return fmt.Errorf("%s: %w", statement, err)
		}
	}
	return nil
}

func repoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("go.mod not found")
		}
		dir = parent
	}
}

func (s *server) createRoles(ctx context.Context) error {
	root, err := repoRoot()
	if err != nil {
		return err
	}
	script, err := os.ReadFile(filepath.Join(root, "build", "postgres", "roles.sql")) //nolint:gosec // A fixed path in the repository.
	if err != nil {
		return fmt.Errorf("read the roles: %w", err)
	}
	return s.exec(ctx, strings.TrimPrefix(s.admin.Path, "/"),
		fmt.Sprintf("SELECT pg_advisory_lock(%d)", rolesLock), string(script))
}

func name(prefix string) string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return prefix + hex.EncodeToString(b)
}

func (s *server) create(ctx context.Context, database, template string) error {
	statement := "CREATE DATABASE " + database + " OWNER " + ownerRole
	if template != "" {
		statement += " TEMPLATE " + template
	}
	admin := strings.TrimPrefix(s.admin.Path, "/")
	statements := []string{statement}
	if template == "" {
		if err := s.exec(ctx, admin, statement); err != nil {
			return err
		}
		return s.exec(ctx, database, "ALTER SCHEMA public OWNER TO "+ownerRole)
	}
	return s.exec(ctx, admin, statements...)
}

func (s *server) createTemplate(ctx context.Context) error {
	template := name("mm_template_")
	if err := s.create(ctx, template, ""); err != nil {
		return err
	}
	if err := db.Migrate(ctx, s.url(ownerRole, template), slog.New(slog.DiscardHandler)); err != nil {
		return err
	}
	s.template = template
	return nil
}

func (s *server) database(t testing.TB, template string) DB {
	t.Helper()
	database := name("mm_test_")
	if err := s.create(t.Context(), database, template); err != nil {
		t.Fatalf("create a database: %v", err)
	}
	// A private server is removed as a whole. On a server from outside the database goes.
	if os.Getenv(urlVariable) != "" {
		t.Cleanup(func() {
			ctx, cancel := context.WithTimeout(context.Background(), stopTimeout)
			defer cancel()
			if err := s.exec(ctx, strings.TrimPrefix(s.admin.Path, "/"), "DROP DATABASE IF EXISTS "+database+" WITH (FORCE)"); err != nil {
				t.Logf("drop the database: %v", err)
			}
		})
	}
	return DB{Admin: s.url("", database), Owner: s.url(ownerRole, database), App: s.url(appRole, database)}
}
