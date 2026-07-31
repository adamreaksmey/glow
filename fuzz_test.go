package glow

import (
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func FuzzEncodeEntryJSON(fuzz *testing.F) {
	fuzz.Add("hello", "role", "admin", int64(42), true)
	fuzz.Add("", "level", "info", int64(0), false)
	fuzz.Add("msg\n\t\"\\", "key with spaces", "val\x00", int64(-1), true)
	fuzz.Add(strings.Repeat("x", 256), "traceID", "abc", int64(1<<62), false)

	fuzz.Fuzz(func(test *testing.T, message, key, stringValue string, integer int64, flag bool) {
		if !utf8.ValidString(message) || !utf8.ValidString(key) || !utf8.ValidString(stringValue) {
			test.Skip("non-utf8 input")
		}
		entry := Entry{
			Time:    time.Unix(1_700_000_000, 123).UTC(),
			Level:   InfoLevel,
			Message: message,
			Service: "fuzz",
			PID:     7,
			Context: "Svc",
			Fields: []Field{
				String(sanitizeFuzzKey(key), stringValue),
				Int("id", int(integer)),
				Bool("ok", flag),
				Sensitive("secret", stringValue),
				Err(errors.New(stringValue)),
				Float64("ratio", float64(integer)/1000),
			},
		}
		payload, err := encodeEntryJSON(entry, jsonEncodeOptions{})
		if err != nil {
			test.Fatalf("encode: %v", err)
		}
		if len(payload) == 0 || payload[len(payload)-1] != '\n' {
			test.Fatalf("expected newline-terminated payload, got %q", payload)
		}
		var decoded map[string]any
		if err := json.Unmarshal(payload, &decoded); err != nil {
			test.Fatalf("invalid JSON %q: %v", payload, err)
		}
		if _, ok := decoded[ReservedKeyMessage]; !ok {
			test.Fatalf("missing message key in %v", decoded)
		}
		if secret, ok := decoded["secret"].(string); ok && secret != RedactedValue {
			test.Fatalf("sensitive value not redacted: %q", secret)
		}
	})
}

func FuzzFormatDevelopment(fuzz *testing.F) {
	fuzz.Add("hello", "Auth", "id", "42", uint8(0))
	fuzz.Add("\n\r\t", "", "k", "v", uint8(1))
	fuzz.Add(strings.Repeat("😊", 64), "Ctx", "emoji", "🔥", uint8(3))

	fuzz.Fuzz(func(test *testing.T, message, contextName, key, value string, themeIndex uint8) {
		if !utf8.ValidString(message) || !utf8.ValidString(contextName) ||
			!utf8.ValidString(key) || !utf8.ValidString(value) {
			test.Skip("non-utf8 input")
		}
		themes := []Theme{ThemeDefault, ThemeMinimal, ThemeCompact, ThemeClassic}
		theme := themes[int(themeIndex)%len(themes)]
		entry := Entry{
			Time:    time.Date(2026, 7, 31, 8, 54, 23, 0, time.UTC),
			Level:   WarnLevel,
			Message: message,
			Service: "fuzz",
			PID:     99,
			Context: contextName,
			Caller:  "file.go:1",
			Fields: []Field{
				String(sanitizeFuzzKey(key), value),
				Sensitive("token", value),
				Int("n", 7),
			},
		}
		line := formatDevelopment(entry, theme, developmentStyle{
			color:         false,
			showTimestamp: true,
			showPID:       true,
		})
		if !strings.HasSuffix(line, "\n") {
			test.Fatalf("missing trailing newline: %q", line)
		}
		if strings.Contains(line, "\033[") {
			test.Fatalf("unexpected ANSI when color disabled: %q", line)
		}
		assertSensitiveNotLeaked(test, line, value)
	})
}

func assertSensitiveNotLeaked(test *testing.T, line, secret string) {
	test.Helper()
	if secret == "" || secret == RedactedValue {
		return
	}
	for _, part := range strings.Split(line, "\n") {
		if !strings.Contains(part, "token:") {
			continue
		}
		if strings.Contains(part, secret) {
			test.Fatalf("sensitive value leaked: %q", line)
		}
	}
}

func FuzzFieldFormatValue(fuzz *testing.F) {
	fuzz.Add("key", "value", int64(1), uint64(2), float64(3.5), true)
	fuzz.Add("", "", int64(0), uint64(0), float64(0), false)
	fuzz.Add("k", "\x00\n\"", int64(-99), uint64(1<<63), float64(1e308), true)

	fuzz.Fuzz(func(test *testing.T, key, stringValue string, integer int64, unsigned uint64, floatValue float64, flag bool) {
		if !utf8.ValidString(key) || !utf8.ValidString(stringValue) {
			test.Skip("non-utf8 input")
		}
		fields := []Field{
			String(key, stringValue),
			Sensitive(key, stringValue),
			Int(key, int(integer)),
			Int64(key, integer),
			Uint64(key, unsigned),
			Float64(key, floatValue),
			Bool(key, flag),
			Duration(key, time.Duration(integer)),
			Time(key, time.Unix(integer, 0).UTC()),
			Err(errors.New(stringValue)),
			Caller(),
			Any(key, stringValue),
			Any(key, map[string]any{"n": integer}),
		}
		for _, field := range fields {
			rendered := field.FormatValue()
			if field.Kind == FieldKindSensitive && rendered != RedactedValue {
				test.Fatalf("FormatValue leaked sensitive: %q", rendered)
			}
			_ = rendered
		}
	})
}

func FuzzLoggerHandlers(fuzz *testing.F) {
	fuzz.Add("hello", "role", "admin")
	fuzz.Add("", "user.level", "x")
	fuzz.Add("line\nbreak", "message", "collide")

	fuzz.Fuzz(func(test *testing.T, message, key, value string) {
		if !utf8.ValidString(message) || !utf8.ValidString(key) || !utf8.ValidString(value) {
			test.Skip("non-utf8 input")
		}
		logger := New(
			WithService("fuzz"),
			WithLevel(DebugLevel),
			WithHandler(NewDevelopmentHandler(io.Discard).SetColor(false)),
			WithHandler(NewJSONHandler(io.Discard)),
			WithExitFunc(func(int) {}),
		)
		logger.Info(message, String(sanitizeFuzzKey(key), value), Sensitive("secret", value))
		logger.Context("Ctx").With(Int("n", 1)).Warn(message)
	})
}

func sanitizeFuzzKey(key string) string {
	key = strings.TrimSpace(key)
	if key == "" {
		return "field"
	}
	return key
}
