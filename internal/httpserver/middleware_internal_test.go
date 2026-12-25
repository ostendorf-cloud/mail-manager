// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBodyLimit(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		size    int
		wantErr bool
	}{
		{"a small body", 10, false},
		{"a body at the limit", maxBodyBytes, false},
		{"a body over the limit", maxBodyBytes + 1, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var readErr error
			h := bodyLimitMiddleware()(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				_, readErr = io.ReadAll(r.Body)
			}))
			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", strings.NewReader(strings.Repeat("x", tt.size)))
			h.ServeHTTP(httptest.NewRecorder(), req)

			var tooLarge *http.MaxBytesError
			if got := errors.As(readErr, &tooLarge); got != tt.wantErr {
				t.Errorf("read error = %v, want a MaxBytesError: %v", readErr, tt.wantErr)
			}
		})
	}
}

func TestValidRequestID(t *testing.T) {
	t.Parallel()

	tests := []struct {
		id   string
		want bool
	}{
		{"abc-123_DEF.x", true},
		{"", false},
		{"has space", false},
		{"new\nline", false},
		{"quote\"", false},
		{strings.Repeat("a", 64), true},
		{strings.Repeat("a", 65), false},
	}
	for _, tt := range tests {
		t.Run(tt.id, func(t *testing.T) {
			t.Parallel()
			if got := validRequestID(tt.id); got != tt.want {
				t.Errorf("validRequestID(%q) = %v, want %v", tt.id, got, tt.want)
			}
		})
	}
}

func TestRecoverMiddleware(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		handler    http.HandlerFunc
		wantStatus int
		wantAbort  bool
	}{
		{
			name:       "a panic before the answer is a 500 Problem",
			handler:    func(http.ResponseWriter, *http.Request) { panic("boom") },
			wantStatus: http.StatusInternalServerError,
		},
		{
			name: "a panic after the answer started closes the connection",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte("partial"))
				panic("boom")
			},
			wantAbort: true,
		},
		{
			name:      "the abort sentinel passes through",
			handler:   func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) },
			wantAbort: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var gotAbort any
			rec := httptest.NewRecorder()
			h := chain(tt.handler, func(next http.Handler) http.Handler {
				// The recorder of the log middleware sits outside the recover middleware.
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					next.ServeHTTP(&recorder{ResponseWriter: w, status: http.StatusOK}, r)
				})
			}, recoverMiddleware())
			func() {
				defer func() { gotAbort = recover() }()
				h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))
			}()
			if (gotAbort != nil) != tt.wantAbort {
				t.Fatalf("panic that left the middleware = %v, want an abort: %v", gotAbort, tt.wantAbort)
			}
			if !tt.wantAbort && rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
		})
	}
}
