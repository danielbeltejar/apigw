package telemetry

import (
	"context"
	"log/slog"
	"time"

	"apigw/internal/config"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

// InitTracer initializes OpenTelemetry tracing if enabled.
func InitTracer(ctx context.Context, cfg config.Telemetry, logger *slog.Logger) (func(context.Context) error, trace.Tracer, error) {
	if !cfg.Enabled || cfg.OTLPEndpoint == "" {
		noop := func(context.Context) error { return nil }
		return noop, otel.Tracer(cfg.ServiceName), nil
	}

	exporter, err := otlptracehttp.New(ctx,
		otlptracehttp.WithEndpoint(cfg.OTLPEndpoint),
		otlptracehttp.WithInsecure(),
	)
	if err != nil {
		return nil, nil, err
	}

	provider := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exporter, sdktrace.WithBatchTimeout(time.Second*5)),
		sdktrace.WithResource(nil), // could enrich with service name via sdkresource
	)

	otel.SetTracerProvider(provider)
	otel.SetTextMapPropagator(propagation.TraceContext{})

	shutdown := func(ctx context.Context) error {
		return provider.Shutdown(ctx)
	}

	return shutdown, provider.Tracer(cfg.ServiceName), nil
}
