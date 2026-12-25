// SPDX-License-Identifier: Elastic-2.0

// Package auth signs a person in with OpenID Connect, and keeps the web session. No error of this package holds the client secret, a code or a token.
package auth

import (
	"context"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/oauth2"

	"github.com/ostendorf-cloud/mail-manager/internal/db"
	"github.com/ostendorf-cloud/mail-manager/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/mail-manager/internal/secret"
	"github.com/ostendorf-cloud/mail-manager/internal/token"
)

const (
	// loginTTL is how long a started sign-in may take.
	loginTTL = 10 * time.Minute
	// httpTimeout bounds every call to the provider.
	httpTimeout = 10 * time.Second
	// CallbackPath is the path of the redirect address at the provider.
	CallbackPath = "/v1/auth/callback"
)

var (
	// ErrUnauthenticated says that there is no valid session or token.
	ErrUnauthenticated = errors.New("not signed in")
	// ErrNotAllowed says that the address is not verified or not on the list.
	ErrNotAllowed = errors.New("this address may not sign in")
	// ErrSignIn says that the answer of the provider does not belong to a sign-in of this browser.
	ErrSignIn = errors.New("the sign-in could not be completed")
)

// Options are the inputs of a Service.
type Options struct {
	Pool         *pgxpool.Pool
	Issuer       string
	ClientID     string
	ClientSecret secret.String
	// AllowedEmails are the verified addresses that may use the service.
	AllowedEmails []string
	// PublicURL is the address of the API.
	PublicURL string
	// InsecureCookies is for plain HTTP on a loopback address only.
	InsecureCookies bool
	SessionTTL      time.Duration
	Now             func() time.Time
	Client          *http.Client
}

// Service holds the sign-in and the sessions.
type Service struct {
	o       Options
	allowed []string

	mu       sync.Mutex
	provider *oidc.Provider
}

