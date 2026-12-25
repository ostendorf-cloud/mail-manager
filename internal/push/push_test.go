// SPDX-License-Identifier: Elastic-2.0

package push_test

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/ostendorf-cloud/mail-manager/internal/push"
	"github.com/ostendorf-cloud/mail-manager/internal/secret"
)

// key is the number 1, a valid key for tests only.
const key = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAE" //nolint:gosec // Made up.

func subscription(t *testing.T, endpoint string) push.Subscription {
	t.Helper()
	browser, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return push.Subscription{Endpoint: endpoint, P256dh: browser.PublicKey().Bytes(), Auth: make([]byte, 16)}
}

func TestPublicKeyFollowsFromThePrivateKey(t *testing.T) {
	t.Parallel()
	s, err := push.New(push.Options{PrivateKey: key, Subject: "mailto:user@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	// The public key of the number 1 is the base point of the curve.
	const basePoint = "BGsX0fLhLEJH-Lzm5WOkQPJ3A32BLeszoPShOUXYmMKWT-NC4v4af5uO5-tKfA-eFivOM1drMV7Oy7ZAaDe_UfU"
	if s.PublicKey() != basePoint {
		t.Errorf("public key = %s", s.PublicKey())
	}
	for _, bad := range []secret.String{"", "!", secret.String(strings.Repeat("A", 43))} {
		if _, err := push.New(push.Options{PrivateKey: bad}); err == nil {
			t.Error("a bad key is taken")
		}
	}
}

func TestSend(t *testing.T) {
	t.Parallel()
	for subject, want := range map[string]string{
		"mailto:user@example.com":     "mailto:user@example.com",
		"https://example.com/contact": "https://example.com/contact",
	} {
		for status, result := range map[int]push.Result{201: push.OK, 404: push.Gone, 410: push.Gone, 500: push.Failed, 302: push.Failed} {
			var header atomic.Pointer[http.Header]
			service := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				header.Store(&r.Header)
				w.WriteHeader(status)
			}))
			s, err := push.New(push.Options{PrivateKey: key, Subject: subject, Client: service.Client()})
			if err != nil {
				t.Fatal(err)
			}
			got, code := s.Send(t.Context(), subscription(t, service.URL+"/send/a"), []byte("{}"))
			service.Close()
			if got != result || code != status {
				t.Fatalf("status %d: %s %d", status, got, code)
			}
			h := *header.Load()
			if h.Get("Ttl") != "86400" || h.Get("Urgency") != "normal" {
				t.Errorf("headers: TTL %q, urgency %q", h.Get("Ttl"), h.Get("Urgency"))
			}
			token, _, _ := strings.Cut(strings.TrimPrefix(h.Get("Authorization"), "vapid t="), ",")
			parts := strings.Split(token, ".")
			if len(parts) != 3 {
				t.Fatalf("authorization: %q", h.Get("Authorization"))
			}
			raw, err := base64.RawURLEncoding.DecodeString(parts[1])
			if err != nil {
				t.Fatal(err)
			}
			var claims struct {
				Sub string `json:"sub"`
			}
			if err := json.Unmarshal(raw, &claims); err != nil || claims.Sub != want {
				t.Errorf("sub = %q, want %q (%v)", claims.Sub, want, err)
			}
		}
	}
}

func TestSendWithoutAnAnswer(t *testing.T) {
	t.Parallel()
	s, err := push.New(push.Options{PrivateKey: key, Subject: "https://example.com"})
	if err != nil {
		t.Fatal(err)
	}
	if got, code := s.Send(t.Context(), subscription(t, "https://127.0.0.1:1/"), []byte("{}")); got != push.Failed || code != 0 {
		t.Errorf("%s %d", got, code)
	}
}

func TestClientRefusesAnInternalAddress(t *testing.T) {
	t.Parallel()
	var requests atomic.Int32
	service := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { requests.Add(1) }))
	defer service.Close()
	client := push.NewClient()
	// The test certificate must not be the reason.
	client.Transport.(*http.Transport).TLSClientConfig = service.Client().Transport.(*http.Transport).TLSClientConfig
	for _, address := range []string{service.URL, strings.Replace(service.URL, "127.0.0.1", "localhost", 1)} {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, address, nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := client.Do(req)
		if err == nil {
			_ = resp.Body.Close()
		}
		if err == nil || !strings.Contains(err.Error(), "not public") {
			t.Errorf("%s: %v", address, err)
		}
	}
	if n := requests.Load(); n != 0 {
		t.Errorf("%d requests arrived", n)
	}
	if client.Transport.(*http.Transport).Proxy != nil {
		t.Error("the client uses a proxy")
	}
}

func TestClientFollowsNoRedirect(t *testing.T) {
	t.Parallel()
	var followed atomic.Bool
	service := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/elsewhere" {
			followed.Store(true)
		}
		http.Redirect(w, r, "/elsewhere", http.StatusTemporaryRedirect)
	}))
	defer service.Close()
	client := push.NewClient()
	// The test server is internal, so only the check of the address is taken away.
	client.Transport = service.Client().Transport
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, service.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusTemporaryRedirect || followed.Load() {
		t.Errorf("status %d, followed %v", resp.StatusCode, followed.Load())
	}
}
