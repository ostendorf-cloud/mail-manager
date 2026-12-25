// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/ostendorf-cloud/mail-manager/internal/auth"
)

// mountByHand registers the routes the generator leaves out: redirects and cookies, and a stream.
func (s *server) mountByHand(mux *guardedMux) {
	mux.HandleFunc("GET /v1/auth/login", s.startSignIn)
	mux.HandleFunc("GET /v1/auth/callback", s.finishSignIn)
	mux.HandleFunc("POST /v1/auth/logout", s.signOut)
	mux.HandleFunc("GET /v1/events", s.streamEvents)
}

func locale(value string) string {
	if value == "de-DE" {
		return value
	}
	return "en-US"
}

func (s *server) startSignIn(w http.ResponseWriter, r *http.Request) {
	if ok, retry := s.limits.signIn.Allow(s.clientKey(r)); !ok {
		writeRateLimited(w, retry)
		return
	}
	language := locale(r.URL.Query().Get("locale"))
	target, cookie, err := s.Auth.Start(r.Context(), language)
	if err != nil {
		loggerFrom(r.Context()).ErrorContext(r.Context(), "starting the sign-in failed", "error", err)
		s.toSignInPage(w, r, language, "unavailable")
		return
	}
	http.SetCookie(w, cookie)
	http.Redirect(w, r, target, http.StatusFound) //nolint:gosec // The address of the configured provider.
}

// toSignInPage sends the browser back to the web app with the code of what went wrong.
func (s *server) toSignInPage(w http.ResponseWriter, r *http.Request, language, code string) {
	http.Redirect(w, r, s.AppURL+"/"+language+"/sign-in?"+url.Values{"error": {code}}.Encode(), http.StatusFound) //nolint:gosec // The configured web app; language is one of two.
}

func (s *server) finishSignIn(w http.ResponseWriter, r *http.Request) {
	if ok, retry := s.limits.signIn.Allow(s.clientKey(r)); !ok {
		writeRateLimited(w, retry)
		return
	}
	state := r.URL.Query().Get("state")
	name := s.Auth.LoginCookieName(state)
	var verifier string
	if c, err := r.Cookie(name); err == nil {
		verifier = c.Value
	}
	http.SetCookie(w, s.Auth.Cookie(name, "", 0))
	result, err := s.Auth.Finish(r.Context(), state, r.URL.Query().Get("code"), verifier)
	switch {
	case errors.Is(err, auth.ErrNotAllowed):
		loggerFrom(r.Context()).WarnContext(r.Context(), "a sign-in was refused: the address is not verified or not allowed")
		s.toSignInPage(w, r, result.Locale, "not_allowed")
	case errors.Is(err, auth.ErrSignIn):
		loggerFrom(r.Context()).WarnContext(r.Context(), "a sign-in failed", "error", err)
		s.toSignInPage(w, r, result.Locale, "failed")
	case err != nil:
		loggerFrom(r.Context()).ErrorContext(r.Context(), "a sign-in failed", "error", err)
		s.toSignInPage(w, r, result.Locale, "unavailable")
	default:
		http.SetCookie(w, result.Session)
		http.Redirect(w, r, s.AppURL+"/"+result.Locale, http.StatusFound)
	}
}

func (s *server) signOut(w http.ResponseWriter, r *http.Request) {
	if err := s.Auth.SignOut(r.Context(), userFrom(r.Context()).SessionID); err != nil {
		writeInternal(w, r, "signing out failed", err)
		return
	}
	http.SetCookie(w, s.Auth.Cookie(s.Auth.SessionCookieName(), "", 0))
	w.WriteHeader(http.StatusNoContent)
}

const (
	// defaultKeepAlive is how often the event stream sends a comment line.
	defaultKeepAlive = 20 * time.Second
	// writeDeadline is how long one write to the stream may take.
	writeDeadline = 10 * time.Second
)

// streamEvents sends the topics that changed. The stream ends when the client goes, when the
// shutdown begins or when the person may no longer read.
func (s *server) streamEvents(w http.ResponseWriter, r *http.Request) {
	id := userFrom(r.Context()).ID
	rc := http.NewResponseController(w)
	// Every write has a deadline: a client that stops reading must not hold the stream for ever.
	write := func(text string) error {
		_ = rc.SetWriteDeadline(time.Now().Add(writeDeadline))
		if _, err := io.WriteString(w, text); err != nil {
			return err
		}
		return rc.Flush()
	}
	ctx := r.Context()
	topics := s.Events.Subscribe(ctx, id)
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	// The server has a read timeout, which would end the stream.
	_ = rc.SetReadDeadline(time.Time{})
	if err := write(": connected\n\n"); err != nil {
		return
	}
	ticker := time.NewTicker(cmp.Or(s.KeepAlive, defaultKeepAlive))
	defer ticker.Stop()
	for {
		var err error
		select {
		case <-ctx.Done():
			return
		case <-s.Lifecycle.Done():
			return
		case <-ticker.C:
			// The session may have ended or the address left the list since the stream began.
			if c, cerr := r.Cookie(s.Auth.SessionCookieName()); cerr != nil {
				return
			} else if _, aerr := s.Auth.Authenticate(ctx, c.Value); aerr != nil {
				return
			}
			err = write(": keep-alive\n\n")
		case topic, open := <-topics:
			if !open {
				return
			}
			err = write(fmt.Sprintf("event: %s\ndata: {}\n\n", topic))
		}
		if err != nil {
			return
		}
	}
}
