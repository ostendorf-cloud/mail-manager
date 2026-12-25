// SPDX-License-Identifier: Elastic-2.0

package telemetry

import (
	"context"
	"log/slog"

	"go.opentelemetry.io/otel/trace"
)

// logHandler adds the IDs of the trace in the context to a record.
type logHandler struct{ slog.Handler }

// NewLogHandler wraps next: a line that is logged with the context of a trace gets `trace_id`
// and `span_id`.
func NewLogHandler(next slog.Handler) slog.Handler { return logHandler{next} }

// Handle adds the IDs and passes the record on.
func (h logHandler) Handle(ctx context.Context, record slog.Record) error {
	if span := trace.SpanContextFromContext(ctx); span.IsValid() {
		record = record.Clone()
		record.AddAttrs(
			slog.String("trace_id", span.TraceID().String()),
			slog.String("span_id", span.SpanID().String()),
		)
	}
	return h.Handler.Handle(ctx, record)
}

// WithAttrs returns the wrapper again, so the IDs stay after logger.With.
func (h logHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return logHandler{h.Handler.WithAttrs(attrs)}
}

// WithGroup returns the wrapper again.
func (h logHandler) WithGroup(name string) slog.Handler {
	return logHandler{h.Handler.WithGroup(name)}
}
