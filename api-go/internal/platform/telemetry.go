// telemetry.go wires OpenTelemetry traces, logs and metrics for the Go API
// (ADR 0027). All three export OTLP/gRPC to the Container Apps managed-environment
// OTel agent, which forwards them to Application Insights; there is no direct
// Azure Monitor exporter.
package platform

import (
	"context"
	"log/slog"
	"os"
	"strings"

	"go.opentelemetry.io/contrib/instrumentation/runtime"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploggrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetricgrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/propagation"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"
)

// defaultServiceName labels traces when OTEL_SERVICE_NAME is unset.
const defaultServiceName = "town-crier-api-go"

// postgresDatabasePrefix is the shared prefix on the Postgres database names
// (town_crier_prod / town_crier_dev); the suffix is the deployment environment.
const postgresDatabasePrefix = "town_crier_"

// deploymentEnvironment derives the deployment.environment resource attribute
// value from the POSTGRES_DB name. "town_crier_prod" -> "prod",
// "town_crier_dev" -> "dev". An empty database (local dev, tests) or any name
// without the expected "town_crier_" prefix returns "" so the caller omits the
// attribute rather than emitting deployment.environment="".
func deploymentEnvironment(postgresDB string) string {
	env, ok := strings.CutPrefix(postgresDB, postgresDatabasePrefix)
	if !ok {
		return ""
	}
	return env
}

// newTelemetryResource builds the OTel resource shared by the trace, log and
// metric providers. service.name keeps the town-crier-{api,worker}-go role names
// so existing dashboards keep matching. WithFromEnv is applied last so an
// infra-injected OTEL_RESOURCE_ATTRIBUTES can override these explicit values.
func newTelemetryResource(ctx context.Context, serviceName, postgresDB string) (*resource.Resource, error) {
	attrs := []attribute.KeyValue{semconv.ServiceName(serviceName)}
	if env := deploymentEnvironment(postgresDB); env != "" {
		attrs = append(attrs, semconv.DeploymentEnvironment(env))
	}
	return resource.New(ctx,
		resource.WithAttributes(attrs...),
		resource.WithFromEnv(),
	)
}

func noopShutdown(context.Context) error { return nil }

// SetupTelemetry configures the global OpenTelemetry tracer, logger and meter
// providers.
//
// When OTEL_EXPORTER_OTLP_ENDPOINT is unset or empty it self-disables: the
// global no-op providers are left in place and a no-op shutdown is returned.
//
// When the endpoint is set it installs OTLP/gRPC trace, log and metric
// providers (the exporters dial lazily, so this never blocks on an unreachable
// collector), sets a W3C TraceContext propagator, starts Go runtime metrics,
// and returns a combined shutdown that flushes all three providers.
func SetupTelemetry(ctx context.Context, logger *slog.Logger) (func(context.Context) error, error) {
	endpoint := os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT")
	if endpoint == "" {
		logger.InfoContext(ctx, "telemetry disabled", "reason", "OTEL_EXPORTER_OTLP_ENDPOINT unset")
		return noopShutdown, nil
	}

	serviceName := os.Getenv("OTEL_SERVICE_NAME")
	if serviceName == "" {
		serviceName = defaultServiceName
	}
	res, err := newTelemetryResource(ctx, serviceName, os.Getenv("POSTGRES_DB"))
	if err != nil {
		return nil, err
	}

	traceExporter, err := otlptracegrpc.New(ctx)
	if err != nil {
		return nil, err
	}
	tp := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(traceExporter),
		sdktrace.WithResource(res),
	)
	otel.SetTracerProvider(tp)
	otel.SetTextMapPropagator(propagation.TraceContext{})

	logExporter, err := otlploggrpc.New(ctx)
	if err != nil {
		if shutdownErr := tp.Shutdown(ctx); shutdownErr != nil {
			logger.ErrorContext(ctx, "tracer shutdown after log-exporter failure", "error", shutdownErr)
		}
		return nil, err
	}
	lp := sdklog.NewLoggerProvider(
		sdklog.WithProcessor(sdklog.NewBatchProcessor(logExporter)),
		sdklog.WithResource(res),
	)
	otel.SetLoggerProvider(lp)

	metricExporter, err := otlpmetricgrpc.New(ctx)
	if err != nil {
		if shutdownErr := tp.Shutdown(ctx); shutdownErr != nil {
			logger.ErrorContext(ctx, "tracer shutdown after metric-exporter failure", "error", shutdownErr)
		}
		if shutdownErr := lp.Shutdown(ctx); shutdownErr != nil {
			logger.ErrorContext(ctx, "logger shutdown after metric-exporter failure", "error", shutdownErr)
		}
		return nil, err
	}
	mp := sdkmetric.NewMeterProvider(
		sdkmetric.WithReader(sdkmetric.NewPeriodicReader(metricExporter)),
		sdkmetric.WithResource(res),
	)
	otel.SetMeterProvider(mp)

	// A runtime.Start failure is non-fatal: the rest of the telemetry pipeline still flows.
	if rerr := runtime.Start(runtime.WithMeterProvider(mp)); rerr != nil {
		logger.ErrorContext(ctx, "runtime metrics start failed; continuing without them", "error", rerr)
	}

	logger.InfoContext(ctx, "telemetry enabled", "endpoint", endpoint, "service", serviceName)

	return func(shutdownCtx context.Context) error {
		errTrace := tp.Shutdown(shutdownCtx)
		errLog := lp.Shutdown(shutdownCtx)
		errMetric := mp.Shutdown(shutdownCtx)
		switch {
		case errTrace != nil:
			return errTrace
		case errLog != nil:
			return errLog
		default:
			return errMetric
		}
	}, nil
}

// CurrentDeploymentEnvironment is the deployment environment ("prod", "dev")
// derived from POSTGRES_DB, or "" when it cannot be derived.
func CurrentDeploymentEnvironment() string {
	return deploymentEnvironment(os.Getenv("POSTGRES_DB"))
}
