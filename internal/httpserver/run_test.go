// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"testing"
	"time"

	"github.com/ostendorf-cloud/mail-manager/internal/httpserver"
)

// client opens a new connection for every request, so no kept connection holds the shutdown back.
var client = &http.Client{Transport: &http.Transport{DisableKeepAlives: true}}

// get calls a URL and returns the status and the body.
func get(ctx context.Context, url string) (int, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, "", err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	return resp.StatusCode, string(body), err
}

func eventually(t *testing.T, what string, check func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !check() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// TestRunShutsDownGracefully proves the order of a stop: readiness fails first, the request that
// is running still finishes, then the server returns nil.
func TestRunShutsDownGracefully(t *testing.T) {
	t.Parallel()

	lc := httpserver.NewLifecycle()
	started := make(chan struct{})
	release := make(chan struct{})
	mux := http.NewServeMux()
	mux.HandleFunc("GET /slow", func(w http.ResponseWriter, _ *http.Request) {
		close(started)
		<-release
		_, _ = w.Write([]byte("done"))
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, _ *http.Request) {
		select {
		case <-lc.Done():
			w.WriteHeader(http.StatusServiceUnavailable)
		default:
		}
	})

	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	svc, err := httpserver.Listen(ctx, httpserver.NewServer("127.0.0.1:0", mux))
	if err != nil {
		t.Fatalf("Listen() error = %v", err)
	}
	base := "http://" + svc.Listener.Addr().String()

	exited := make(chan error, 1)
	go func() {
		exited <- httpserver.Run(ctx, slog.New(slog.DiscardHandler), 5*time.Second, 300*time.Millisecond, lc, svc)
	}()

	type answer struct {
		status int
		body   string
		err    error
	}
	slow := make(chan answer, 1)
	go func() {
		status, body, err := get(context.Background(), base+"/slow")
		slow <- answer{status, body, err}
	}()
	<-started

	stop() // The stop signal.

	// During the drain delay the listener still accepts and readiness fails.
	eventually(t, "readiness to fail", func() bool {
		status, _, err := get(context.Background(), base+"/readyz")
		return err == nil && status == http.StatusServiceUnavailable
	})
	select {
	case err := <-exited:
		t.Fatalf("Run() returned %v while a request was running", err)
	default:
	}

	close(release)
	got := <-slow
	if got.err != nil || got.status != http.StatusOK || got.body != "done" {
		t.Errorf("the running request = %+v, want 200 done", got)
	}
	select {
	case err := <-exited:
		if err != nil {
			t.Errorf("Run() = %v, want nil after a clean stop", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run() did not return after the request finished")
	}
	if _, _, err := get(context.Background(), base+"/readyz"); err == nil {
		t.Error("the listener still accepts after the shutdown")
	}
}

func TestRunGivesUpAtTheDeadline(t *testing.T) {
	t.Parallel()

	started := make(chan struct{})
	mux := http.NewServeMux()
	mux.HandleFunc("GET /stuck", func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
		w.WriteHeader(http.StatusOK)
	})
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	svc, err := httpserver.Listen(ctx, httpserver.NewServer("127.0.0.1:0", mux))
	if err != nil {
		t.Fatalf("Listen() error = %v", err)
	}
	exited := make(chan error, 1)
	go func() {
		exited <- httpserver.Run(ctx, slog.New(slog.DiscardHandler), 100*time.Millisecond, 0, httpserver.NewLifecycle(), svc)
	}()
	go func() { _, _, _ = get(context.Background(), "http://"+svc.Listener.Addr().String()+"/stuck") }()
	<-started
	stop()

	select {
	case err := <-exited:
		if err == nil {
			t.Error("Run() = nil, want the deadline error")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run() did not return at the deadline")
	}
}

func TestListenFailsOnABusyAddress(t *testing.T) {
	t.Parallel()
	first, err := httpserver.Listen(t.Context(), httpserver.NewServer("127.0.0.1:0", http.NewServeMux()))
	if err != nil {
		t.Fatalf("Listen() error = %v", err)
	}
	t.Cleanup(func() { _ = first.Listener.Close() })
	if _, err := httpserver.Listen(t.Context(), httpserver.NewServer(first.Listener.Addr().String(), http.NewServeMux())); err == nil {
		t.Error("Listen() on a busy address = nil, want an error")
	}
}
