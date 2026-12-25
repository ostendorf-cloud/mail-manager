// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestClientThatWentAway(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	rec := httptest.NewRecorder()
	writeInternal(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/v1/me", nil), "operation failed", context.Canceled)
	if rec.Code != statusClientGone || rec.Body.Len() != 0 {
		t.Errorf("answer = %d %q", rec.Code, rec.Body)
	}
	rec = httptest.NewRecorder()
	writeInternal(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/v1/me", nil), "operation failed", errors.New("broken"))
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("answer = %d", rec.Code)
	}
}
