// Package otel extracts OpenTelemetry trace metadata into Glow log fields.
//
//	logger = glowotel.Enrich(logger, request.Context())
//	logger.Info("handling request")
//
// This module depends on go.opentelemetry.io/otel and is not imported by the
// core glow package. Explicit [glow.TraceID]/[glow.SpanID] values win over
// extracted IDs when using [Enrich]; [With] applies extraction with normal
// last-write-wins merge semantics.
package otel

import (
	"context"

	"github.com/adamreaksmey/glow"
	oteltrace "go.opentelemetry.io/otel/trace"
)

// Fields returns [glow.TraceID] and [glow.SpanID] fields from the active span
// in ctx when the span context is valid. A missing or invalid span yields nil.
func Fields(ctx context.Context) []glow.Field {
	if ctx == nil {
		return nil
	}
	spanContext := oteltrace.SpanFromContext(ctx).SpanContext()
	if !spanContext.IsValid() {
		return nil
	}
	return []glow.Field{
		glow.TraceID(spanContext.TraceID().String()),
		glow.SpanID(spanContext.SpanID().String()),
	}
}

// With returns a derived logger that includes [Fields] from ctx.
// Extracted IDs override matching keys already inherited on logger
// (standard [glow.MergeFields] last-write-wins). Prefer [Enrich] when
// explicit TraceID/SpanID values already on the logger should win.
func With(logger *glow.Logger, ctx context.Context) *glow.Logger {
	fields := Fields(ctx)
	if len(fields) == 0 {
		return ensureLogger(logger)
	}
	return ensureLogger(logger).With(fields...)
}

// Enrich returns a derived logger that includes [Fields] from ctx only for
// keys not already present on logger. Explicit [glow.TraceID]/[glow.SpanID]
// attached earlier therefore take precedence over extracted IDs. Call-site
// fields still override both through normal merge rules.
func Enrich(logger *glow.Logger, ctx context.Context) *glow.Logger {
	fields := Fields(ctx)
	if len(fields) == 0 {
		return ensureLogger(logger)
	}
	return ensureLogger(logger).WithUnlessPresent(fields...)
}

func ensureLogger(logger *glow.Logger) *glow.Logger {
	if logger == nil {
		return glow.New()
	}
	return logger
}
