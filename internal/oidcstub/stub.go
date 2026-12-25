// SPDX-License-Identifier: Elastic-2.0

// Package oidcstub is a small OpenID Connect provider for tests and for Compose. It signs in one
// configured person without asking. Never run it where a real person signs in.
package oidcstub

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"sync"
	"time"

	jose "github.com/go-jose/go-jose/v4"
)

// Options are the inputs of a stub.
type Options struct {
	// Issuer is the address under which the application reaches the stub.
	Issuer string
	// BrowserURL is the address under which a browser reaches it. The default is Issuer.
	BrowserURL   string
	ClientID     string
	ClientSecret string
	// RedirectURLs are the addresses a sign-in may return to.
	RedirectURLs []string
	// Claims of the person, such as sub, email and email_verified.
	Claims map[string]any
}

type grant struct {
	nonce, challenge, redirect string
	claims                     map[string]any
}

// Stub serves the provider.
type Stub struct {
	mu     sync.Mutex
	o      Options
	key    *rsa.PrivateKey
	grants map[string]grant
}

// New builds a stub with a key of its own.
func New(o Options) (*Stub, error) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, fmt.Errorf("make a key: %w", err)
	}
	if o.BrowserURL == "" {
		o.BrowserURL = o.Issuer
	}
	return &Stub{o: o, key: key, grants: map[string]grant{}}, nil
}

// SetClaims replaces the claims of the next sign-ins.
func (s *Stub) SetClaims(claims map[string]any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.o.Claims = claims
}

// SetIssuer sets the addresses after the server of a test has one.
func (s *Stub) SetIssuer(issuer string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.o.Issuer, s.o.BrowserURL = issuer, issuer
}

func (s *Stub) options() Options {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.o
}

// Handler serves the endpoints.
func (s *Stub) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /.well-known/openid-configuration", s.discovery)
	mux.HandleFunc("GET /authorize", s.authorize)
	mux.HandleFunc("POST /token", s.token)
	mux.HandleFunc("GET /jwks", s.jwks)
	return mux
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Stub) discovery(w http.ResponseWriter, _ *http.Request) {
	o := s.options()
	writeJSON(w, http.StatusOK, map[string]any{
		"issuer":                                o.Issuer,
		"authorization_endpoint":                o.BrowserURL + "/authorize",
		"token_endpoint":                        o.Issuer + "/token",
		"jwks_uri":                              o.Issuer + "/jwks",
		"response_types_supported":              []string{"code"},
		"subject_types_supported":               []string{"public"},
		"id_token_signing_alg_values_supported": []string{"RS256"},
		"code_challenge_methods_supported":      []string{"S256"},
	})
}

func (s *Stub) authorize(w http.ResponseWriter, r *http.Request) {
	o := s.options()
	q := r.URL.Query()
	// The stub redirects only to an address of its configuration.
	i := slices.Index(o.RedirectURLs, q.Get("redirect_uri"))
	if i < 0 || q.Get("client_id") != o.ClientID || q.Get("response_type") != "code" || q.Get("code_challenge_method") != "S256" {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	target, err := url.Parse(o.RedirectURLs[i])
	if err != nil {
		http.Error(w, "invalid redirect address", http.StatusInternalServerError)
		return
	}
	code := rand.Text()
	s.mu.Lock()
	s.grants[code] = grant{nonce: q.Get("nonce"), challenge: q.Get("code_challenge"), redirect: o.RedirectURLs[i], claims: maps.Clone(o.Claims)}
	s.mu.Unlock()
	target.RawQuery = url.Values{"code": {code}, "state": {q.Get("state")}}.Encode()
	http.Redirect(w, r, target.String(), http.StatusFound)
}

func (s *Stub) token(w http.ResponseWriter, r *http.Request) {
	o := s.options()
	id, secret, ok := r.BasicAuth()
	if ok {
		// The client sends both parts form encoded.
		id, _ = url.QueryUnescape(id)
		secret, _ = url.QueryUnescape(secret)
	} else {
		id, secret = r.PostFormValue("client_id"), r.PostFormValue("client_secret")
	}
	s.mu.Lock()
	g, found := s.grants[r.PostFormValue("code")]
	delete(s.grants, r.PostFormValue("code"))
	s.mu.Unlock()
	sum := sha256.Sum256([]byte(r.PostFormValue("code_verifier")))
	if id != o.ClientID || subtle.ConstantTimeCompare([]byte(secret), []byte(o.ClientSecret)) != 1 || !found ||
		r.PostFormValue("redirect_uri") != g.redirect || base64.RawURLEncoding.EncodeToString(sum[:]) != g.challenge {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_grant"})
		return
	}
	now := time.Now()
	claims := map[string]any{"iss": o.Issuer, "aud": o.ClientID, "iat": now.Unix(), "exp": now.Add(5 * time.Minute).Unix(), "nonce": g.nonce}
	maps.Copy(claims, g.claims)
	signed, err := s.sign(claims)
	if err != nil {
		http.Error(w, "signing failed", http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"access_token": rand.Text(), "token_type": "Bearer", "expires_in": 300, "id_token": signed})
}

func (s *Stub) sign(claims map[string]any) (string, error) {
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: s.key}, (&jose.SignerOptions{}).WithHeader("kid", "stub"))
	if err != nil {
		return "", err
	}
	payload, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	object, err := signer.Sign(payload)
	if err != nil {
		return "", err
	}
	return object.CompactSerialize()
}

func (s *Stub) jwks(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, jose.JSONWebKeySet{Keys: []jose.JSONWebKey{
		{Key: &s.key.PublicKey, KeyID: "stub", Algorithm: "RS256", Use: "sig"},
	}})
}
