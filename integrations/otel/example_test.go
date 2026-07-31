package otel_test

import (
	"context"
	"os"

	"github.com/adamreaksmey/glow"
	glowotel "github.com/adamreaksmey/glow/integrations/otel"
	oteltrace "go.opentelemetry.io/otel/trace"
)

func ExampleEnrich() {
	traceID, _ := oteltrace.TraceIDFromHex("0102030405060708090a0b0c0d0e0f10")
	spanID, _ := oteltrace.SpanIDFromHex("0102030405060708")
	ctx := oteltrace.ContextWithSpanContext(
		context.Background(),
		oteltrace.NewSpanContext(oteltrace.SpanContextConfig{
			TraceID:    traceID,
			SpanID:     spanID,
			TraceFlags: oteltrace.FlagsSampled,
		}),
	)

	logger := glow.New(
		glow.WithService("api"),
		glow.WithTheme(glow.ThemeClassic),
		glow.WithColor(false),
		glow.WithWriter(os.Stdout),
	)
	logger = glowotel.Enrich(logger, ctx).Context("AuthService")
	logger.Info("Processing request")
	// Output:
	// INFO [AuthService] Processing request
	//   traceID: 0102030405060708090a0b0c0d0e0f10
	//   spanID:  0102030405060708
}
