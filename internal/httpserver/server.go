// SPDX-License-Identifier: Elastic-2.0

// Package httpserver builds the HTTP side of the server: the router, the middleware, who may call
// which route, the operations of the contract, the probes and the life cycle of the listeners.
package httpserver

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/propagation"

	"github.com/ostendorf-cloud/mail-manager/internal/api/gen"
	"github.com/ostendorf-cloud/mail-manager/internal/auth"
	"github.com/ostendorf-cloud/mail-manager/internal/events"
	"github.com/ostendorf-cloud/mail-manager/internal/mailbox"
	"github.com/ostendorf-cloud/mail-manager/internal/metrics"
	"github.com/ostendorf-cloud/mail-manager/internal/push"
	"github.com/ostendorf-cloud/mail-manager/internal/seal"
	"github.com/ostendorf-cloud/mail-manager/internal/triage"
)

const (
	readHeaderTimeout = 10 * time.Second
	idleTimeout       = 2 * time.Minute
	readTimeout       = 30 * time.Second
	writeTimeout      = 30 * time.Second
	// slowDeadline is the time of the one request that waits for the model: reading the mail and
	// modelTimeout, with room for the answer.
	slowDeadline = 155 * time.Second
	// maxBodyBytes is the largest request body the server reads.
	maxBodyBytes = 1 << 20
)

// Options are the inputs of the router.
type Options struct {
	// Logger writes the request log. The default is slog.Default().
	Logger *slog.Logger
	// MeterProvider measures the requests. The default measures nothing.
	MeterProvider metric.MeterProvider
	// KeepAlive is how often the event stream sends a comment line and checks the session.
	// Default 20s.
	KeepAlive time.Duration
	// Lifecycle tells /readyz about the shutdown. The default never ends.
	Lifecycle *Lifecycle
	// NewID makes a request ID. The default is 16 random bytes in hex.
	NewID func() string

	Pool   *pgxpool.Pool
	Auth   *auth.Service
	Cipher *seal.Cipher
	// Dialer connects to the mailbox for what a request reads live.
	Dialer *mailbox.Dialer
	// Events feeds the event stream.
	Events *events.Bus
	// Triage asks the model for replies. It is nil without a model.
	Triage *triage.Triage
	// Metrics counts the requests to the model. It is needed with Triage.
	Metrics *metrics.Metrics
	// Push sends web push. It is nil when notifications are off.
	Push *push.Sender
	// Now is the clock, time.Now when nil.
	Now func() time.Time

	// AppURL is the address of the web app, the only allowed origin.
	AppURL string
	// AllowedHosts are the values of the Host header that are answered, besides the probes.
	AllowedHosts       []string
	TrustedProxyHeader string
}

type server struct {
	Options
	limits limits
}

// New builds the handler of the API with its middleware: telemetry, request ID, request log,
// recovery from a panic, security headers, the check of the host, CORS and a limit on the body.
// Every route needs a session unless access.go says otherwise.
func New(opts Options) http.Handler {
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	if opts.MeterProvider == nil {
		opts.MeterProvider = noop.NewMeterProvider()
	}
	if opts.Lifecycle == nil {
		opts.Lifecycle = NewLifecycle()
	}
	if opts.NewID == nil {
		opts.NewID = newRequestID
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	s := &server{Options: opts, limits: newLimits(opts.Now)}

	mux := http.NewServeMux()
	guarded := &guardedMux{mux: mux, server: s}
	var ping func(context.Context) error
	if opts.Pool != nil {
		ping = opts.Pool.Ping
	}
	guarded.HandleFunc("GET /healthz", healthz)
	guarded.HandleFunc("GET /readyz", readyz(opts.Lifecycle, ping))
	s.mountByHand(guarded)

	strict := gen.NewStrictHandlerWithOptions(&api{s}, nil, gen.StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  requestError,
		ResponseErrorHandlerFunc: responseError,
	})
	gen.HandlerWithOptions(strict, gen.StdHTTPServerOptions{BaseRouter: guarded, ErrorHandlerFunc: requestError})

	// Directly around the mux, so the matched route reaches the metrics.
	routed := otelhttp.RouteMiddleware(mux)
	router := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, pattern := mux.Handler(r); pattern == "" {
			notMatched(mux, w, r)
			return
		}
		routed.ServeHTTP(w, r)
	})
	route := func(r *http.Request) string {
		if _, pattern := mux.Handler(r); pattern != "" {
			return pattern
		}
		return "unmatched"
	}

	return chain(router,
		telemetryMiddleware(opts.MeterProvider),
		requestIDMiddleware(opts.Logger, opts.NewID),
		logMiddleware(route),
		recoverMiddleware(),
		securityHeadersMiddleware(),
		hostMiddleware(opts.AllowedHosts),
		corsMiddleware(opts.AppURL),
		bodyLimitMiddleware(),
	)
}

// telemetryMiddleware measures every request and reads the trace of an incoming traceparent.
func telemetryMiddleware(provider metric.MeterProvider) Middleware {
	return func(next http.Handler) http.Handler {
		return otelhttp.NewHandler(next, "api",
			otelhttp.WithRouteTracking(),
			otelhttp.WithMeterProvider(provider),
			otelhttp.WithPropagators(propagation.TraceContext{}),
		)
	}
}

// NewServer wraps a handler in an http.Server with the timeouts every server of the process uses.
func NewServer(addr string, h http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           h,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
	}
}
