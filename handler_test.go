package glow

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"os"
	"strings"
	"testing"
	"time"
)

func fixedEntry() Entry {
	return Entry{
		Time:    time.Date(2026, 7, 31, 8, 54, 23, 0, time.UTC),
		Level:   InfoLevel,
		Message: "Server started",
		Service: "payments",
		PID:     8421,
	}
}

func TestDevelopmentThemesGolden(t *testing.T) {
	t.Parallel()

	entry := fixedEntry()
	style := developmentStyle{color: false, showTimestamp: true, showPID: true}

	cases := []struct {
		theme Theme
		want  string
	}{
		{
			theme: ThemeDefault,
			want:  "[payments] 8421 - 07/31/2026, 08:54:23 AM   INFO  Server started\n",
		},
		{
			theme: ThemeMinimal,
			want:  "08:54:23 INFO Server started\n",
		},
		{
			theme: ThemeCompact,
			want:  "I Server started\n",
		},
		{
			theme: ThemeClassic,
			want:  "INFO Server started\n",
		},
	}

	for _, testCase := range cases {
		testCase := testCase
		t.Run(testCase.theme.String(), func(t *testing.T) {
			t.Parallel()
			got := formatDevelopment(entry, testCase.theme, style)
			if got != testCase.want {
				t.Fatalf("theme %s:\ngot  %q\nwant %q", testCase.theme, got, testCase.want)
			}
		})
	}
}

func TestDevelopmentThemesAllLevels(t *testing.T) {
	t.Parallel()

	levels := []Level{DebugLevel, InfoLevel, WarnLevel, ErrorLevel, FatalLevel, PanicLevel}
	themes := []Theme{ThemeDefault, ThemeMinimal, ThemeCompact, ThemeClassic}
	style := developmentStyle{color: false, showTimestamp: true, showPID: true}

	for _, theme := range themes {
		for _, level := range levels {
			entry := fixedEntry()
			entry.Level = level
			entry.Message = "msg"
			got := formatDevelopment(entry, theme, style)
			if !strings.Contains(got, "msg") {
				t.Fatalf("%s/%s missing message: %q", theme, level, got)
			}
			if strings.Contains(got, "\033[") {
				t.Fatalf("%s/%s unexpectedly colored: %q", theme, level, got)
			}
		}
	}
}

