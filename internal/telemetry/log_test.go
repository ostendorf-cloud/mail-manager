// SPDX-License-Identifier: Elastic-2.0

package telemetry_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"testing"

	"go.opentelemetry.io/otel/trace"

	"github.com/ostendorf-cloud/mail-manager/internal/telemetry"
)

func TestLogHandler(t *testing.T) {
	t.Parallel()

	const traceID, spanID = "4bf92f3577b34da6a3ce929d0e0e4736", "00f067aa0ba902b7"
	traced := trace.ContextWithSpanContext(context.Background(), trace.NewSpanContext(trace.SpanContextConfig{
		TraceID: trace.TraceID{0x4b, 0xf9, 0x2f, 0x35, 0x77, 0xb3, 0x4d, 0xa6, 0xa3, 0xce, 0x92, 0x9d, 0x0e, 0x0e, 0x47, 0x36},
		SpanID:  trace.SpanID{0x00, 0xf0, 0x67, 0xaa, 0x0b, 0xa9, 0x02, 0xb7},
	}))
	with := func(l *slog.Logger) *slog.Logger { return l.With("request_id", "r1") }
	group := func(l *slog.Logger) *slog.Logger { return l.WithGroup("g") }
	plain := func(l *slog.Logger) *slog.Logger { return l }

	tests := []struct {
		name   string
		ctx    context.Context
		derive func(*slog.Logger) *slog.Logger
		group  string
		want   bool
	}{
		{"with a span context", traced, plain, "", true},
		{"without one", context.Background(), plain, "", false},
		{"after With", traced, with, "", true},
		{"after WithGroup", traced, group, "g", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var out bytes.Buffer
			logger := tt.derive(slog.New(telemetry.NewLogHandler(slog.NewJSONHandler(&out, nil))))
			logger.InfoContext(tt.ctx, "line", "key", "value")

			var line map[string]any
			if err := json.Unmarshal(out.Bytes(), &line); err != nil {
				t.Fatalf("log line %q is not JSON: %v", out.String(), err)
			}
			if tt.group != "" {
				line, _ = line[tt.group].(map[string]any)
			}
			wantTrace, wantSpan := any(nil), any(nil)
			if tt.want {
				wantTrace, wantSpan = traceID, spanID
			}
			if line["trace_id"] != wantTrace || line["span_id"] != wantSpan {
				t.Errorf("trace_id = %v and span_id = %v, want %v and %v", line["trace_id"], line["span_id"], wantTrace, wantSpan)
			}
		})
	}
}
