// SPDX-License-Identifier: Elastic-2.0

package ai

import (
	"net/http"
	"time"
)

// CallTimeout is the longest a call takes. A small model on a small card takes its time.
const CallTimeout = 2 * time.Minute

// NewHTTPClient builds the client that calls providers. It follows no redirect, which would carry
// the request to another address. A private address is allowed: the operator sets it, and a local
// model server is a normal case.
func NewHTTPClient() *http.Client {
	return &http.Client{
		Timeout: CallTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}
