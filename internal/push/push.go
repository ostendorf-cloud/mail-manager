// SPDX-License-Identifier: Elastic-2.0

// Package push sends a web push to the browsers of a person. The push service of the browser vendor
// gets the payload encrypted for the browser. No error and no log of this package holds an endpoint,
// a key or anything of a mail.
package push

import (
	"context"
	"crypto/ecdh"
	"encoding/base64"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/SherClockHolmes/webpush-go"

	"github.com/ostendorf-cloud/mail-manager/internal/mailbox"
	"github.com/ostendorf-cloud/mail-manager/internal/secret"
)

const (
	// sendTimeout bounds one request to a push service.
	sendTimeout = 10 * time.Second
	// ttl is how long the push service keeps a notification for a browser that is away.
	ttl = 24 * time.Hour
	// maxAnswer is how much of an answer is read, so the connection can be used again.
	maxAnswer = 4096
)

// Result says how one push ended.
type Result string

// The results of a push. Gone says that the subscription ended and never works again.
const (
	OK     Result = "ok"
	Failed Result = "failed"
	Gone   Result = "gone"
)

// Options are the inputs of a Sender.
type Options struct {
	// PrivateKey is the VAPID key, 32 bytes in the Base64 URL form without padding.
	PrivateKey secret.String
	// Subject is the mailto: or https: address that the push services may contact.
	Subject string
	// Client sends the requests. The default is NewClient.
	Client *http.Client
}

// Sender sends web push.
type Sender struct {
	private secret.String
	public  string
	subject string
	client  *http.Client
}

// Subscription is where one browser receives and what encrypts for it.
type Subscription struct {
	Endpoint string
	P256dh   []byte
	Auth     []byte
}

// New makes a sender. The public key follows from the private one.
func New(o Options) (*Sender, error) {
	raw, err := base64.RawURLEncoding.DecodeString(o.PrivateKey.Reveal())
	if err != nil {
		return nil, errors.New("the VAPID key is not Base64")
	}
	key, err := ecdh.P256().NewPrivateKey(raw)
	if err != nil {
		return nil, errors.New("the VAPID key is not a key of P-256")
	}
	client := o.Client
	if client == nil {
		client = NewClient()
	}
	return &Sender{
		private: o.PrivateKey,
		public:  base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes()),
		// The library puts "mailto:" before everything that does not start with "https:".
		subject: strings.TrimPrefix(o.Subject, "mailto:"),
		client:  client,
	}, nil
}

// PublicKey is the key a browser subscribes with, in the Base64 URL form.
func (s *Sender) PublicKey() string { return s.public }

// Send sends one payload to one browser. The status is that of the push service, 0 without an
// answer. The error of the request holds the endpoint, so it is not returned.
// The library pads the slice it gets, so it gets a copy: one payload goes to several browsers at once.
func (s *Sender) Send(ctx context.Context, to Subscription, payload []byte) (Result, int) {
	resp, err := webpush.SendNotificationWithContext(ctx, slices.Clone(payload), &webpush.Subscription{
		Endpoint: to.Endpoint,
		Keys: webpush.Keys{
			P256dh: base64.RawURLEncoding.EncodeToString(to.P256dh),
			Auth:   base64.RawURLEncoding.EncodeToString(to.Auth),
		},
	}, &webpush.Options{
		HTTPClient: s.client, Subscriber: s.subject, VAPIDPublicKey: s.public, VAPIDPrivateKey: s.private.Reveal(),
		TTL: int(ttl / time.Second), Urgency: webpush.UrgencyNormal,
	})
	if err != nil {
		return Failed, 0
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxAnswer))
	switch {
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		return OK, resp.StatusCode
	case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone:
		return Gone, resp.StatusCode
	}
	return Failed, resp.StatusCode
}

var errRefused = errors.New("the address is not public")

// public refuses to connect to an address that is not public. It runs after the name was resolved,
// so a name that leads inside is refused too.
func public(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return errRefused
	}
	if a, err := netip.ParseAddr(host); err != nil || !mailbox.PublicAddress(a) {
		return errRefused
	}
	return nil
}

// NewClient makes the client that sends to the push services. The endpoint comes from a browser, so
// the client uses no proxy, connects to public addresses only and follows no redirect.
func NewClient() *http.Client {
	dialer := &net.Dialer{Timeout: sendTimeout, Control: public}
	return &http.Client{
		Timeout: sendTimeout,
		Transport: &http.Transport{
			DialContext: dialer.DialContext, ForceAttemptHTTP2: true, TLSHandshakeTimeout: sendTimeout,
			IdleConnTimeout: time.Minute,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}
