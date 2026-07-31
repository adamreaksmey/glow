package glow

import (
	"bytes"
	"io"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestEntryMetadataServicePIDTimestamp(t *testing.T) {
	t.Parallel()

	var capture captureHandler
	before := time.Now()
	logger := New(
		WithService("payments"),
		WithHandler(&capture),
		WithWriter(io.Discard),
	)
	logger.Info("started")
	after := time.Now()

	if capture.last.Service != "payments" {
		t.Fatalf("service: got %q want payments", capture.last.Service)
	}
	if capture.last.PID != os.Getpid() {
		t.Fatalf("pid: got %d want %d", capture.last.PID, os.Getpid())
	}
	if capture.last.Time.Before(before) || capture.last.Time.After(after) {
		t.Fatalf("timestamp %v outside [%v, %v]", capture.last.Time, before, after)
	}
}

func TestDefaultServiceNameFromExecutable(t *testing.T) {
	t.Parallel()

	var capture captureHandler
	logger := New(WithHandler(&capture), WithWriter(io.Discard))
	logger.Info("hello")
	if capture.last.Service == "" {
		t.Fatal("default service name must not be empty")
	}
	if capture.last.Service != defaultServiceName() {
		t.Fatalf("service: got %q want %q", capture.last.Service, defaultServiceName())
	}
}

func TestEmptyServiceOptionFallsBackToExecutable(t *testing.T) {
	t.Parallel()

	var capture captureHandler
	logger := New(WithService(""), WithHandler(&capture), WithWriter(io.Discard))
	logger.Info("hello")
	if capture.last.Service != defaultServiceName() {
		t.Fatalf("empty WithService should fall back, got %q", capture.last.Service)
	}
}

func TestFieldInheritancePreservesOrder(t *testing.T) {
	t.Parallel()

	var capture captureHandler
	logger := New(WithHandler(&capture), WithWriter(io.Discard)).
		With(String("a", "1"), String("b", "2")).
		With(String("c", "3"))
	logger.Info("msg", String("b", "override"), String("d", "4"))

	assertFieldKeys(t, capture.last.Fields, "a", "b", "c", "d")
	assertFieldString(t, capture.last.Fields[0], "a", "1")
	assertFieldString(t, capture.last.Fields[1], "b", "override")
	assertFieldString(t, capture.last.Fields[2], "c", "3")
	assertFieldString(t, capture.last.Fields[3], "d", "4")
}

func TestContextPreservesInheritedFields(t *testing.T) {
	t.Parallel()

	var capture captureHandler
	logger := New(WithHandler(&capture), WithWriter(io.Discard)).
		With(String("requestID", "abc")).
		Context("AuthService")
	logger.Info("ok")

	if capture.last.Context != "AuthService" {
		t.Fatalf("context: got %q", capture.last.Context)
	}
	assertFieldKeys(t, capture.last.Fields, "requestID")
}

func TestContextReplacesRatherThanNests(t *testing.T) {
	t.Parallel()

	parent := New(WithWriter(io.Discard)).Context("Auth")
	child := parent.Context("Database")
	if parent.context != "Auth" {
		t.Fatal("parent context must remain Auth")
	}
	if child.context != "Database" {
		t.Fatalf("child context: got %q want Database", child.context)
	}
}

func TestOptionPrecedenceLastWins(t *testing.T) {
	t.Parallel()

	var capture captureHandler
	logger := New(
		WithLevel(DebugLevel),
		WithLevel(ErrorLevel),
		WithService("first"),
		WithService("second"),
		WithHandler(&capture),
		WithWriter(io.Discard),
	)

	logger.Info("skipped")
	if capture.last.Message == "skipped" {
		t.Fatal("Info must be disabled when last WithLevel is Error")
	}

	logger.Error("kept")
	if capture.last.Message != "kept" {
		t.Fatalf("Error should log, got %q", capture.last.Message)
	}
	if capture.last.Service != "second" {
		t.Fatalf("service precedence: got %q want second", capture.last.Service)
	}
}

func TestWithWriterConfiguration(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer
	logger := New(
		WithWriter(&buffer),
		WithService("api"),
		WithTheme(ThemeClassic),
		WithColor(false),
	)
	logger.Warn("Redis disconnected")
	got := buffer.String()
	if got != "WARN Redis disconnected\n" {
		t.Fatalf("writer output: got %q", got)
	}
}

func TestWithWriterNilKeepsDefault(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer
	logger := New(WithWriter(&buffer), WithWriter(nil))
	logger.Info("still buffered")
	if buffer.Len() == 0 {
		t.Fatal("nil WithWriter must not clear a prior writer")
	}
}

func TestDisabledLevelsSkipHandler(t *testing.T) {
	t.Parallel()

	var capture countingHandler
	logger := New(WithLevel(WarnLevel), WithHandler(&capture), WithWriter(io.Discard))
	logger.Debug("no")
	logger.Info("no")
	logger.Warn("yes")
	logger.Error("yes")

	if capture.calls.Load() != 2 {
		t.Fatalf("handler calls: got %d want 2", capture.calls.Load())
	}
}

func TestAllLevelMethodsSetEntryLevel(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		level Level
		log   func(*Logger, string, ...Field)
	}{
		{"debug", DebugLevel, (*Logger).Debug},
		{"info", InfoLevel, (*Logger).Info},
		{"warn", WarnLevel, (*Logger).Warn},
		{"error", ErrorLevel, (*Logger).Error},
	}

	for _, testCase := range cases {
		testCase := testCase
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			var capture captureHandler
			logger := New(WithLevel(DebugLevel), WithHandler(&capture), WithWriter(io.Discard))
			testCase.log(logger, "msg")
			if capture.last.Level != testCase.level {
				t.Fatalf("level: got %v want %v", capture.last.Level, testCase.level)
			}
		})
	}
}

