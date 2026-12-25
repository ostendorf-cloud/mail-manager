// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"
)

// Lifecycle tells the handlers that the server is shutting down.
type Lifecycle struct {
	once sync.Once
	done chan struct{}
}

// NewLifecycle returns a lifecycle that has not begun to shut down.
func NewLifecycle() *Lifecycle { return &Lifecycle{done: make(chan struct{})} }

// Begin marks the start of the shutdown. Calling it again does nothing.
func (l *Lifecycle) Begin() { l.once.Do(func() { close(l.done) }) }

// Done is closed when the shutdown has begun.
func (l *Lifecycle) Done() <-chan struct{} { return l.done }

// Service is a server with the listener it serves on.
type Service struct {
	Server   *http.Server
	Listener net.Listener
}

// Listen opens the listener of a server on its address.
func Listen(ctx context.Context, s *http.Server) (Service, error) {
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", s.Addr)
	if err != nil {
		return Service{}, fmt.Errorf("listen on %s: %w", s.Addr, err)
	}
	return Service{Server: s, Listener: ln}, nil
}

// Run serves every service until ctx ends or one of them fails. Then it marks the shutdown in lc,
// so /readyz fails, waits for the drain delay so a load balancer notices, stops accepting, waits
// for running requests up to the deadline and returns. A clean stop returns nil.
func Run(ctx context.Context, logger *slog.Logger, deadline, drain time.Duration, lc *Lifecycle, services ...Service) error {
	failed := make(chan error, len(services))
	var wg sync.WaitGroup
	for _, svc := range services {
		logger.InfoContext(ctx, "listening", "addr", svc.Listener.Addr().String())
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := svc.Server.Serve(svc.Listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
				failed <- fmt.Errorf("serve %s: %w", svc.Server.Addr, err)
			}
		}()
	}

	var runErr error
	signaled := false
	select {
	case <-ctx.Done():
		signaled = true
		logger.InfoContext(ctx, "shutting down")
	case runErr = <-failed:
	}
	lc.Begin()
	// A server that failed has nothing left to drain.
	if drain > 0 && signaled {
		logger.InfoContext(ctx, "draining", "delay", drain.String())
		select {
		case <-time.After(drain):
		case err := <-failed:
			runErr = errors.Join(runErr, err)
		}
	}

	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), deadline)
	defer cancel()
	for _, svc := range services {
		if err := svc.Server.Shutdown(shutdownCtx); err != nil {
			runErr = errors.Join(runErr, fmt.Errorf("shut down %s: %w", svc.Server.Addr, err))
			_ = svc.Server.Close()
		}
	}
	wg.Wait()
	return runErr
}
