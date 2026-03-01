// Package tracing provides OpenTelemetry tracing setup for the Gohnnect application.
// When tracing is disabled (no OTEL endpoint configured), all functions return
// no-op values so call sites do not need nil checks.
package tracing

import (
	"context"
	"fmt"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.30.0"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"
)

// Provider wraps the OTEL TracerProvider and provides a Shutdown method.
type Provider struct {
	tp      *sdktrace.TracerProvider
	tracer  trace.Tracer
	enabled bool
}

// Init sets up the OTEL TracerProvider with an OTLP HTTP exporter.
// If endpoint is empty, tracing is disabled and a no-op tracer is used.
//
// The caller must call Shutdown on application exit.
func Init(ctx context.Context, serviceName, endpoint string) (*Provider, error) {
	if endpoint == "" {
		// Tracing disabled — return a no-op provider.
		noopTP := noop.NewTracerProvider()
		return &Provider{
			tracer:  noopTP.Tracer(serviceName),
			enabled: false,
		}, nil
	}

	exporter, err := otlptracehttp.New(ctx,
		otlptracehttp.WithEndpointURL(endpoint),
	)
	if err != nil {
		return nil, fmt.Errorf("tracing: create OTLP exporter: %w", err)
	}

	res, err := resource.New(ctx,
		resource.WithAttributes(
			semconv.ServiceNameKey.String(serviceName),
		),
	)
	if err != nil {
		return nil, fmt.Errorf("tracing: create resource: %w", err)
	}

	tp := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exporter),
		sdktrace.WithResource(res),
	)

	// Register as the global TracerProvider so otel.Tracer() works throughout the app.
	otel.SetTracerProvider(tp)

	// Set up W3C Trace Context propagation.
	otel.SetTextMapPropagator(propagation.TraceContext{})

	return &Provider{
		tp:      tp,
		tracer:  tp.Tracer(serviceName),
		enabled: true,
	}, nil
}

// Enabled returns true if tracing is active.
func (p *Provider) Enabled() bool {
	return p.enabled
}

// Tracer returns the application tracer.
func (p *Provider) Tracer() trace.Tracer {
	return p.tracer
}

// Shutdown flushes pending spans and shuts down the TracerProvider.
func (p *Provider) Shutdown(ctx context.Context) error {
	if p.tp != nil {
		return p.tp.Shutdown(ctx)
	}
	return nil
}

// StartSpan is a convenience wrapper that starts a new span with the given name
// as a child of any span in the context.
func (p *Provider) StartSpan(ctx context.Context, name string, opts ...trace.SpanStartOption) (context.Context, trace.Span) {
	return p.tracer.Start(ctx, name, opts...)
}

// SpanFromContext returns the current span from the context.
func SpanFromContext(ctx context.Context) trace.Span {
	return trace.SpanFromContext(ctx)
}

// InjectTraceContext serialises the current span context as a W3C traceparent
// string suitable for passing to the Java executor.
func InjectTraceContext(ctx context.Context) string {
	sc := trace.SpanFromContext(ctx).SpanContext()
	if !sc.IsValid() {
		return ""
	}
	// W3C traceparent format: version-traceId-spanId-traceFlags
	return fmt.Sprintf("00-%s-%s-%s",
		sc.TraceID().String(),
		sc.SpanID().String(),
		sc.TraceFlags().String(),
	)
}
