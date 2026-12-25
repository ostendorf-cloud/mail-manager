// SPDX-License-Identifier: Elastic-2.0

package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"io"
	"maps"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/ostendorf-cloud/mail-manager/internal/db/dbtest"
)

func TestMain(m *testing.M) { os.Exit(dbtest.Run(m)) }

func noEnv(string) (string, bool) { return "", false }

func TestUsage(t *testing.T) {
	t.Parallel()
	// No environment is set: a wrong call must not complain about it.
	for _, args := range [][]string{nil, {"nonsense"}, {"serve", "extra"}} {
		var stderr bytes.Buffer
		if got := run(args, noEnv, &bytes.Buffer{}, &stderr); got != 2 {
			t.Errorf("run(%v) = %d, want 2", args, got)
		}
		if !strings.Contains(stderr.String(), "usage:") {
			t.Errorf("run(%v) printed %q, want the usage", args, stderr.String())
		}
	}
}

func TestVersionNeedsNoConfiguration(t *testing.T) {
	t.Parallel()
	for _, arg := range []string{"version", "--version"} {
		var stdout bytes.Buffer
		if got := run([]string{arg}, noEnv, &stdout, &bytes.Buffer{}); got != 0 {
			t.Errorf("run(%s) = %d, want 0", arg, got)
		}
		if want := program + " dev (unknown)\n"; stdout.String() != want {
			t.Errorf("run(%s) printed %q, want %q", arg, stdout.String(), want)
		}
	}
}

func TestBadConfigurationExitsWithOne(t *testing.T) {
	t.Parallel()
	env := func(key string) (string, bool) { return "loud", key == "MAIL_MANAGER_LOG_LEVEL" }
	var stdout bytes.Buffer
	if got := run([]string{"serve"}, env, &stdout, &bytes.Buffer{}); got != 1 {
		t.Errorf("run(serve) = %d, want 1", got)
	}
	if !strings.Contains(stdout.String(), "MAIL_MANAGER_LOG_LEVEL") {
		t.Errorf("the log %q does not name the setting", stdout.String())
	}
}

func TestHealthcheck(t *testing.T) {
	t.Parallel()
	ok := func(addr string) func(string) (string, bool) {
		return func(key string) (string, bool) { return addr, key == "MAIL_MANAGER_LISTEN_ADDR" }
	}
	if got := run([]string{"healthcheck"}, ok("127.0.0.1:1"), &bytes.Buffer{}, &bytes.Buffer{}); got != 1 {
		t.Errorf("run(healthcheck) with nothing listening = %d, want 1", got)
	}
}

// freeAddr returns an address on the loopback interface that nothing listens on.
func freeAddr(t *testing.T) string {
	t.Helper()
	var lc net.ListenConfig
	ln, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	addr := ln.Addr().String()
	if err := ln.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	return addr
}

// client opens a new connection for every request. A kept connection that is still new for the
// server would hold the shutdown back, which says nothing about the code under test.
var client = &http.Client{Transport: &http.Transport{DisableKeepAlives: true}}

func fetch(ctx context.Context, url string) (int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	_ = resp.Body.Close()
	return resp.StatusCode, nil
}

// TestServeAnswersAndStopsOnSIGTERM starts the whole server, calls it, sends SIGTERM to the test
// process and expects exit code 0. It is not parallel: a signal reaches the whole process.
func TestServeAnswersAndStopsOnSIGTERM(t *testing.T) {
	serveAndStop(t, nil)
}

// TestServeStopsWhenNothingTakesTheMetrics does the same with an OTLP endpoint that nothing
// listens on: the last export fails, and the exit code stays 0.
func TestServeStopsWhenNothingTakesTheMetrics(t *testing.T) {
	endpoint := "http://" + freeAddr(t)
	// The SDK reads the endpoint from the environment of the process.
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", endpoint)
	log := serveAndStop(t, map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": endpoint})
	if !strings.Contains(log, "telemetry flush failed") {
		t.Errorf("the log %q does not name the failed flush", log)
	}
}

// serveAndStop runs the server with the settings in extra, calls it, stops it and returns the log.
func serveAndStop(t *testing.T, extra map[string]string) string {
	t.Helper()
	api, metrics := freeAddr(t), freeAddr(t)
	database := dbtest.New(t)
	env := map[string]string{
		"MAIL_MANAGER_LISTEN_ADDR": api, "MAIL_MANAGER_METRICS_ADDR": metrics, "MAIL_MANAGER_SHUTDOWN_TIMEOUT": "5s",
		"MAIL_MANAGER_DATABASE_URL": database.App, "MAIL_MANAGER_MIGRATE_DATABASE_URL": database.Owner, "MAIL_MANAGER_PUBLIC_URL": "http://" + api, "MAIL_MANAGER_APP_URL": "http://127.0.0.1:3000",
		"MAIL_MANAGER_OIDC_ISSUER": "http://127.0.0.1:1", "MAIL_MANAGER_OIDC_CLIENT_ID": "client", "MAIL_MANAGER_OIDC_CLIENT_SECRET": "secret",
		"MAIL_MANAGER_ALLOWED_EMAILS": "ada@example.com", "MAIL_MANAGER_SECRETS_ENCRYPTION_KEY": base64.StdEncoding.EncodeToString(make([]byte, 32)),
	}
	maps.Copy(env, extra)
	getenv := func(key string) (string, bool) { v, ok := env[key]; return v, ok }

	// The server does not migrate by itself.
	if code := run([]string{"migrate"}, getenv, io.Discard, io.Discard); code != 0 {
		t.Fatalf("run(migrate) = %d", code)
	}

	var stdout bytes.Buffer
	exit := make(chan int, 1)
	go func() { exit <- run([]string{"serve"}, getenv, &lockedWriter{w: &stdout}, &bytes.Buffer{}) }()

	for _, url := range []string{"http://" + api + "/healthz", "http://" + api + "/readyz", "http://" + metrics + "/metrics"} {
		deadline := time.Now().Add(5 * time.Second)
		for {
			status, err := fetch(t.Context(), url)
			if err == nil {
				if status != http.StatusOK {
					t.Errorf("GET %s = %d, want 200", url, status)
				}
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("GET %s never answered: %v", url, err)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}

	if err := syscall.Kill(syscall.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatalf("send SIGTERM: %v", err)
	}
	select {
	case code := <-exit:
		if code != 0 {
			t.Errorf("exit code = %d, want 0", code)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the server did not stop after SIGTERM")
	}
	return stdout.String()
}

// lockedWriter lets the test read what the server logs while it runs.
type lockedWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (l *lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(p)
}
