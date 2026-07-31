package glow

import (
	"context"
	"io"
	"log/slog"
	"testing"
)

func TestTraceIDSpanIDConstructors(t *testing.T) {
	t.Parallel()

	traceField := TraceID("abc-123-def")
	if traceField.Key != FieldTraceID || traceField.String != "abc-123-def" {
		t.Fatalf("TraceID: got %+v", traceField)
	}
	spanField := SpanID("xyz-789")
	if spanField.Key != FieldSpanID || spanField.String != "xyz-789" {
		t.Fatalf("SpanID: got %+v", spanField)
	}
	if TraceID("").IsValid() || SpanID("").IsValid() {
		t.Fatal("empty TraceID/SpanID must be omitted")
	}
}

func TestTraceMetadataInheritsThroughContextAndClone(t *testing.T) {
	t.Parallel()

	var capture captureHandler
	base := New(WithHandler(&capture), WithWriter(io.Discard)).
		With(TraceID("abc-123-def"), SpanID("xyz-789"))

	auth := base.Context("AuthService")
	auth.Info("Processing request")
	assertTraceFields(t, capture.last, "abc-123-def", "xyz-789")
	if capture.last.Context != "AuthService" {
		t.Fatalf("context: got %q", capture.last.Context)
	}

	capture.last = Entry{}
	cloned := base.Clone()
	cloned.Info("cloned")
	assertTraceFields(t, capture.last, "abc-123-def", "xyz-789")

	if len(base.fields) != 2 {
		t.Fatal("parent fields must remain unchanged after Context/Clone")
	}
}

func TestTraceCallSiteOverridesInherited(t *testing.T) {
	t.Parallel()

	var capture captureHandler
	logger := New(WithHandler(&capture), WithWriter(io.Discard)).
		With(TraceID("inherited-trace"), SpanID("inherited-span"))
	logger.Info("override", TraceID("call-trace"), SpanID("call-span"))
	assertTraceFields(t, capture.last, "call-trace", "call-span")
}

func TestWithUnlessPresentKeepsExplicitTraceIDs(t *testing.T) {
	t.Parallel()

	var capture captureHandler
	logger := New(WithHandler(&capture), WithWriter(io.Discard)).
		With(TraceID("explicit-trace")).
		WithUnlessPresent(TraceID("extracted-trace"), SpanID("extracted-span"))
	logger.Info("enriched")
	assertTraceFields(t, capture.last, "explicit-trace", "extracted-span")
}

func TestWithUnlessPresentNilLogger(t *testing.T) {
	t.Parallel()

	var capture captureHandler
	var logger *Logger
	derived := logger.WithUnlessPresent(TraceID("t1"), SpanID("s1"))
	wired := New(WithHandler(&capture), WithWriter(io.Discard)).With(derived.fields...)
	wired.Info("ok")
	assertTraceFields(t, capture.last, "t1", "s1")
}

func TestTraceMetadataPropagatesThroughSlog(t *testing.T) {
	t.Parallel()

	var capture captureHandler
	logger := New(WithHandler(&capture), WithWriter(io.Discard)).
		With(TraceID("slog-trace"), SpanID("slog-span"))
	slogLogger := slog.New(logger.SlogHandler())
	slogLogger.InfoContext(context.Background(), "from slog")

	if capture.last.Message != "from slog" {
		t.Fatalf("message: got %q", capture.last.Message)
	}
	assertTraceFields(t, capture.last, "slog-trace", "slog-span")
}

func assertTraceFields(t *testing.T, entry Entry, traceID, spanID string) {
	t.Helper()
	assertFieldValue(t, entry.Fields, FieldTraceID, traceID)
	assertFieldValue(t, entry.Fields, FieldSpanID, spanID)
}

func assertFieldValue(t *testing.T, fields []Field, key, want string) {
	t.Helper()
	for _, field := range fields {
		if field.Key != key {
			continue
		}
		if field.String != want {
			t.Fatalf("field %q: got %q want %q", key, field.String, want)
		}
		return
	}
	t.Fatalf("missing field %q (have %v)", key, fields)
}
