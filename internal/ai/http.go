// SPDX-License-Identifier: Elastic-2.0

package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
)

// maxResponseBytes limits what a provider can make the server read.
const maxResponseBytes = 4 << 20

// postJSON sends body to url and decodes a 2xx answer into out.
func postJSON(ctx context.Context, client *http.Client, url string, headers map[string]string, body, out any) error {
	payload, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("encode the request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return &ProviderError{Err: errors.New("the address of the provider is not valid")}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "mail-manager")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := client.Do(req)
	if err != nil {
		// The error of net/http quotes the address. Only the kind of failure is kept.
		return &ProviderError{Err: transportError(ctx, err)}
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return &ProviderError{Status: resp.StatusCode, Err: transportError(ctx, err)}
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		var e struct {
			Error struct {
				Type string `json:"type"`
			} `json:"error"`
		}
		_ = json.Unmarshal(data, &e)
		if !errorType.MatchString(e.Error.Type) {
			e.Error.Type = ""
		}
		return &ProviderError{Status: resp.StatusCode, Type: e.Error.Type}
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("%w: it is not valid JSON", ErrAnswer)
	}
	return nil
}

// transportError names why a request failed without quoting the request.
func transportError(ctx context.Context, err error) error {
	switch {
	case errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded):
		return fmt.Errorf("the request timed out: %w", context.DeadlineExceeded)
	case errors.Is(err, context.Canceled) || errors.Is(ctx.Err(), context.Canceled):
		return fmt.Errorf("the request was canceled: %w", context.Canceled)
	}
	return errors.New("the request failed")
}
