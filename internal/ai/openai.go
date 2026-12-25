// SPDX-License-Identifier: Elastic-2.0

// Package ai calls a language model behind an OpenAI compatible address.
//
// Nothing that the provider sends back as text becomes part of an error: it could repeat the key or
// the text of a mail.
package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"github.com/ostendorf-cloud/mail-manager/internal/secret"
)

var (
	// ErrAnswer is returned for an answer that cannot be used.
	ErrAnswer = errors.New("the answer of the AI provider cannot be used")
	// ErrProvider is the base of every failure to get an answer.
	ErrProvider = errors.New("the AI provider failed")
)

// errorType is the form of the name of an error. Anything else of a provider is left out.
var errorType = regexp.MustCompile(`^[a-z_]{1,64}$`)

// ProviderError is a call that got no answer. It never holds a request, a header or a text of the
// provider.
type ProviderError struct {
	// Status is the HTTP status. It is 0 when no answer came.
	Status int
	// Type is the name of the error that the provider reported, when it has the form of one.
	Type string
	// Err is the cause of a failure without an answer, such as a timeout.
	Err error
}

// Error returns a text without secrets.
func (e *ProviderError) Error() string {
	switch {
	case e.Status == 0 && e.Err != nil:
		return fmt.Sprintf("%v: %v", ErrProvider, e.Err)
	case e.Type != "":
		return fmt.Sprintf("%v: status %d, %s", ErrProvider, e.Status, e.Type)
	}
	return fmt.Sprintf("%v: status %d", ErrProvider, e.Status)
}

// Is makes errors.Is(err, ErrProvider) true.
func (e *ProviderError) Is(target error) bool { return target == ErrProvider }

// Unwrap returns the cause, when there is one.
func (e *ProviderError) Unwrap() error { return e.Err }

// Request is one completion whose answer follows a JSON schema.
type Request struct {
	System string
	User   string
	// MaxTokens is the most output tokens the model may produce.
	MaxTokens int
	// Schema is the JSON schema of the answer. A provider may ignore it, so check the answer.
	Schema json.RawMessage
}

// OpenAICompatible calls the chat completions API of an OpenAI compatible address.
type OpenAICompatible struct {
	baseURL string
	model   string
	key     secret.String
	client  *http.Client
}

// NewOpenAICompatible builds the provider. The base URL is the address before /chat/completions,
// for example https://example.org/v1. The key can be empty.
func NewOpenAICompatible(client *http.Client, baseURL, model string, key secret.String) *OpenAICompatible {
	return &OpenAICompatible{baseURL: strings.TrimRight(baseURL, "/"), model: model, key: key, client: client}
}

// Model is the name of the model.
func (o *OpenAICompatible) Model() string { return o.model }

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type responseFormat struct {
	Type       string     `json:"type"`
	JSONSchema jsonSchema `json:"json_schema"`
}

type jsonSchema struct {
	Name   string          `json:"name"`
	Strict bool            `json:"strict"`
	Schema json.RawMessage `json:"schema"`
}

type chatRequest struct {
	Model          string          `json:"model"`
	MaxTokens      int             `json:"max_tokens"`
	Temperature    float64         `json:"temperature"`
	Messages       []chatMessage   `json:"messages"`
	ResponseFormat *responseFormat `json:"response_format,omitempty"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

// Complete sends one request and returns the text of the answer.
func (o *OpenAICompatible) Complete(ctx context.Context, req Request) (string, error) {
	body := chatRequest{Model: o.model, MaxTokens: req.MaxTokens, Messages: []chatMessage{
		{Role: "system", Content: req.System}, {Role: "user", Content: req.User},
	}}
	if req.Schema != nil {
		body.ResponseFormat = &responseFormat{Type: "json_schema", JSONSchema: jsonSchema{Name: "answer", Strict: true, Schema: req.Schema}}
	}
	headers := map[string]string{}
	if o.key != "" {
		headers["Authorization"] = "Bearer " + o.key.Reveal()
	}
	var out chatResponse
	if err := postJSON(ctx, o.client, o.baseURL+"/chat/completions", headers, body, &out); err != nil {
		return "", err
	}
	if len(out.Choices) == 0 {
		return "", fmt.Errorf("%w: it has no choice", ErrAnswer)
	}
	return out.Choices[0].Message.Content, nil
}
