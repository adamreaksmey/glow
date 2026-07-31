package http_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/adamreaksmey/glow"
	"github.com/adamreaksmey/glow/glowtest"
	glowhttp "github.com/adamreaksmey/glow/middleware/http"
)

func TestMiddlewareLogsMethodPathStatus(t *testing.T) {
	t.Parallel()
	logger, logs := glowtest.NewLogger()
	handler := glowhttp.Middleware(logger)(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusCreated)
		_, _ = writer.Write([]byte("ok"))
	}))

	request := httptest.NewRequest(http.MethodPost, "/users", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusCreated {
		t.Fatalf("status: got %d want %d", recorder.Code, http.StatusCreated)
	}
	logs.AssertLen(t, 1)
	logs.AssertContext(t, "HTTP")
	logs.AssertMessage(t, "POST /users")
	logs.AssertFieldEquals(t, glowhttp.FieldMethod, http.MethodPost)
	logs.AssertFieldEquals(t, glowhttp.FieldPath, "/users")
	logs.AssertFieldEquals(t, glowhttp.FieldStatus, http.StatusCreated)
	logs.AssertLevel(t, glow.InfoLevel)
}

func TestMiddlewareWarnsOnClientError(t *testing.T) {
	t.Parallel()
	logger, logs := glowtest.NewLogger()
	handler := glowhttp.Middleware(logger)(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		http.Error(writer, "nope", http.StatusUnauthorized)
	}))

	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/login", nil))
	logs.AssertLevel(t, glow.WarnLevel)
	logs.AssertFieldEquals(t, glowhttp.FieldStatus, http.StatusUnauthorized)
}

func TestMiddlewareErrorsOnServerError(t *testing.T) {
	t.Parallel()
	logger, logs := glowtest.NewLogger()
	handler := glowhttp.Middleware(logger)(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		http.Error(writer, "boom", http.StatusBadGateway)
	}))

	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/pay", nil))
	logs.AssertLevel(t, glow.ErrorLevel)
	logs.AssertFieldEquals(t, glowhttp.FieldStatus, http.StatusBadGateway)
}

func TestMiddlewareSkipPaths(t *testing.T) {
	t.Parallel()
	logger, logs := glowtest.NewLogger()
	handler := glowhttp.Middleware(logger, glowhttp.WithSkipPaths("/healthz"))(
		http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
			writer.WriteHeader(http.StatusOK)
		}),
	)

	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/healthz", nil))
	logs.AssertEmpty(t)

	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/ready", nil))
	logs.AssertLen(t, 1)
}

func TestMiddlewareRecoversPanic(t *testing.T) {
	t.Parallel()
	logger, logs := glowtest.NewLogger()
	handler := glowhttp.Middleware(logger)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("handler exploded")
	}))

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/panic", nil))

	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("status: got %d want %d", recorder.Code, http.StatusInternalServerError)
	}
	logs.AssertLevel(t, glow.ErrorLevel)
	logs.AssertFieldEquals(t, glowhttp.FieldStatus, http.StatusInternalServerError)
}

func TestMiddlewareRepanic(t *testing.T) {
	t.Parallel()
	logger, _ := glowtest.NewLogger()
	handler := glowhttp.Middleware(logger, glowhttp.WithRepanic(true))(
		http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
			panic("repanic me")
		}),
	)

	defer func() {
		if recover() == nil {
			t.Fatal("expected panic to be re-thrown")
		}
	}()
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/panic", nil))
}

func TestMiddlewareCapturesRequestBody(t *testing.T) {
	t.Parallel()
	logger, logs := glowtest.NewLogger(glow.WithUnsafeShowSensitive())
	payload := `{"email":"a@b.c"}`
	handler := glowhttp.Middleware(
		logger,
		glowhttp.WithRequestBody(true),
		glowhttp.WithRedactBodies(false),
	)(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		body, err := io.ReadAll(request.Body)
		if err != nil {
			t.Fatalf("read body: %v", err)
		}
		if string(body) != payload {
			t.Fatalf("handler body: got %q want %q", body, payload)
		}
		writer.WriteHeader(http.StatusOK)
	}))

	request := httptest.NewRequest(http.MethodPost, "/signup", strings.NewReader(payload))
	request.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(httptest.NewRecorder(), request)

	logs.AssertFieldEquals(t, glowhttp.FieldRequestBody, payload)
}

