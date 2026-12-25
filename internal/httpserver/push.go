// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"context"
	"crypto/ecdh"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/mail-manager/internal/api/gen"
	"github.com/ostendorf-cloud/mail-manager/internal/db/sqlcgen"
)

const (
	maxPushSubscriptions = 10
	maxEndpoint          = 2048
	maxLabel             = 100
	// authSize is the size of the secret of a subscription.
	authSize = 16
)

// validEndpoint reports whether an address can be a push service: https on port 443, in printable
// ASCII. Which addresses it may lead to is checked when something is sent.
func validEndpoint(endpoint string) bool {
	if len(endpoint) > maxEndpoint || strings.ContainsFunc(endpoint, func(r rune) bool { return r <= ' ' || r > '~' }) ||
		strings.Contains(endpoint, "#") {
		return false
	}
	u, err := url.Parse(endpoint)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" && (u.Port() == "" || u.Port() == "443") && u.User == nil
}

// base64URL reads the Base64 URL form, with or without padding.
func base64URL(text string) []byte {
	out, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(text, "="))
	if err != nil {
		return nil
	}
	return out
}

func toPushSubscription(r sqlcgen.PushSubscription) gen.PushSubscription {
	sum := sha256.Sum256([]byte(r.Endpoint))
	return gen.PushSubscription{Id: r.ID, Label: r.Label, Fingerprint: hex.EncodeToString(sum[:]), CreatedAt: r.CreatedAt}
}

// ListPushSubscriptions implements gen.StrictServerInterface.
func (a *api) ListPushSubscriptions(ctx context.Context, _ gen.ListPushSubscriptionsRequestObject) (gen.ListPushSubscriptionsResponseObject, error) {
	out := gen.ListPushSubscriptions200JSONResponse{Items: []gen.PushSubscription{}}
	err := a.tx(ctx, func(q *sqlcgen.Queries) error {
		rows, err := q.ListPushSubscriptions(ctx, a.user(ctx))
		for _, r := range rows {
			out.Items = append(out.Items, toPushSubscription(r))
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// CreatePushSubscription implements gen.StrictServerInterface. No error repeats a value.
func (a *api) CreatePushSubscription(ctx context.Context, r gen.CreatePushSubscriptionRequestObject) (gen.CreatePushSubscriptionResponseObject, error) {
	if a.s.Push == nil {
		return nil, refuse(http.StatusConflict, gen.ProblemCodePushOff, "Notifications are off")
	}
	b := r.Body
	if !validEndpoint(b.Endpoint) {
		return nil, invalid("The endpoint is not the address of a push service.")
	}
	p256dh, auth := base64URL(b.P256dh), base64URL(b.Auth)
	if _, err := ecdh.P256().NewPublicKey(p256dh); err != nil {
		return nil, invalid("The key of the browser is not a key of P-256.")
	}
	if len(auth) != authSize {
		return nil, invalid("The secret of the browser does not have 16 bytes.")
	}
	label := strings.TrimSpace(b.Label)
	if label == "" || !utf8.ValidString(label) || utf8.RuneCountInString(label) > maxLabel || strings.ContainsFunc(label, unicode.IsControl) {
		return nil, invalid("The name needs 1 to 100 characters.")
	}
	user := a.user(ctx)
	var row sqlcgen.PushSubscription
	err := a.tx(ctx, func(q *sqlcgen.Queries) error {
		// Two requests must not both find room for one more.
		if err := q.LockUser(ctx, user); err != nil {
			return err
		}
		others, err := q.CountOtherPushSubscriptions(ctx, sqlcgen.CountOtherPushSubscriptionsParams{UserID: user, Endpoint: b.Endpoint})
		if err != nil {
			return err
		}
		if others >= maxPushSubscriptions {
			return refuse(http.StatusConflict, gen.ProblemCodePushSubscriptionLimit, "A person has at most 10 browsers with notifications")
		}
		row, err = q.UpsertPushSubscription(ctx, sqlcgen.UpsertPushSubscriptionParams{
			ID: uuid.Must(uuid.NewV7()), UserID: user, Endpoint: b.Endpoint, P256dh: p256dh, Auth: auth, Label: label,
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	return gen.CreatePushSubscription201JSONResponse(toPushSubscription(row)), nil
}

// DeletePushSubscription implements gen.StrictServerInterface.
func (a *api) DeletePushSubscription(ctx context.Context, r gen.DeletePushSubscriptionRequestObject) (gen.DeletePushSubscriptionResponseObject, error) {
	err := a.tx(ctx, func(q *sqlcgen.Queries) error {
		n, err := q.DeletePushSubscription(ctx, sqlcgen.DeletePushSubscriptionParams{UserID: a.user(ctx), ID: r.SubscriptionId})
		if err == nil && n == 0 {
			return errNotFound
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return gen.DeletePushSubscription204Response{}, nil
}
