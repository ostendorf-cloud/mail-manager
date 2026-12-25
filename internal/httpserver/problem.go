// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/ostendorf-cloud/mail-manager/internal/api/gen"
)

// ProblemContentType is the media type of every error answer.
const ProblemContentType = "application/problem+json"

// problem is an error answer with a stable code.
func problem(status int, code gen.ProblemCode, title, detail string) gen.Problem {
	p := gen.Problem{Title: title, Status: status, Code: code}
	if detail != "" {
		p.Detail = &detail
	}
	return p
}

// WriteProblem is the one place that writes an error answer outside the generated code. The text is
// fixed: the cause of an error goes to the log and never into the answer.
func WriteProblem(w http.ResponseWriter, status int, code gen.ProblemCode, title, detail string) {
	body, err := json.Marshal(problem(status, code, title, detail))
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", ProblemContentType)
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

// The error answers that many routes give.

func writeUnauthenticated(w http.ResponseWriter) {
	WriteProblem(w, http.StatusUnauthorized, gen.ProblemCodeUnauthenticated, "Sign in or send a valid token", "")
}

func writeForbidden(w http.ResponseWriter, detail string) {
	WriteProblem(w, http.StatusForbidden, gen.ProblemCodeForbidden, "Not allowed", detail)
}

func writeNotFound(w http.ResponseWriter) {
	WriteProblem(w, http.StatusNotFound, gen.ProblemCodeNotFound, "Not found", "")
}

// A client that went away, for example on a page change, is not an error of the server.
const statusClientGone = 499

func writeInternal(w http.ResponseWriter, r *http.Request, what string, err error) {
	if r.Context().Err() != nil {
		w.WriteHeader(statusClientGone)
		return
	}
	loggerFrom(r.Context()).ErrorContext(r.Context(), what, "error", err)
	WriteProblem(w, http.StatusInternalServerError, gen.ProblemCodeInternal, "Internal error", "")
}

// requestError answers a request the generated code could not read, for example a body that is not
// JSON. The text of the decoder can quote request values, so it is logged by type only.
func requestError(w http.ResponseWriter, r *http.Request, err error) {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		WriteProblem(w, http.StatusRequestEntityTooLarge, gen.ProblemCodeTooLarge, "The request is too large", "")
		return
	}
	loggerFrom(r.Context()).WarnContext(r.Context(), "request could not be read", "error_type", errorType(err))
	WriteProblem(w, http.StatusBadRequest, gen.ProblemCodeInvalidRequest, "The request is not valid", "The request could not be read.")
}

// responseError answers when an operation returns an error. The cause is logged, not sent.
func responseError(w http.ResponseWriter, r *http.Request, err error) {
	var known *problemError
	if errors.As(err, &known) {
		WriteProblem(w, known.status, known.code, known.title, known.detail)
		return
	}
	writeInternal(w, r, "operation failed", err)
}

func errorType(err error) string {
	var invalid *gen.InvalidParamFormatError
	var required *gen.RequiredParamError
	var many *gen.TooManyValuesForParamError
	var unmarshal *gen.UnmarshalingParamError
	switch {
	case errors.As(err, &invalid):
		return "invalid_param:" + invalid.ParamName
	case errors.As(err, &required):
		return "required_param:" + required.ParamName
	case errors.As(err, &many):
		return "too_many_values:" + many.ParamName
	case errors.As(err, &unmarshal):
		return "unmarshal_param:" + unmarshal.ParamName
	default:
		return "unknown"
	}
}

// statusProbe records what a handler would answer, without answering.
type statusProbe struct {
	header http.Header
	status int
}

func (p *statusProbe) Header() http.Header         { return p.header }
func (p *statusProbe) Write(b []byte) (int, error) { return len(b), nil }
func (p *statusProbe) WriteHeader(status int)      { p.status = status }

// notMatched answers a request that no route matches: 405 with Allow when the path exists for
// other methods, 404 otherwise. Both are Problems.
func notMatched(mux *http.ServeMux, w http.ResponseWriter, r *http.Request) {
	h, _ := mux.Handler(r)
	probe := &statusProbe{header: http.Header{}}
	h.ServeHTTP(probe, r)
	if probe.status == http.StatusMethodNotAllowed {
		for _, allow := range probe.header.Values("Allow") {
			w.Header().Add("Allow", allow)
		}
		WriteProblem(w, http.StatusMethodNotAllowed, gen.ProblemCodeMethodNotAllowed, "Method not allowed", "")
		return
	}
	writeNotFound(w)
}
