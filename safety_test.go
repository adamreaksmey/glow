package glow

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestSensitiveRedactedByDefault(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer
	logger := New(
		WithWriter(&buffer),
		WithTheme(ThemeClassic),
		WithColor(false),
		WithService("api"),
	)
	logger.Info("API request", Sensitive("apiKey", "super-secret"))
	got := buffer.String()
	if strings.Contains(got, "super-secret") {
		t.Fatalf("secret leaked: %q", got)
	}
	if !strings.Contains(got, RedactedValue) {
		t.Fatalf("expected redaction in %q", got)
	}
}

func TestUnsafeShowSensitiveIsConspicuous(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer
	logger := New(
		WithWriter(&buffer),
		WithTheme(ThemeClassic),
		WithColor(false),
		WithService("api"),
		WithUnsafeShowSensitive(),
	)
	logger.Info("API request", Sensitive("apiKey", "super-secret"))
	if !strings.Contains(buffer.String(), "super-secret") {
		t.Fatalf("unsafe override should reveal value: %q", buffer.String())
	}
}

func TestJSONHandlerAllowUnsafeSensitiveValues(t *testing.T) {
	t.Parallel()

	entry := fixedEntry()
	entry.Fields = []Field{Sensitive("token", "super-secret")}
	payload, err := encodeEntryJSON(entry, jsonEncodeOptions{unsafeShowSensitive: true})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(payload), "super-secret") {
		t.Fatalf("expected raw sensitive value: %s", payload)
	}
}

func TestFormatValueRedactsSensitive(t *testing.T) {
	t.Parallel()

	field := Sensitive("password", "hunter2")
	if field.FormatValue() != RedactedValue {
		t.Fatalf("FormatValue must redact, got %q", field.FormatValue())
	}
	if field.String != "hunter2" {
		t.Fatal("underlying String must remain intact until redaction policy applies")
	}
}

func TestCallerCaptureAndProjectRoot(t *testing.T) {
	t.Parallel()

	var capture captureHandler
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	projectRoot := filepath.Dir(thisFile)
	logger := New(
		WithHandler(&capture),
		WithWriter(io.Discard),
		WithProjectRoot(projectRoot),
	)
	logger.Info("Configuration loaded", Caller())

	wantSuffix := filepath.Base(thisFile)
	if capture.last.Caller == "" {
		t.Fatal("caller metadata missing")
	}
	if !strings.Contains(capture.last.Caller, wantSuffix) {
		t.Fatalf("caller %q should include %q", capture.last.Caller, wantSuffix)
	}
	if strings.HasPrefix(capture.last.Caller, projectRoot) {
		t.Fatalf("project root should be trimmed: %q", capture.last.Caller)
	}
	for _, field := range capture.last.Fields {
		if field.Kind == FieldKindCaller {
			t.Fatal("caller marker must be removed from entry fields")
		}
	}
}