func TestFilterRunsAfterLevelGate(t *testing.T) {
	t.Parallel()

	var filterCalls atomic.Int32
	var capture captureHandler
	logger := New(
		WithLevel(WarnLevel),
		WithFilter(func(entry Entry) bool {
			filterCalls.Add(1)
			return entry.Message != "drop"
		}),
		WithHandler(&capture),
		WithWriter(io.Discard),
	)

	logger.Info("below level")
	logger.Warn("drop")
	logger.Error("keep")

	if filterCalls.Load() != 2 {
		t.Fatalf("filter should skip disabled levels, calls=%d", filterCalls.Load())
	}
	if capture.last.Message != "keep" {
		t.Fatalf("filtered output: got %q", capture.last.Message)
	}
}

func TestSamplingRateZeroDropsLevel(t *testing.T) {
	t.Parallel()

	var capture countingHandler
	logger := New(
		WithLevel(DebugLevel),
		WithSampling(DebugLevel, 0),
		WithHandler(&capture),
		WithWriter(io.Discard),
	)
	logger.Debug("sampled out")
	logger.Info("kept")
	if capture.calls.Load() != 1 {
		t.Fatalf("sampling: got %d calls want 1", capture.calls.Load())
	}
}

func TestImmutabilityAcrossWithContextClone(t *testing.T) {
	t.Parallel()

	parent := New(WithWriter(io.Discard), WithService("api")).
		With(String("tenant", "acme")).
		Context("Root")

	child := parent.With(String("requestID", "r1")).Context("Auth")
	clone := parent.Clone()
	clone.fields[0] = String("tenant", "mutated")

	if parent.context != "Root" {
		t.Fatal("parent context mutated")
	}
	if len(parent.fields) != 1 || parent.fields[0].String != "acme" {
		t.Fatal("parent fields mutated")
	}
	if child.context != "Auth" || len(child.fields) != 2 {
		t.Fatal("child should carry replaced context and merged fields")
	}
	if clone.context != "Root" {
		t.Fatal("clone should keep parent context")
	}
}