// New builds a Service. It does not call the provider: the first sign-in does.
func New(o Options) *Service {
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Client == nil {
		o.Client = &http.Client{
			Timeout: httpTimeout,
			// A redirect of the token endpoint would carry the client secret to another host.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}
	}
	allowed := make([]string, 0, len(o.AllowedEmails))
	for _, e := range o.AllowedEmails {
		allowed = append(allowed, strings.ToLower(strings.TrimSpace(e)))
	}
	return &Service{o: o, allowed: allowed}
}

// Allowed reports whether an address is on the list.
func (s *Service) Allowed(email string) bool {
	return email != "" && slices.Contains(s.allowed, strings.ToLower(email))
}

func (s *Service) discover(ctx context.Context) (*oidc.Provider, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.provider != nil {
		return s.provider, nil
	}
	// The provider outlives the request, and it keeps the context for its keys.
	p, err := oidc.NewProvider(oidc.ClientContext(context.WithoutCancel(ctx), s.o.Client), s.o.Issuer)
	if err != nil {
		return nil, fmt.Errorf("read the configuration of the OpenID provider: %w", err)
	}
	s.provider = p
	return p, nil
}

func (s *Service) oauth(p *oidc.Provider) *oauth2.Config {
	return &oauth2.Config{
		ClientID: s.o.ClientID, ClientSecret: s.o.ClientSecret.Reveal(), Endpoint: p.Endpoint(),
		RedirectURL: s.o.PublicURL + CallbackPath, Scopes: []string{oidc.ScopeOpenID, "profile", "email"},
	}
}

// SessionCookieName is the name of the session cookie.
func (s *Service) SessionCookieName() string {
	if s.o.InsecureCookies {
		return "mail_manager_session"
	}
	return "__Host-mail_manager_session"
}

// LoginCookieName is the name of the cookie that binds a sign-in to its browser. Every started
// sign-in has its own, so that two tabs do not break each other.
func (s *Service) LoginCookieName(state string) string {
	name := "mail_manager_login_" + hex.EncodeToString(token.Hash(state)[:4])
	if s.o.InsecureCookies {
		return name
	}
	return "__Host-" + name
}

// Cookie builds a cookie with the attributes every cookie of the service has. A maxAge of zero or
// less removes the cookie.
func (s *Service) Cookie(name, value string, maxAge time.Duration) *http.Cookie {
	c := &http.Cookie{ //nolint:gosec // Secure is off only for plain HTTP on a loopback address, which the configuration checks.
		Name: name, Value: value, Path: "/", HttpOnly: true, Secure: !s.o.InsecureCookies, SameSite: http.SameSiteLaxMode,
	}
	if maxAge <= 0 {
		c.MaxAge = -1
	} else {
		c.MaxAge = int(maxAge / time.Second)
	}
	return c
}

// Start begins a sign-in. It returns the address of the provider and the cookie of the browser.
func (s *Service) Start(ctx context.Context, locale string) (string, *http.Cookie, error) {
	p, err := s.discover(ctx)
	if err != nil {
		return "", nil, err
	}
	state, nonce, verifier := token.New(""), token.New(""), oauth2.GenerateVerifier()
	now := s.o.Now()
	q := sqlcgen.New(s.o.Pool)
	if err := q.DeleteExpiredLoginAttempts(ctx, now); err != nil {
		return "", nil, fmt.Errorf("remove old sign-ins: %w", err)
	}
	err = q.InsertLoginAttempt(ctx, sqlcgen.InsertLoginAttemptParams{
		ID: uuid.Must(uuid.NewV7()), StateHash: token.Hash(state), NonceHash: token.Hash(nonce), CookieHash: token.Hash(verifier),
		Locale: locale, ExpiresAt: now.Add(loginTTL),
	})
	if err != nil {
		return "", nil, fmt.Errorf("store the sign-in: %w", err)
	}
	url := s.oauth(p).AuthCodeURL(state, oidc.Nonce(nonce), oauth2.S256ChallengeOption(verifier))
	return url, s.Cookie(s.LoginCookieName(state), verifier, loginTTL), nil
}

// SignedIn is the end of a sign-in.
type SignedIn struct {
	Session *http.Cookie
	// Locale is the language the sign-in started in.
	Locale string
}

// Finish completes a sign-in. verifier is the value of the login cookie of this state. The
// locale of the result is set also when it returns an error, as far as the state is known.
func (s *Service) Finish(ctx context.Context, state, code, verifier string) (SignedIn, error) {
	result := SignedIn{Locale: "en-US"}
	q := sqlcgen.New(s.o.Pool)
	attempt, err := q.TakeLoginAttempt(ctx, token.Hash(state))
	if db.IsNoRows(err) {
		return result, ErrSignIn
	}
	if err != nil {
		return result, fmt.Errorf("find the sign-in: %w", err)
	}
	result.Locale = attempt.Locale
	now := s.o.Now()
	if code == "" || verifier == "" || !now.Before(attempt.ExpiresAt) || subtle.ConstantTimeCompare(attempt.CookieHash, token.Hash(verifier)) != 1 {
		return result, ErrSignIn
	}
	p, err := s.discover(ctx)
	if err != nil {
		return result, err
	}
	clientCtx := oidc.ClientContext(ctx, s.o.Client)
	tokens, err := s.oauth(p).Exchange(clientCtx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		// The error of the exchange can hold the answer of the provider.
		return result, fmt.Errorf("%w: the provider refused the code", ErrSignIn)
	}
	raw, _ := tokens.Extra("id_token").(string)
	id, err := p.Verifier(&oidc.Config{ClientID: s.o.ClientID, Now: s.o.Now}).Verify(clientCtx, raw)
	if err != nil {
		return result, fmt.Errorf("%w: the ID token is not valid", ErrSignIn)
	}
	if subtle.ConstantTimeCompare(attempt.NonceHash, token.Hash(id.Nonce)) != 1 {
		return result, fmt.Errorf("%w: the nonce does not match", ErrSignIn)
	}
	// The subject is half of the key of an account. Without it, two people would share one.
	if strings.TrimSpace(id.Subject) == "" {
		return result, fmt.Errorf("%w: the ID token has no subject", ErrSignIn)
	}
	var claims struct {
		Email         string `json:"email"`
		EmailVerified any    `json:"email_verified"`
		Name          string `json:"name"`
	}
	if err := id.Claims(&claims); err != nil {
		return result, fmt.Errorf("%w: the claims cannot be read", ErrSignIn)
	}
	// Some providers send the flag as text.
	if (claims.EmailVerified != true && claims.EmailVerified != "true") || !s.Allowed(claims.Email) {
		return result, ErrNotAllowed
	}
	value := token.New(token.PrefixSession)
	err = db.InTx(ctx, s.o.Pool, func(q *sqlcgen.Queries) error {
		userID, err := account(ctx, q, id.Issuer, id.Subject, claims.Email, claims.Name, attempt.Locale)
		if err != nil {
			return err
		}
		if err := q.DeleteExpiredSessions(ctx, now); err != nil {
			return fmt.Errorf("remove old sessions: %w", err)
		}
		return q.InsertSession(ctx, sqlcgen.InsertSessionParams{
			ID: uuid.Must(uuid.NewV7()), TokenHash: token.Hash(value), UserID: userID, ExpiresAt: now.Add(s.o.SessionTTL),
		})
	})
	if err != nil {
		return result, err
	}
	result.Session = s.Cookie(s.SessionCookieName(), value, s.o.SessionTTL)
	return result, nil
}

// account finds the user of an issuer and subject, or creates one in the language of the sign-in.
func account(ctx context.Context, q *sqlcgen.Queries, issuer, subject, email, name, locale string) (uuid.UUID, error) {
	id, err := q.InsertUser(ctx, sqlcgen.InsertUserParams{
		ID: uuid.Must(uuid.NewV7()), Issuer: issuer, Subject: subject, Email: email, Name: name, Locale: locale,
	})
	if db.IsNoRows(err) {
		id, err = q.UpdateUser(ctx, sqlcgen.UpdateUserParams{Issuer: issuer, Subject: subject, Email: email, Name: name})
		if err != nil {
			return uuid.Nil, fmt.Errorf("update the account: %w", err)
		}
		return id, nil
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("create the account: %w", err)
	}
	return id, nil
}

// User is a signed-in person.
type User struct {
	ID        uuid.UUID
	Email     string
	Name      string
	SessionID uuid.UUID
}

// Authenticate finds the user of a session token. The list of allowed addresses is checked every
// time, so a person taken off it is out at once.
func (s *Service) Authenticate(ctx context.Context, value string) (User, error) {
	if len(value) != 43 {
		return User{}, ErrUnauthenticated
	}
	q := sqlcgen.New(s.o.Pool)
	row, err := q.GetSession(ctx, token.Hash(value))
	if db.IsNoRows(err) {
		return User{}, ErrUnauthenticated
	}
	if err != nil {
		return User{}, fmt.Errorf("find the session: %w", err)
	}
	if !s.o.Now().Before(row.ExpiresAt) || !s.Allowed(row.Email) {
		if err := q.DeleteSession(ctx, row.ID); err != nil {
			return User{}, fmt.Errorf("delete the session: %w", err)
		}
		return User{}, ErrUnauthenticated
	}
	return User{ID: row.UserID, Email: row.Email, Name: row.Name, SessionID: row.ID}, nil
}

// SignOut deletes a session.
func (s *Service) SignOut(ctx context.Context, sessionID uuid.UUID) error {
	if err := sqlcgen.New(s.o.Pool).DeleteSession(ctx, sessionID); err != nil {
		return fmt.Errorf("delete the session: %w", err)
	}
	return nil
}