func TestCallerAppearsInDevelopmentAndJSON(t *testing.T) {
	t.Parallel()

	entry := fixedEntry()
	entry.Caller = "config/loader.go:127"
	got := formatDevelopment(entry, ThemeClassic, developmentStyle{color: false})
	if !strings.Contains(got, "config/loader.go:127") {
		t.Fatalf("development output missing caller: %q", got)
	}

	payload, err := encodeEntryJSON(entry, jsonEncodeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(payload, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded["caller"] != "config/loader.go:127" {
		t.Fatalf("json caller: %#v", decoded["caller"])
	}
}

func TestCallerInheritedFromWith(t *testing.T) {
	t.Parallel()

	var capture captureHandler
	logger := New(WithHandler(&capture), WithWriter(io.Discard)).With(Caller())
	logger.Info("once")
	logger.Info("twice")
	if capture.last.Caller == "" {
		t.Fatal("inherited Caller marker should resolve on each log call")
	}
}

func TestWrappedErrorRendering(t *testing.T) {
	t.Parallel()

	inner := errors.New("connection refused")
	outer := fmt.Errorf("create payment: %w", inner)
	detail := RenderError(outer, ErrorRenderOptions{})
	if detail.Message != outer.Error() {
		t.Fatalf("message: %q", detail.Message)
	}
	if detail.Reason != inner.Error() {
		t.Fatalf("reason should be innermost, got %q", detail.Reason)
	}
	if len(detail.Chain) < 2 {
		t.Fatalf("expected unwrap chain, got %#v", detail.Chain)
	}
}

func TestRegisterErrorRenderer(t *testing.T) {
	t.Parallel()

	special := &specialError{text: "rendered-by-custom"}
	RegisterErrorRenderer(ErrorRendererFunc(func(err error) (ErrorDetail, bool) {
		matched, ok := err.(*specialError)
		if !ok {
			return ErrorDetail{}, false
		}
		return ErrorDetail{
			Message:  matched.text,
			Reason:   "custom-reason",
			Location: "payment/service.go:142",
		}, true
	}))

	detail := RenderError(special, ErrorRenderOptions{})
	if detail.Message != "rendered-by-custom" || detail.Location != "payment/service.go:142" {
		t.Fatalf("custom renderer not applied: %#v", detail)
	}
}

func TestErrorStacksWhenAvailable(t *testing.T) {
	t.Parallel()

	err := &stackedError{
		text:   "boom",
		frames: captureTestFrames(),
	}
	withoutStack := RenderError(err, ErrorRenderOptions{IncludeStack: false})
	if withoutStack.Stack != "" {
		t.Fatal("stack should be omitted when IncludeStack is false")
	}
	withStack := RenderError(err, ErrorRenderOptions{IncludeStack: true})
	if withStack.Stack == "" {
		t.Fatal("expected formatted stack")
	}
}

func TestDevelopmentErrorFieldUsesDetail(t *testing.T) {
	t.Parallel()

	entry := fixedEntry()
	entry.Fields = []Field{Err(fmt.Errorf("outer: %w", errors.New("connection refused")))}
	got := formatDevelopment(entry, ThemeClassic, developmentStyle{color: false})
	if !strings.Contains(got, "outer: connection refused") {
		t.Fatalf("missing error message: %q", got)
	}
	if !strings.Contains(got, "reason: connection refused") {
		t.Fatalf("missing reason: %q", got)
	}
}

func TestJSONErrorObjectContract(t *testing.T) {
	t.Parallel()

	entry := fixedEntry()
	entry.Fields = []Field{Err(fmt.Errorf("outer: %w", errors.New("inner")))}
	payload, err := encodeEntryJSON(entry, jsonEncodeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(payload, &decoded); err != nil {
		t.Fatal(err)
	}
	errorObject := decoded["error"].(map[string]any)
	chain, ok := errorObject["chain"].([]any)
	if !ok || len(chain) < 2 {
		t.Fatalf("expected chain in %#v", errorObject)
	}
}

func TestTrimProjectRoot(t *testing.T) {
	t.Parallel()

	got := trimProjectRoot("/home/dev/app/pkg/file.go", "/home/dev/app")
	if got != "pkg/file.go" {
		t.Fatalf("got %q", got)
	}
	got = trimProjectRoot("/other/file.go", "/home/dev/app")
	if got != "/other/file.go" {
		t.Fatalf("non-prefix path should stay absolute-ish, got %q", got)
	}
}

type specialError struct {
	text string
}

func (err *specialError) Error() string {
	return err.text
}

type stackedError struct {
	text   string
	frames []uintptr
}

func (err *stackedError) Error() string {
	return err.text
}

func (err *stackedError) StackTrace() []uintptr {
	return err.frames
}

func captureTestFrames() []uintptr {
	programCounters := make([]uintptr, 8)
	count := runtime.Callers(1, programCounters)
	return programCounters[:count]
}
