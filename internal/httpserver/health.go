// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"time"

	"github.com/ostendorf-cloud/mail-manager/internal/api/gen"
)

// healthz says the process lives. It checks nothing else.
func healthz(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"status":"ok"}`))
}

// readyTimeout bounds the check of the database.
const readyTimeout = 2 * time.Second

// readyz says the process can serve. It fails once the shutdown has begun, so a load balancer
// stops sending requests while the running ones finish, and while the database does not answer.
func readyz(lc *Lifecycle, ping func(context.Context) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-lc.Done():
			WriteProblem(w, http.StatusServiceUnavailable, gen.ProblemCodeUnavailable, "Not ready", "The server is shutting down.")
			return
		default:
		}
		if ping != nil {
			ctx, cancel := context.WithTimeout(r.Context(), readyTimeout)
			defer cancel()
			if err := ping(ctx); err != nil {
				loggerFrom(r.Context()).WarnContext(r.Context(), "the database does not answer", "error", err)
				WriteProblem(w, http.StatusServiceUnavailable, gen.ProblemCodeUnavailable, "Not ready", "The database does not answer.")
				return
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ready"}`))
	}
}

// HealthcheckWithin calls Healthcheck again every half second until it passes or the wait is over.
// A pod that has just started can wait a moment before the network policy lets it through, so the
// probe of the chart test sets a wait. Without a wait it is Healthcheck.
func HealthcheckWithin(ctx context.Context, listenAddr string, wait time.Duration) error {
	deadline := time.Now().Add(wait)
	for {
		err := Healthcheck(ctx, listenAddr)
		if err == nil || !time.Now().Before(deadline) {
			return err
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(500 * time.Millisecond):
		}
	}
}

// Healthcheck calls /healthz of the server that listens on listenAddr. It is the container health
// check: the image has no shell and no curl.
func Healthcheck(ctx context.Context, listenAddr string) error {
	host, port, err := net.SplitHostPort(listenAddr)
	if err != nil {
		return fmt.Errorf("parse listen address: %w", err)
	}
	if ip := net.ParseIP(host); host == "" || (ip != nil && ip.IsUnspecified()) {
		host = "127.0.0.1"
	}

	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+net.JoinHostPort(host, port)+"/healthz", nil)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("call healthz: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("healthz answered %d", resp.StatusCode)
	}
	return nil
}
