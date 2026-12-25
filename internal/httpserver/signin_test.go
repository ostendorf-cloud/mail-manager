// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// start begins a sign-in and goes to the provider. It returns the address of the callback and the
// cookies of the browser.
func (e *env) start() (string, []*http.Cookie) {
	e.t.Helper()
	start := e.do(httptest.NewRequestWithContext(e.t.Context(), http.MethodGet, apiURL+"/v1/auth/login", nil))
	request, err := http.NewRequestWithContext(e.t.Context(), http.MethodGet, start.Header().Get("Location"), nil)
	if err != nil {
		e.t.Fatal(err)
	}
	noFollow := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	answer, err := noFollow.Do(request)
	if err != nil {
		e.t.Fatal(err)
	}
	_ = answer.Body.Close()
	return answer.Header.Get("Location"), start.Result().Cookies()
}

func (e *env) callback(address string, cookies []*http.Cookie) *httptest.ResponseRecorder {
	r := httptest.NewRequestWithContext(e.t.Context(), http.MethodGet, address, nil)
	for _, c := range cookies {
		r.AddCookie(c)
	}
	return e.do(r)
}

func TestSignInRefusals(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	good := map[string]any{"sub": "s", "email": ada, "email_verified": true}
	with := func(key string, value any) map[string]any {
		out := maps.Clone(good)
		out[key] = value
		return out
	}
	for _, tc := range []struct {
		name   string
		claims map[string]any
		tamper func(string, []*http.Cookie) (string, []*http.Cookie)
		want   string
	}{
		{"an address off the list", with("email", "mallory@example.com"), nil, "not_allowed"},
		{"an unverified address", with("email_verified", false), nil, "not_allowed"},
		{"a wrong nonce", with("nonce", "another"), nil, "failed"},
		{"a blank subject", with("sub", " \t"), nil, "failed"},
		{"a wrong state", good, func(address string, cookies []*http.Cookie) (string, []*http.Cookie) {
			u, _ := url.Parse(address)
			q := u.Query()
			q.Set("state", "another")
			u.RawQuery = q.Encode()
			return u.String(), cookies
		}, "failed"},
		{"another browser", good, func(address string, _ []*http.Cookie) (string, []*http.Cookie) { return address, nil }, "failed"},
	} {
		e.oidc.SetClaims(tc.claims)
		address, cookies := e.start()
		if tc.tamper != nil {
			address, cookies = tc.tamper(address, cookies)
		}
		w := e.callback(address, cookies)
		if got := w.Header().Get("Location"); got != appURL+"/en-US/sign-in?error="+tc.want {
			t.Errorf("%s: redirect %q", tc.name, got)
		}
		for _, c := range w.Result().Cookies() {
			if c.MaxAge > 0 {
				t.Errorf("%s: the cookie %s is set", tc.name, c.Name)
			}
		}
	}
	if n := e.count("SELECT (SELECT count(*) FROM web_sessions) + (SELECT count(*) FROM users)"); n != 0 {
		t.Errorf("%d rows after refused sign-ins", n)
	}
	// A callback works once.
	e.oidc.SetClaims(good)
	address, cookies := e.start()
	e.callback(address, cookies)
	if got := e.callback(address, cookies).Header().Get("Location"); !strings.HasSuffix(got, "error=failed") {
		t.Errorf("a second callback: %q", got)
	}
}

func TestSessionCookieAndSignOut(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	c := e.signIn(ada)
	for _, cookie := range c.cookies {
		if !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteLaxMode || !strings.HasPrefix(cookie.Name, "__Host-") {
			t.Errorf("cookie = %+v", cookie)
		}
	}
	if n := e.count("SELECT count(*) FROM web_sessions WHERE token_hash::text LIKE '%' || $1 || '%'", c.cookies[0].Value); n != 0 {
		t.Error("the database holds the token of the session")
	}
	c.call(http.MethodPost, "/v1/auth/logout", nil, http.StatusNoContent, nil)
	c.call(http.MethodGet, "/v1/me", nil, http.StatusUnauthorized, nil)
}

func TestHostHeadersAndLimits(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	get := func(address string, header ...string) *httptest.ResponseRecorder {
		r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, address, nil)
		for i := 0; i+1 < len(header); i += 2 {
			r.Header.Set(header[i], header[i+1])
		}
		return e.do(r)
	}
	// The probes are called by address, so the Host header is not checked there.
	for _, path := range []string{"/healthz", "/readyz"} {
		if w := get("http://10.0.0.1:8080" + path); w.Code != http.StatusOK {
			t.Errorf("%s: %d", path, w.Code)
		}
	}
	if w := get("https://evil.example.net/v1/me"); w.Code != http.StatusMisdirectedRequest {
		t.Errorf("another host: %d", w.Code)
	}
	w := get(apiURL + "/v1/me?secret=Zebrafant")
	for name, value := range map[string]string{"X-Content-Type-Options": "nosniff", "Cache-Control": "no-store"} {
		if got := w.Header().Get(name); got != value {
			t.Errorf("%s = %q, want %q", name, got, value)
		}
	}
	if w.Header().Get("Content-Security-Policy") == "" || w.Header().Get("X-Request-ID") == "" {
		t.Errorf("headers: %v", w.Header())
	}
	if got := get(apiURL+"/v1/me", "Origin", "https://evil.example.net").Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Errorf("a foreign origin got CORS: %q", got)
	}
	if strings.Contains(e.logs.String(), "Zebrafant") {
		t.Error("the log holds the query")
	}
	last := 0
	for range 21 {
		last = get(apiURL + "/v1/auth/login").Code
	}
	if last != http.StatusTooManyRequests {
		t.Errorf("sign-in without end: %d", last)
	}
}
