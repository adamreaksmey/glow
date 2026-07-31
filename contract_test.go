package glow

import (
	"bytes"
	"errors"
	"io"
	"sync"
	"sync/atomic"
	"testing"
)

func TestLevelOrdering(t *testing.T) {
	t.Parallel()

	if !InfoLevel.Enabled(WarnLevel) {
		t.Fatal("warn should be enabled when minimum is info")
	}
	if InfoLevel.Enabled(DebugLevel) {
		t.Fatal("debug should be disabled when minimum is info")
	}
	if DebugLevel.String() != "debug" || PanicLevel.String() != "panic" {
		t.Fatal("unexpected level names")
	}
}

func TestErrNilIsOmitted(t *testing.T) {
	t.Parallel()

	field := Err(nil)
	if field.IsValid() {
		t.Fatal("nil error must produce an invalid field")
	}
	merged := MergeFields(nil, []Field{field, String("ok", "yes")})
	if len(merged) != 1 || merged[0].Key != "ok" {
		t.Fatalf("nil error must be omitted from merge, got %#v", merged)
	}
}

func TestDuplicateKeysLastWinsPreserveOrder(t *testing.T) {
	t.Parallel()

	merged := MergeFields(
		[]Field{String("a", "1"), String("b", "2")},
		[]Field{String("a", "3"), String("c", "4")},
	)
	assertFieldKeys(t, merged, "a", "b", "c")
	if merged[0].String != "3" {
		t.Fatalf("duplicate key a should keep last value, got %q", merged[0].String)
	}
}

func TestReservedKeysArePrefixed(t *testing.T) {
	t.Parallel()

	merged := MergeFields(nil, []Field{
		String(ReservedKeyLevel, "custom"),
		String("role", "admin"),
	})
	assertFieldKeys(t, merged, ReservedKeyPrefix+ReservedKeyLevel, "role")
}

func TestContextEmptyClearsLabel(t *testing.T) {
	t.Parallel()

	logger := New(WithWriter(io.Discard)).Context("Auth").Context("   ")
	if logger.context != "" {
		t.Fatalf("whitespace context should clear label, got %q", logger.context)
	}
}

func TestWithDoesNotMutateParent(t *testing.T) {
	t.Parallel()

	parent := New(WithWriter(io.Discard))
	child := parent.With(String("requestID", "abc"))
	if len(parent.fields) != 0 {
		t.Fatal("parent fields must remain empty after With")
	}
	if len(child.fields) != 1 {
		t.Fatal("child should inherit the new field")
	}
}

func TestCloneIndependentFields(t *testing.T) {
	t.Parallel()

	parent := New(WithWriter(io.Discard)).With(String("a", "1"))
	clone := parent.Clone()
	clone.fields[0] = String("a", "mutated")
	if parent.fields[0].String != "1" {
		t.Fatal("clone must not share field storage with parent")
	}
}

func TestEmptyMessageUsesErrorText(t *testing.T) {
	t.Parallel()

	var capture captureHandler
	logger := New(WithLevel(DebugLevel), WithHandler(&capture), WithWriter(io.Discard))
	logger.Error("", Err(errors.New("connection refused")))
	if capture.last.Message != "connection refused" {
		t.Fatalf("empty message should use error text, got %q", capture.last.Message)
	}
}

func TestFatalUsesExitFunc(t *testing.T) {
	t.Parallel()

	var code atomic.Int32
	code.Store(-1)
	logger := New(
		WithWriter(io.Discard),
		WithExitFunc(func(exitCode int) {
			code.Store(int32(exitCode))
		}),
	)
	logger.Fatal("boom")
	if code.Load() != fatalExitCode {
		t.Fatalf("Fatal should call exit with %d, got %d", fatalExitCode, code.Load())
	}
}

func TestPanicLogsThenPanics(t *testing.T) {
	t.Parallel()

	var capture captureHandler
	logger := New(WithHandler(&capture), WithWriter(io.Discard))
	defer func() {
		recovered := recover()
		if recovered != "invariant violated" {
			t.Fatalf("Panic should panic with message, got %#v", recovered)
		}
		if capture.last.Message != "invariant violated" {
			t.Fatal("Panic must log before panicking")
		}
	}()
	logger.Panic("invariant violated")
}

func TestDisabledLevelDoesNotWrite(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer
	logger := New(WithLevel(ErrorLevel), WithWriter(&buffer))
	logger.Info("should not appear")
	if buffer.Len() != 0 {
		t.Fatalf("disabled level wrote %q", buffer.String())
	}
}

func TestConcurrentLoggingRace(t *testing.T) {
	t.Parallel()

	logger := New(WithWriter(io.Discard), WithLevel(DebugLevel))
	const goroutines = 32
	const perGoroutine = 64
	var waitGroup sync.WaitGroup
	waitGroup.Add(goroutines)
	for index := 0; index < goroutines; index++ {
		go func(id int) {
			defer waitGroup.Done()
			child := logger.With(Int("worker", id)).Context("Worker")
			for call := 0; call < perGoroutine; call++ {
				child.Info("tick", Int("n", call))
			}
		}(index)
	}
	waitGroup.Wait()
}

func TestFoundationWritePath(t *testing.T) {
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
		t.Fatalf("unexpected development output %q", buffer.String())
	}
}

type captureHandler struct {
	mu   sync.Mutex
	last Entry
}

func (handler *captureHandler) Enabled(Level) bool { return true }

func (handler *captureHandler) Handle(entry Entry) error {
	handler.mu.Lock()
	defer handler.mu.Unlock()
	handler.last = entry.Clone()
	return nil
}

func assertFieldKeys(t *testing.T, fields []Field, want ...string) {
	t.Helper()
	if len(fields) != len(want) {
		t.Fatalf("field count: got %d want %d (%v)", len(fields), len(want), fields)
	}
	for index, key := range want {
		if fields[index].Key != key {
			t.Fatalf("field[%d] key: got %q want %q", index, fields[index].Key, key)
		}
	}
}
