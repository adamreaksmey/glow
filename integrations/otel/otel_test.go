package otel_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/adamreaksmey/glow"
	glowotel "github.com/adamreaksmey/glow/integrations/otel"
	glowhttp "github.com/adamreaksmey/glow/middleware/http"
	oteltrace "go.opentelemetry.io/otel/trace"
)

const (
	testTraceHex = "0102030405060708090a0b0c0d0e0f10"
	testSpanHex  = "0102030405060708"
)

func TestFieldsExtractsValidSpanContext(t *testing.T) {
	t.Parallel()

	fields := glowotel.Fields(spanContext(t))
	if len(fields) != 2 {
		t.Fatalf("field count: got %d want 2", len(fields))
	}
	assertStringField(t, fields[0], glow.FieldTraceID, testTraceHex)
	assertStringField(t, fields[1], glow.FieldSpanID, testSpanHex)
}

func TestFieldsIgnoresInvalidOrNilContext(t *testing.T) {
	t.Parallel()

	if fields := glowotel.Fields(context.Background()); fields != nil {
		t.Fatalf("background context: got %v", fields)
	}
	if fields := glowotel.Fields(nil); fields != nil {
		t.Fatalf("nil context: got %v", fields)
	}
}

func TestWithOverridesExistingTraceFields(t *testing.T) {
	t.Parallel()

	capture := &captureHandler{}
	logger := glow.New(glow.WithHandler(capture), glow.WithWriter(io.Discard)).
		With(glow.TraceID("explicit"), glow.SpanID("explicit-span"))
	enriched := glowotel.With(logger, spanContext(t))
	enriched.Info("from otel with")

	assertField(t, capture.last, glow.FieldTraceID, testTraceHex)
	assertField(t, capture.last, glow.FieldSpanID, testSpanHex)
}

func TestEnrichKeepsExplicitTraceFields(t *testing.T) {
	t.Parallel()

	capture := &captureHandler{}
	logger := glow.New(glow.WithHandler(capture), glow.WithWriter(io.Discard)).
		With(glow.TraceID("explicit"))
	enriched := glowotel.Enrich(logger, spanContext(t))
	enriched.Info("from otel enrich")

	assertField(t, capture.last, glow.FieldTraceID, "explicit")
	assertField(t, capture.last, glow.FieldSpanID, testSpanHex)
}

func TestEnrichPropagatesThroughContextAndClone(t *testing.T) {
	t.Parallel()

	capture := &captureHandler{}
	base := glowotel.Enrich(
		glow.New(glow.WithHandler(capture), glow.WithWriter(io.Discard)),
		spanContext(t),
	)
	child := base.Context("Payments").Clone()
	child.Info("inherited")

	if capture.last.Context != "Payments" {
		t.Fatalf("context: got %q", capture.last.Context)
	}
	assertField(t, capture.last, glow.FieldTraceID, testTraceHex)
	assertField(t, capture.last, glow.FieldSpanID, testSpanHex)
}

func TestEnrichPropagatesThroughHTTPMiddleware(t *testing.T) {
	t.Parallel()

	capture := &captureHandler{}
	logger := glowotel.Enrich(
		glow.New(glow.WithHandler(capture), glow.WithWriter(io.Discard)),
		spanContext(t),
	)
	handler := glowhttp.Middleware(logger)(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusOK)
	}))

	request := httptest.NewRequest(http.MethodGet, "/checkout", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	assertField(t, capture.last, glow.FieldTraceID, testTraceHex)
	assertField(t, capture.last, glow.FieldSpanID, testSpanHex)
}

func TestEnrichPropagatesThroughSlog(t *testing.T) {
	t.Parallel()

	capture := &captureHandler{}
	logger := glowotel.Enrich(
		glow.New(glow.WithHandler(capture), glow.WithWriter(io.Discard)),
		spanContext(t),
	)
	slog.New(logger.SlogHandler()).Info("traced slog")

	if capture.last.Message != "traced slog" {
		t.Fatalf("message: got %q", capture.last.Message)
	}
	assertField(t, capture.last, glow.FieldTraceID, testTraceHex)
	assertField(t, capture.last, glow.FieldSpanID, testSpanHex)
}

func TestCallSiteOverridesEnrichedIDs(t *testing.T) {
	t.Parallel()

	capture := &captureHandler{}
	logger := glowotel.Enrich(
		glow.New(glow.WithHandler(capture), glow.WithWriter(io.Discard)),
		spanContext(t),
	)
	logger.Info("override", glow.TraceID("call-trace"), glow.SpanID("call-span"))

	assertField(t, capture.last, glow.FieldTraceID, "call-trace")
	assertField(t, capture.last, glow.FieldSpanID, "call-span")
}

func spanContext(t *testing.T) context.Context {
	t.Helper()
	traceID, err := oteltrace.TraceIDFromHex(testTraceHex)
	if err != nil {
		t.Fatalf("TraceIDFromHex: %v", err)
	}
	spanID, err := oteltrace.SpanIDFromHex(testSpanHex)
	if err != nil {
		t.Fatalf("SpanIDFromHex: %v", err)
	}
	spanContext := oteltrace.NewSpanContext(oteltrace.SpanContextConfig{
		TraceID:    traceID,
		SpanID:     spanID,
		TraceFlags: oteltrace.FlagsSampled,
	})
	return oteltrace.ContextWithSpanContext(context.Background(), spanContext)
}

func assertStringField(t *testing.T, field glow.Field, key, want string) {
	t.Helper()
	if field.Key != key || field.String != want {
		t.Fatalf("field: got key=%q value=%q want key=%q value=%q", field.Key, field.String, key, want)
	}
}

func assertField(t *testing.T, entry glow.Entry, key, want string) {
	t.Helper()
	for _, field := range entry.Fields {
		if field.Key != key {
			continue
		}
		if field.String != want {
			t.Fatalf("field %q: got %q want %q", key, field.String, want)
		}
		return
	}
	t.Fatalf("missing field %q in %+v", key, entry.Fields)
}

type captureHandler struct {
	last glow.Entry
}

func (handler *captureHandler) Enabled(glow.Level) bool { return true }

func (handler *captureHandler) Handle(entry glow.Entry) error {
	handler.last = entry.Clone()
	return nil
}