func TestDevelopmentContextAndAlignedFields(t *testing.T) {
	t.Parallel()

	entry := fixedEntry()
	entry.Context = "AuthService"
	entry.Message = "User logged in"
	entry.Fields = []Field{
		Int("id", 42),
		String("role", "admin"),
	}

	got := formatDevelopment(entry, ThemeClassic, developmentStyle{color: false})
	want := "INFO [AuthService] User logged in\n  id:   42\n  role: admin\n"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestDevelopmentSensitiveRedacted(t *testing.T) {
	t.Parallel()

	entry := fixedEntry()
	entry.Fields = []Field{Sensitive("apiKey", "secret")}
	got := formatDevelopment(entry, ThemeClassic, developmentStyle{color: false})
	if strings.Contains(got, "secret") {
		t.Fatalf("sensitive value leaked: %q", got)
	}
	if !strings.Contains(got, RedactedValue) {
		t.Fatalf("expected redaction marker in %q", got)
	}
}

func TestDevelopmentColorWhenForced(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer
	enabled := true
	handler := NewDevelopmentHandler(&buffer).
		SetTheme(ThemeClassic).
		SetColor(enabled)
	if err := handler.Handle(fixedEntry()); err != nil {
		t.Fatal(err)
	}
	got := buffer.String()
	if !strings.Contains(got, ansiLevelInfo) {
		t.Fatalf("expected ANSI color codes in %q", got)
	}
	if !strings.HasSuffix(got, ansiReset+" Server started\n") && !strings.Contains(got, ansiReset) {
		t.Fatalf("expected reset sequences in %q", got)
	}
}

func TestDevelopmentNoColorOnRedirectedWriter(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer
	handler := NewDevelopmentHandler(&buffer).SetTheme(ThemeClassic)
	if err := handler.Handle(fixedEntry()); err != nil {
		t.Fatal(err)
	}
	got := buffer.String()
	if strings.Contains(got, "\033[") {
		t.Fatalf("redirected writer must not colorize: %q", got)
	}
	if got != "INFO Server started\n" {
		t.Fatalf("got %q", got)
	}
}

func TestDevelopmentDefaultPathUsesTheme(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer
	logger := New(
		WithWriter(&buffer),
		WithService("api"),
		WithTheme(ThemeClassic),
		WithColor(false),
	)
	logger.Info("Server started")
	if buffer.String() != "INFO Server started\n" {
		t.Fatalf("got %q", buffer.String())
	}
}

func TestJSONHandlerDeterministicContract(t *testing.T) {
	t.Parallel()

	entry := fixedEntry()
	entry.Context = "AuthService"
	entry.Message = "User logged in"
	entry.Fields = []Field{
		Int("id", 42),
		String("role", "admin"),
		Bool("ok", true),
		Float64("ratio", 1.5),
		Sensitive("token", "secret"),
	}

	payload, err := encodeEntryJSON(entry, jsonEncodeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	got := string(payload)
	if strings.Contains(got, "\033[") {
		t.Fatal("JSON must not include ANSI styling")
	}
	if strings.Contains(got, "secret") {
		t.Fatal("sensitive value leaked into JSON")
	}

	wantPrefix := `{"timestamp":"2026-07-31T08:54:23Z","level":"info","service":"payments","pid":8421,"context":"AuthService","message":"User logged in","id":42,"role":"admin","ok":true,"ratio":1.5,"token":"[REDACTED]"}` + "\n"
	if got != wantPrefix {
		t.Fatalf("got  %s\nwant %s", got, wantPrefix)
	}

	var decoded map[string]any
	if err := json.Unmarshal(payload, &decoded); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
}

func TestJSONHandlerEscapesUnusualStrings(t *testing.T) {
	t.Parallel()

	entry := fixedEntry()
	entry.Message = "line1\nline2\t\"quoted\"\\slash"
	entry.Fields = []Field{
		String("emoji", "🚀"),
		String("control", "a\x00b"),
	}

	payload, err := encodeEntryJSON(entry, jsonEncodeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(payload, &decoded); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, payload)
	}
	if decoded["message"] != entry.Message {
		t.Fatalf("message round-trip failed: %#v", decoded["message"])
	}
	if decoded["emoji"] != "🚀" {
		t.Fatalf("emoji: %#v", decoded["emoji"])
	}
}

func TestJSONHandlerTypedFieldOrderStable(t *testing.T) {
	t.Parallel()

	entry := fixedEntry()
	entry.Fields = []Field{
		String("z", "last-key-first"),
		Int("a", 1),
		String("m", "mid"),
	}
	payload, err := encodeEntryJSON(entry, jsonEncodeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	text := string(payload)
	zPos := strings.Index(text, `"z"`)
	aPos := strings.Index(text, `"a"`)
	mPos := strings.Index(text, `"m"`)
	if !(zPos < aPos && aPos < mPos) {
		t.Fatalf("field order not preserved: %s", text)
	}
}

func TestJSONHandlerOmitsEmptyContext(t *testing.T) {
	t.Parallel()

	payload, err := encodeEntryJSON(fixedEntry(), jsonEncodeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(payload), `"context"`) {
		t.Fatalf("empty context should be omitted: %s", payload)
	}
}

func TestJSONHandlerErrorAndDuration(t *testing.T) {
	t.Parallel()

	entry := fixedEntry()
	entry.Fields = []Field{
		Err(errors.New(`boom "now"`)),
		Duration("latency", 5*time.Millisecond),
	}
	payload, err := encodeEntryJSON(entry, jsonEncodeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(payload, &decoded); err != nil {
		t.Fatal(err)
	}
	errorObject, ok := decoded["error"].(map[string]any)
	if !ok {
		t.Fatalf("error should be an object: %#v", decoded["error"])
	}
	if errorObject["message"] != `boom "now"` {
		t.Fatalf("error.message: %#v", errorObject["message"])
	}
	if errorObject["reason"] != `boom "now"` {
		t.Fatalf("error.reason: %#v", errorObject["reason"])
	}
	if decoded["latency"] != "5ms" {
		t.Fatalf("latency: %#v", decoded["latency"])
	}
}

func TestJSONHandlerNaNBecomesNull(t *testing.T) {
	t.Parallel()

	entry := fixedEntry()
	entry.Fields = []Field{Float64("bad", math.NaN())}
	payload, err := encodeEntryJSON(entry, jsonEncodeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(payload), `"bad":null`) {
		t.Fatalf("NaN should encode as null: %s", payload)
	}
}

func TestJSONHandlerViaLogger(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer
	logger := New(
		WithService("api"),
		WithHandler(NewJSONHandler(&buffer)),
	)
	logger.Info("hello", String("k", "v"))

	var decoded map[string]any
	if err := json.Unmarshal(buffer.Bytes(), &decoded); err != nil {
		t.Fatalf("invalid JSON %q: %v", buffer.String(), err)
	}
	if decoded["level"] != "info" || decoded["message"] != "hello" || decoded["k"] != "v" {
		t.Fatalf("unexpected payload: %#v", decoded)
	}
	if decoded["service"] != "api" {
		t.Fatalf("service: %#v", decoded["service"])
	}
}

func TestDefaultHandlerHonorsColorOverrideOff(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer
	logger := New(WithWriter(&buffer), WithTheme(ThemeCompact), WithColor(false), WithService("x"))
	logger.Warn("Redis disconnected")
	if buffer.String() != "W Redis disconnected\n" {
		t.Fatalf("got %q", buffer.String())
	}
}

func TestThemeString(t *testing.T) {
	t.Parallel()

	if ThemeDefault.String() != "default" || ThemeMinimal.String() != "minimal" {
		t.Fatal("unexpected theme names")
	}
}

func TestNOColorEnvDisablesAutoColor(t *testing.T) {
	t.Setenv(noColorEnvVar, "1")
	if shouldColorize(os.Stdout, nil) {
		t.Fatal("NO_COLOR should disable auto color")
	}
	enabled := true
	if !shouldColorize(os.Stdout, &enabled) {
		t.Fatal("explicit WithColor(true) should override NO_COLOR")
	}
}
