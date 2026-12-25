// SPDX-License-Identifier: Elastic-2.0

package telemetry_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/ostendorf-cloud/mail-manager/internal/telemetry"
)

// The tests set OTEL_* in the environment of the process, so they are not parallel.

func setup(t *testing.T) telemetry.Telemetry {
	t.Helper()
	tel, err := telemetry.Setup(t.Context(), os.LookupEnv, "mail-manager")
	if err != nil {
		t.Fatalf("Setup: %v", err)
	}
	return tel
}

func TestShutdownSendsTheMetricsOverOTLP(t *testing.T) {
	paths := make(chan string, 10)
	collector := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		paths <- r.URL.Path
	}))
	defer collector.Close()
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", collector.URL)

	if err := setup(t).Shutdown(t.Context()); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	select {
	case got := <-paths:
		if got != "/v1/metrics" {
			t.Errorf("request to %q, want /v1/metrics", got)
		}
	default:
		t.Error("the collector got no request")
	}
}

func TestServiceName(t *testing.T) {
	tests := []struct {
		name string
		env  string
		want string
	}{
		{"the default", "", `service_name="mail-manager"`},
		{"OTEL_SERVICE_NAME replaces it", "other", `service_name="other"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("OTEL_SERVICE_NAME", tt.env)
			tel := setup(t)
			defer func() { _ = tel.Shutdown(t.Context()) }()

			rec := httptest.NewRecorder()
			tel.MetricsHandler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/metrics", nil))
			for line := range strings.Lines(rec.Body.String()) {
				if strings.HasPrefix(line, "target_info{") {
					if !strings.Contains(line, tt.want) || !strings.Contains(line, "service_instance_id=") {
						t.Errorf("target_info = %s, want %s and an instance ID", line, tt.want)
					}
					return
				}
			}
			t.Error("the metrics have no target_info")
		})
	}
}

func TestMalformedResourceAttributesAreAnError(t *testing.T) {
	t.Setenv("OTEL_RESOURCE_ATTRIBUTES", "no-value")
	if _, err := telemetry.Setup(t.Context(), os.LookupEnv, "mail-manager"); err == nil {
		t.Error("Setup succeeded, want an error")
	}
}
