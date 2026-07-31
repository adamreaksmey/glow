package glowtest_test

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/adamreaksmey/glow"
	"github.com/adamreaksmey/glow/glowtest"
)

func TestNewLoggerCapturesStructuredEntries(t *testing.T) {
	logger, capture := glowtest.NewLogger()
	logger.Context("AuthService").Info(
		"User logged in",
		glow.Int("userId", 42),
		glow.String("role", "admin"),
	)

	capture.AssertLen(t, 1)
	capture.AssertContains(t, "User logged in")
	capture.AssertMessage(t, "User logged in")
	capture.AssertLevel(t, glow.InfoLevel)
	capture.AssertContext(t, "AuthService")
	capture.AssertFieldEquals(t, "userId", 42)
	capture.AssertFieldEquals(t, "role", "admin")
	capture.AssertFieldMissing(t, "missing")
}

func TestCaptureResetClearsEntries(t *testing.T) {
	logger, capture := glowtest.NewLogger()
	logger.Info("first")
	capture.AssertLen(t, 1)

	capture.Reset()
	capture.AssertEmpty(t)
	capture.AssertLen(t, 0)

	logger.Info("second")
	capture.AssertMessage(t, "second")
	capture.AssertLen(t, 1)
}

func TestFilterByLevelAndContext(t *testing.T) {
	logger, capture := glowtest.NewLogger()
	logger.Debug("debug noise")
	logger.Context("payments").Info("charge ok")
	logger.Context("auth").Warn("retry")
	logger.Error("boom")

	infoEntries := capture.FilterLevel(glow.InfoLevel)
	if len(infoEntries) != 1 || infoEntries[0].Message != "charge ok" {
		t.Fatalf("FilterLevel(Info): %#v", infoEntries)
	}

	authEntries := capture.FilterContext("auth")
	if len(authEntries) != 1 || authEntries[0].Level != glow.WarnLevel {
		t.Fatalf("FilterContext(auth): %#v", authEntries)
	}

	warnOrHigher := capture.Filter(func(entry glow.Entry) bool {
		return entry.Level >= glow.WarnLevel
	})
	if len(warnOrHigher) != 2 {
		t.Fatalf("custom filter: got %d want 2", len(warnOrHigher))
	}
}

func TestEntriesAreDefensiveCopies(t *testing.T) {
	logger, capture := glowtest.NewLogger()
	logger.Info("immutable", glow.String("key", "value"))

	entries := capture.Entries()
	entries[0].Message = "mutated"
	entries[0].Fields[0].String = "mutated"

	last, ok := capture.Last()
	if !ok {
		t.Fatal("expected last entry")
	}
	if last.Message != "immutable" {
		t.Fatalf("Entries mutation leaked: %q", last.Message)
	}
	if last.Fields[0].String != "value" {
		t.Fatalf("field mutation leaked: %q", last.Fields[0].String)
	}
}

func TestConcurrentCapture(t *testing.T) {
	const goroutines = 32
	const perGoroutine = 50

	logger, capture := glowtest.NewLogger()
	var waitGroup sync.WaitGroup
	waitGroup.Add(goroutines)
	for index := 0; index < goroutines; index++ {
		go func(worker int) {
			defer waitGroup.Done()
			for step := 0; step < perGoroutine; step++ {
				logger.Info("concurrent", glow.Int("worker", worker), glow.Int("step", step))
			}
		}(index)
	}
	waitGroup.Wait()

	want := goroutines * perGoroutine
	capture.AssertLen(t, want)
}

func TestSensitiveFieldsStayRedactedInCapture(t *testing.T) {
	logger, capture := glowtest.NewLogger()
	logger.Info("secret path", glow.Sensitive("apiKey", "super-secret"))

	capture.AssertFieldEquals(t, "apiKey", glow.RedactedValue)

	recorder := &fatalRecorder{}
	capture.AssertContains(recorder, "missing message that fails")
	if !recorder.failed {
		t.Fatal("expected assertion failure")
	}
	if strings.Contains(recorder.message, "super-secret") {
		t.Fatalf("failure output leaked secret: %s", recorder.message)
	}
	if !strings.Contains(recorder.message, glow.RedactedValue) {
		t.Fatalf("failure output should show redacted field: %s", recorder.message)
	}
}

