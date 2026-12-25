// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"context"
	"errors"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ostendorf-cloud/mail-manager/internal/api/gen"
	"github.com/ostendorf-cloud/mail-manager/internal/auth"
)

// publicRoutes need no session. Every route that is not listed here needs a session.
var publicRoutes = []string{
	"GET /healthz",
	"GET /readyz",
	"GET /v1/auth/login",
	"GET /v1/auth/callback",
}

// guardedMux registers every route behind the check of who calls.
type guardedMux struct {
	mux    *http.ServeMux
	server *server
}

func (g *guardedMux) HandleFunc(pattern string, h func(http.ResponseWriter, *http.Request)) {
	if pattern == slowRoute {
		h = patient(h)
	}
	g.mux.HandleFunc(pattern, g.server.guard(pattern, h))
}

func (g *guardedMux) ServeHTTP(w http.ResponseWriter, r *http.Request) { g.mux.ServeHTTP(w, r) }

// slowRoute waits for the model, longer than the timeouts of the server.
const slowRoute = "POST /v1/messages/{message_id}/reply-proposals"

// patient moves both deadlines of the connection for one request. The read deadline counts too: when
// it passes, the server takes the client for gone.
func patient(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rc := http.NewResponseController(w)
		deadline := time.Now().Add(slowDeadline)
		// Only a writer without a connection, as in a test, has no deadline.
		_ = rc.SetReadDeadline(deadline)
		_ = rc.SetWriteDeadline(deadline)
		next(w, r)
	}
}

type userKey struct{}

func userFrom(ctx context.Context) auth.User {
	u, _ := ctx.Value(userKey{}).(auth.User)
	return u
}

func writing(method string) bool {
	return method != http.MethodGet && method != http.MethodHead && method != http.MethodOptions
}

func (s *server) clientKey(r *http.Request) string { return auth.ClientKey(r, s.TrustedProxyHeader) }

// guard lets a request reach its route when the caller may call it. Whether an object belongs to
// the person is checked by every route: each reads and writes in a transaction of that person.
func (s *server) guard(pattern string, next http.HandlerFunc) http.HandlerFunc {
	if slices.Contains(publicRoutes, pattern) {
		return next
	}
	return func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" && origin != s.AppURL {
			writeForbidden(w, "This origin is not allowed.")
			return
		}
		cookie, err := r.Cookie(s.Auth.SessionCookieName())
		if err != nil {
			writeUnauthenticated(w)
			return
		}
		user, err := s.Auth.Authenticate(r.Context(), cookie.Value)
		if errors.Is(err, auth.ErrUnauthenticated) {
			writeUnauthenticated(w)
			return
		}
		if err != nil {
			writeInternal(w, r, "checking the session failed", err)
			return
		}
		// A browser names the origin of every writing request, so one without it is not the app.
		if writing(r.Method) && origin == "" {
			writeForbidden(w, "The Origin header is missing.")
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), userKey{}, user)))
	}
}

func writeRateLimited(w http.ResponseWriter, retry time.Duration) {
	w.Header().Set("Retry-After", strconv.Itoa(int(retry/time.Second)+1))
	WriteProblem(w, http.StatusTooManyRequests, gen.ProblemCodeRateLimited, "Too many requests", "")
}

// limits are the rate limits of the process.
type limits struct {
	signIn, connect, reply *auth.Limiter
}

func newLimits(now func() time.Time) limits {
	return limits{
		signIn:  auth.NewLimiter(20, time.Minute, now),
		connect: auth.NewLimiter(5, 10*time.Minute, now),
		reply:   auth.NewLimiter(10, 10*time.Minute, now),
	}
}

func securityHeadersMiddleware() Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := w.Header()
			h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
			h.Set("Strict-Transport-Security", "max-age=31536000")
			h.Set("X-Content-Type-Options", "nosniff")
			h.Set("Referrer-Policy", "same-origin")
			h.Set("Cache-Control", "no-store")
			next.ServeHTTP(w, r)
		})
	}
}

// hostMiddleware answers only the configured hosts, which stops DNS rebinding. The probes are
// called by address. No list means no check.
func hostMiddleware(allowed []string) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			probe := r.URL.Path == "/healthz" || r.URL.Path == "/readyz"
			if len(allowed) > 0 && !probe && !hostAllowed(allowed, r.Host) {
				WriteProblem(w, http.StatusMisdirectedRequest, gen.ProblemCodeInvalidRequest, "This host is not served", "")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// hostAllowed compares a Host header with the list. An entry without a port allows every port.
func hostAllowed(allowed []string, host string) bool {
	name, _, err := net.SplitHostPort(host)
	if err != nil {
		name = strings.Trim(host, "[]")
	}
	return slices.ContainsFunc(allowed, func(a string) bool {
		return strings.EqualFold(a, host) || strings.EqualFold(a, name)
	})
}

// corsMiddleware lets the web app, which has an origin of its own, call the API with the session.
func corsMiddleware(origin string) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if origin == "" || r.Header.Get("Origin") != origin {
				next.ServeHTTP(w, r)
				return
			}
			h := w.Header()
			h.Add("Vary", "Origin")
			h.Set("Access-Control-Allow-Origin", origin)
			h.Set("Access-Control-Allow-Credentials", "true")
			if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
				h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE")
				h.Set("Access-Control-Allow-Headers", "Content-Type")
				h.Set("Access-Control-Max-Age", "600")
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