func TestMiddlewareRedactsBodiesByDefault(t *testing.T) {
	t.Parallel()
	logger, logs := glowtest.NewLogger()
	handler := glowhttp.Middleware(logger, glowhttp.WithRequestBody(true))(
		http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
			writer.WriteHeader(http.StatusOK)
		}),
	)

	request := httptest.NewRequest(http.MethodPost, "/signup", strings.NewReader(`{"x":1}`))
	request.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(httptest.NewRecorder(), request)

	entry, ok := logs.Last()
	if !ok {
		t.Fatal("expected log entry")
	}
	for _, field := range entry.Fields {
		if field.Key != glowhttp.FieldRequestBody {
			continue
		}
		if field.Kind != glow.FieldKindSensitive {
			t.Fatalf("body kind: got %v want sensitive", field.Kind)
		}
		if field.FormatValue() != glow.RedactedValue {
			t.Fatalf("body value: got %q want redacted", field.FormatValue())
		}
		return
	}
	t.Fatal("request_body field missing")
}

func TestMiddlewareSkipsDisallowedContentType(t *testing.T) {
	t.Parallel()
	logger, logs := glowtest.NewLogger(glow.WithUnsafeShowSensitive())
	handler := glowhttp.Middleware(
		logger,
		glowhttp.WithRequestBody(true),
		glowhttp.WithRedactBodies(false),
	)(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusOK)
	}))

	request := httptest.NewRequest(http.MethodPost, "/upload", strings.NewReader("PNGDATA"))
	request.Header.Set("Content-Type", "image/png")
	handler.ServeHTTP(httptest.NewRecorder(), request)

	entry, ok := logs.Last()
	if !ok {
		t.Fatal("expected log entry")
	}
	for _, field := range entry.Fields {
		if field.Key == glowhttp.FieldRequestBody {
			t.Fatal("request_body should not be captured for image/png")
		}
	}
}

func TestMiddlewareRedactsSensitiveHeaders(t *testing.T) {
	t.Parallel()
	logger, logs := glowtest.NewLogger()
	handler := glowhttp.Middleware(
		logger,
		glowhttp.WithHeaders("Authorization", "X-Request-Id"),
	)(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusOK)
	}))

	request := httptest.NewRequest(http.MethodGet, "/secure", nil)
	request.Header.Set("Authorization", "Bearer secret-token")
	request.Header.Set("X-Request-Id", "req-1")
	handler.ServeHTTP(httptest.NewRecorder(), request)

	entry, ok := logs.Last()
	if !ok {
		t.Fatal("expected log entry")
	}
	foundAuth := false
	foundRequestID := false
	for _, field := range entry.Fields {
		switch field.Key {
		case "header.authorization":
			foundAuth = true
			if field.Kind != glow.FieldKindSensitive {
				t.Fatalf("authorization kind: got %v want sensitive", field.Kind)
			}
			if field.FormatValue() != glow.RedactedValue {
				t.Fatalf("authorization: got %q", field.FormatValue())
			}
		case "header.x-request-id":
			foundRequestID = true
			if field.String != "req-1" {
				t.Fatalf("request id: got %q", field.String)
			}
		}
	}
	if !foundAuth || !foundRequestID {
		t.Fatalf("missing header fields: auth=%v id=%v", foundAuth, foundRequestID)
	}
}

func TestMiddlewareCapturesResponseBody(t *testing.T) {
	t.Parallel()
	logger, logs := glowtest.NewLogger(glow.WithUnsafeShowSensitive())
	handler := glowhttp.Middleware(
		logger,
		glowhttp.WithResponseBody(true),
		glowhttp.WithRedactBodies(false),
	)(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		_, _ = writer.Write([]byte(`{"ok":true}`))
	}))

	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/ping", nil))
	logs.AssertFieldEquals(t, glowhttp.FieldResponseBody, `{"ok":true}`)
}

func TestMiddlewarePreservesInheritedTraceFields(t *testing.T) {
	t.Parallel()
	logger, logs := glowtest.NewLogger()
	logger = logger.With(glow.TraceID("http-trace"), glow.SpanID("http-span"))
	handler := glowhttp.Middleware(logger)(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusNoContent)
	}))

	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/users", nil))
	logs.AssertFieldEquals(t, glow.FieldTraceID, "http-trace")
	logs.AssertFieldEquals(t, glow.FieldSpanID, "http-span")
}

func TestLevelForStatus(t *testing.T) {
	t.Parallel()
	cases := []struct {
		status int
		level  glow.Level
	}{
		{http.StatusOK, glow.InfoLevel},
		{http.StatusNotFound, glow.WarnLevel},
		{http.StatusInternalServerError, glow.ErrorLevel},
	}
	for _, testCase := range cases {
		if got := glowhttp.LevelForStatus(testCase.status); got != testCase.level {
			t.Fatalf("status %d: got %v want %v", testCase.status, got, testCase.level)
		}
	}
}