func TestConcurrentDerivedLoggersRace(t *testing.T) {
	t.Parallel()

	var capture countingHandler
	root := New(WithLevel(DebugLevel), WithHandler(&capture), WithWriter(io.Discard))

	const goroutines = 48
	const perGoroutine = 40
	var waitGroup sync.WaitGroup
	waitGroup.Add(goroutines)
	for index := 0; index < goroutines; index++ {
		go func(worker int) {
			defer waitGroup.Done()
			logger := root.With(Int("worker", worker)).Context("Worker")
			for call := 0; call < perGoroutine; call++ {
				logger.Debug("tick", Int("n", call))
				logger.Info("tick", Int("n", call))
			}
		}(index)
	}
	waitGroup.Wait()

	want := int64(goroutines * perGoroutine * 2)
	if capture.calls.Load() != want {
		t.Fatalf("concurrent calls: got %d want %d", capture.calls.Load(), want)
	}
}

func TestConcurrentSharedWriterRace(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer
	logger := New(
		WithWriter(&buffer),
		WithLevel(DebugLevel),
		WithTheme(ThemeCompact),
		WithColor(false),
		WithService("api"),
	)

	const goroutines = 32
	const perGoroutine = 32
	var waitGroup sync.WaitGroup
	waitGroup.Add(goroutines)
	for index := 0; index < goroutines; index++ {
		go func(worker int) {
			defer waitGroup.Done()
			child := logger.Clone().With(Int("worker", worker))
			for call := 0; call < perGoroutine; call++ {
				child.Info("line")
			}
		}(index)
	}
	waitGroup.Wait()

	wantEntries := goroutines * perGoroutine
	// Compact header is one line; each inherited field adds a second line.
	gotEntries := bytes.Count(buffer.Bytes(), []byte("line\n"))
	if gotEntries != wantEntries {
		t.Fatalf("entries: got %d want %d", gotEntries, wantEntries)
	}
}

func TestTypedFieldsPreserveKindsWithoutReflection(t *testing.T) {
	t.Parallel()

	var capture captureHandler
	logger := New(WithHandler(&capture), WithWriter(io.Discard))
	logger.Info("typed", typedFieldFixtures()...)

	wantKinds := typedFieldKinds()
	if len(capture.last.Fields) != len(wantKinds) {
		t.Fatalf("field count: got %d", len(capture.last.Fields))
	}
	for index, kind := range wantKinds {
		if capture.last.Fields[index].Kind != kind {
			t.Fatalf("field[%d] kind: got %v want %v", index, capture.last.Fields[index].Kind, kind)
		}
	}
}

func typedFieldFixtures() []Field {
	return []Field{
		String("name", "glow"),
		Int("count", 3),
		Int64("big", 99),
		Uint64("usize", 7),
		Float64("ratio", 1.5),
		Bool("ok", true),
		Duration("latency", 5*time.Millisecond),
	}
}

func typedFieldKinds() []FieldKind {
	return []FieldKind{
		FieldKindString, FieldKindInt, FieldKindInt64, FieldKindUint64,
		FieldKindFloat64, FieldKindBool, FieldKindDuration,
	}
}

func TestEnabledReflectsLevelGateOnly(t *testing.T) {
	t.Parallel()

	logger := New(WithLevel(WarnLevel), WithWriter(io.Discard))
	if logger.Enabled(InfoLevel) {
		t.Fatal("Info should be disabled")
	}
	if !logger.Enabled(WarnLevel) || !logger.Enabled(ErrorLevel) {
		t.Fatal("Warn and above should be enabled")
	}
	if (*Logger)(nil).Enabled(InfoLevel) {
		t.Fatal("nil logger must report disabled")
	}
}

type countingHandler struct {
	mu    sync.Mutex
	calls atomic.Int64
	last  Entry
}

func (handler *countingHandler) Enabled(Level) bool { return true }

func (handler *countingHandler) Handle(entry Entry) error {
	handler.calls.Add(1)
	handler.mu.Lock()
	handler.last = entry.Clone()
	handler.mu.Unlock()
	return nil
}

func assertFieldString(t *testing.T, field Field, key, value string) {
	t.Helper()
	if field.Key != key || field.Kind != FieldKindString || field.String != value {
		t.Fatalf("field: got key=%q kind=%v value=%q want %q/%q", field.Key, field.Kind, field.String, key, value)
	}
}
