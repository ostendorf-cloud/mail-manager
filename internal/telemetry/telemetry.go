// SPDX-License-Identifier: Elastic-2.0

// Package telemetry sets up the instrumentation of the process with the OpenTelemetry SDK: the
// metrics with their ways out and the trace IDs of the log.
package telemetry

import (
	"context"
	"fmt"
	"net/http"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/contrib/instrumentation/runtime"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	otelprometheus "go.opentelemetry.io/otel/exporters/prometheus"
	"go.opentelemetry.io/otel/metric"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
)

// Telemetry is the instrumentation of one process.
type Telemetry struct {
	// MeterProvider makes the instruments, also the ones of a domain.
	MeterProvider metric.MeterProvider
	// MetricsHandler serves the metrics in the Prometheus text format.
	MetricsHandler http.Handler
	// Shutdown sends the last values over OTLP and stops the provider.
	Shutdown func(context.Context) error
}

// Setup builds the telemetry. The metrics are always there for a scrape. They also go over OTLP
// when getenv has an endpoint. serviceName is the service.name that OTEL_SERVICE_NAME and
// OTEL_RESOURCE_ATTRIBUTES replace. The SDK reads every other OTEL_* variable from the
// environment of the process.
func Setup(ctx context.Context, getenv func(string) (string, bool), serviceName string) (Telemetry, error) {
	res, err := resource.New(ctx,
		resource.WithService(),
		resource.WithAttributes(attribute.String("service.name", serviceName)),
		resource.WithFromEnv(),
	)
	if err != nil {
		return Telemetry{}, fmt.Errorf("telemetry resource: %w", err)
	}

	registry := prometheus.NewRegistry()
	scrape, err := otelprometheus.New(
		otelprometheus.WithRegisterer(registry),
		otelprometheus.WithoutScopeInfo(),
	)
	if err != nil {
		return Telemetry{}, fmt.Errorf("prometheus exporter: %w", err)
	}
	options := []sdkmetric.Option{sdkmetric.WithResource(res), sdkmetric.WithReader(scrape)}

	if otlpEnabled(getenv) {
		push, err := otlpmetrichttp.New(ctx)
		if err != nil {
			return Telemetry{}, fmt.Errorf("OTLP exporter: %w", err)
		}
		options = append(options, sdkmetric.WithReader(sdkmetric.NewPeriodicReader(push)))
	}

	provider := sdkmetric.NewMeterProvider(options...)
	if err := runtime.Start(runtime.WithMeterProvider(provider)); err != nil {
		_ = provider.Shutdown(ctx)
		return Telemetry{}, fmt.Errorf("runtime metrics: %w", err)
	}
	return Telemetry{
		MeterProvider:  provider,
		MetricsHandler: promhttp.HandlerFor(registry, promhttp.HandlerOpts{}),
		Shutdown:       provider.Shutdown,
	}, nil
}

// otlpEnabled reports whether an endpoint is set. Without one the exporter would send to
// localhost.
func otlpEnabled(getenv func(string) (string, bool)) bool {
	for _, name := range []string{"OTEL_EXPORTER_OTLP_ENDPOINT", "OTEL_EXPORTER_OTLP_METRICS_ENDPOINT"} {
		if value, _ := getenv(name); value != "" {
			return true
		}
	}
	return false
}