func TestFieldValueComparisons(t *testing.T) {
	stamp := time.Date(2026, 7, 31, 12, 0, 0, 0, time.UTC)
	logger, capture := glowtest.NewLogger()
	logger.Info(
		"typed",
		glow.Int64("int64", 99),
		glow.Uint64("uint64", 7),
		glow.Float64("ratio", 1.5),
		glow.Bool("ok", true),
		glow.Duration("wait", 2*time.Second),
		glow.Time("at", stamp),
		glow.Err(errors.New("boom")),
		glow.Any("tag", "x"),
	)

	capture.AssertFieldEquals(t, "int64", int64(99))
	capture.AssertFieldEquals(t, "uint64", uint64(7))
	capture.AssertFieldEquals(t, "ratio", 1.5)
	capture.AssertFieldEquals(t, "ok", true)
	capture.AssertFieldEquals(t, "wait", 2*time.Second)
	capture.AssertFieldEquals(t, "at", stamp)
	capture.AssertFieldEquals(t, "error", "boom")
	capture.AssertFieldEquals(t, "tag", "x")
}

func TestAssertionFailuresAreHelpful(t *testing.T) {
	logger, capture := glowtest.NewLogger()
	logger.Context("billing").Warn("retry later", glow.Int("attempt", 3))

	cases := []struct {
		name    string
		run     func(glowtest.TestingT)
		wantMsg string
	}{
		{
			name: "contains",
			run: func(testTB glowtest.TestingT) {
				capture.AssertContains(testTB, "never logged")
			},
			wantMsg: `no message contains "never logged"`,
		},
		{
			name: "level",
			run: func(testTB glowtest.TestingT) {
				capture.AssertLevel(testTB, glow.ErrorLevel)
			},
			wantMsg: "no entry at level error",
		},
		{
			name: "context",
			run: func(testTB glowtest.TestingT) {
				capture.AssertContext(testTB, "auth")
			},
			wantMsg: `no entry with context "auth"`,
		},
		{
			name: "field",
			run: func(testTB glowtest.TestingT) {
				capture.AssertFieldEquals(testTB, "attempt", 99)
			},
			wantMsg: `no entry with field "attempt" equal to 99`,
		},
		{
			name: "not contains",
			run: func(testTB glowtest.TestingT) {
				capture.AssertNotContains(testTB, "retry")
			},
			wantMsg: `unexpectedly contains "retry"`,
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			recorder := &fatalRecorder{}
			testCase.run(recorder)
			if !recorder.failed {
				t.Fatal("expected Fatalf")
			}
			if !strings.Contains(recorder.message, testCase.wantMsg) {
				t.Fatalf("message %q should contain %q", recorder.message, testCase.wantMsg)
			}
			if !strings.Contains(recorder.message, "billing") {
				t.Fatalf("failure should dump captured context: %s", recorder.message)
			}
			if !strings.Contains(recorder.message, "attempt=3") {
				t.Fatalf("failure should dump fields: %s", recorder.message)
			}
		})
	}
}

func TestNilCaptureIsSafe(t *testing.T) {
	var capture *glowtest.Capture
	if capture.Enabled(glow.InfoLevel) {
		t.Fatal("nil capture should not be enabled")
	}
	if err := capture.Handle(glow.Entry{Message: "x"}); err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if capture.Len() != 0 {
		t.Fatalf("Len: got %d", capture.Len())
	}
	if capture.Entries() != nil {
		t.Fatal("Entries should be nil")
	}
	if _, ok := capture.Last(); ok {
		t.Fatal("Last should be false")
	}
	capture.Reset()
	if capture.Filter(func(glow.Entry) bool { return true }) != nil {
		t.Fatal("Filter should be nil")
	}
}

func TestCaptureAsStandaloneHandler(t *testing.T) {
	capture := glowtest.NewCapture()
	logger := glow.New(
		glow.WithHandler(capture),
		glow.WithWriter(io.Discard),
		glow.WithLevel(glow.WarnLevel),
	)
	logger.Info("skipped")
	logger.Warn("kept")
	capture.AssertLen(t, 1)
	capture.AssertMessage(t, "kept")
	capture.AssertNotContains(t, "skipped")
}

type fatalRecorder struct {
	failed  bool
	message string
}

func (recorder *fatalRecorder) Helper() {}

func (recorder *fatalRecorder) Fatalf(format string, args ...any) {
	recorder.failed = true
	recorder.message = fmt.Sprintf(format, args...)
}
