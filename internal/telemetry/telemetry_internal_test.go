// SPDX-License-Identifier: Elastic-2.0

package telemetry

import "testing"

func TestOTLPEnabled(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		env  map[string]string
		want bool
	}{
		{"no variable", nil, false},
		{"an empty endpoint", map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": ""}, false},
		{"an empty metrics endpoint", map[string]string{"OTEL_EXPORTER_OTLP_METRICS_ENDPOINT": ""}, false},
		{"the endpoint", map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": "http://collector:4318"}, true},
		{"the metrics endpoint", map[string]string{"OTEL_EXPORTER_OTLP_METRICS_ENDPOINT": "http://collector:4318/v1/metrics"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			getenv := func(key string) (string, bool) { v, ok := tt.env[key]; return v, ok }
			if got := otlpEnabled(getenv); got != tt.want {
				t.Errorf("otlpEnabled = %v, want %v", got, tt.want)
			}
		})
	}
}
