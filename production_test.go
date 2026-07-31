package glow

import (
	"bytes"
	"errors"
	"io"
	"sync"
	"sync/atomic"
	"testing"
)

func TestSamplingRateOneKeepsEntries(t *testing.T) {
	t.Parallel()

	var capture countingHandler
	logger := New(
		WithLevel(DebugLevel),
		WithSampling(DebugLevel, 1),
		WithHandler(&capture),
		WithWriter(io.Discard),
	)
	logger.Debug("kept")
	if capture.calls.Load() != 1 {
		t.Fatalf("rate 1.0 must keep entries, got %d", capture.calls.Load())
	}
}

func TestSamplingClampsOutOfRangeRates(t *testing.T) {
	t.Parallel()

	if got := clampSampleRate(-0.5); got != 0 {
		t.Fatalf("clamp low: got %v", got)
	}
	if got := clampSampleRate(1.5); got != 1 {
		t.Fatalf("clamp high: got %v", got)
	}
	if !samplePass(1) {
		t.Fatal("samplePass(1) must always pass")
	}
	if samplePass(0) {
		t.Fatal("samplePass(0) must always fail")
	}
}

func TestSamplingRunsAfterFilter(t *testing.T) {
	t.Parallel()

	var filterCalls atomic.Int32
	var capture countingHandler
	logger := New(
		WithLevel(DebugLevel),
		WithFilter(func(Entry) bool {
			filterCalls.Add(1)
			return true
		}),
		WithSampling(DebugLevel, 0),
		WithHandler(&capture),
		WithWriter(io.Discard),
	)
	logger.Debug("filtered then sampled")

	if filterCalls.Load() != 1 {
		t.Fatalf("filter must run before sampling, calls=%d", filterCalls.Load())
	}
	if capture.calls.Load() != 0 {
		t.Fatal("sampling rate 0 must drop after filter")
	}
}

func TestNilFilterClearsFiltering(t *testing.T) {
	t.Parallel()

	var capture countingHandler
	logger := New(
		WithFilter(func(Entry) bool { return false }),
		WithFilter(nil),
		WithHandler(&capture),
		WithWriter(io.Discard),
	)
	logger.Info("allowed")
	if capture.calls.Load() != 1 {
		t.Fatal("nil WithFilter must clear a prior filter")
	}
}

func TestUnconfiguredSampleLevelAlwaysKept(t *testing.T) {
	t.Parallel()

	var capture countingHandler
	logger := New(
		WithLevel(DebugLevel),
		WithSampling(DebugLevel, 0),
		WithHandler(&capture),
		WithWriter(io.Discard),
	)
	logger.Info("unconfigured level")
	if capture.calls.Load() != 1 {
		t.Fatal("levels without sampling config must always be kept")
	}
}

func TestHandlerFanoutIsolatesSinkFailures(t *testing.T) {
	t.Parallel()

	var first countingHandler
	var second countingHandler
	logger := New(
		WithHandler(&failingHandler{err: errors.New("first sink broken")}),
		WithHandler(&first),
		WithHandler(&second),
		WithWriter(io.Discard),
	)
	logger.Info("fanout")

	if first.calls.Load() != 1 || second.calls.Load() != 1 {
		t.Fatalf("later handlers must still run, first=%d second=%d",
			first.calls.Load(), second.calls.Load())
	}
}

func TestFanoutHandlerReturnsFirstErrorAfterAll(t *testing.T) {
	t.Parallel()

	var surviving countingHandler
	handler := Fanout(
		&failingHandler{err: errors.New("boom")},
		&surviving,
		&failingHandler{err: errors.New("second")},
	)
	err := handler.Handle(Entry{Level: InfoLevel, Message: "x"})
	if err == nil || err.Error() != "boom" {
		t.Fatalf("expected first error, got %v", err)
	}
	if surviving.calls.Load() != 1 {
		t.Fatal("Fanout must continue after the first failure")
	}
}

func TestFanoutEnabledAnyNested(t *testing.T) {
	t.Parallel()

	handler := Fanout(
		NewJSONHandler(io.Discard).SetMinLevel(ErrorLevel),
		NewDevelopmentHandler(io.Discard).SetMinLevel(InfoLevel),
	)
	if !handler.Enabled(InfoLevel) {
		t.Fatal("Fanout should enable when any nested handler accepts the level")
	}
	if handler.Enabled(DebugLevel) {
		t.Fatal("Fanout should disable when no nested handler accepts the level")
	}
}

func TestMultiWriterIsolatesFailuresAndShortWrites(t *testing.T) {
	t.Parallel()

	var good bytes.Buffer
	writer := MultiWriter(
		&failingWriter{err: errors.New("disk full")},
		&good,
		&shortWriter{},
	)
	payload := []byte("hello\n")
	written, err := writer.Write(payload)
	if written != len(payload) {
		t.Fatalf("written: got %d want %d", written, len(payload))
	}
	if err == nil {
		t.Fatal("expected first sink error")
	}
	if err.Error() != "disk full" {
		t.Fatalf("expected first error preserved, got %v", err)
	}
	if good.String() != string(payload) {
		t.Fatalf("healthy sink missed write: %q", good.String())
	}
}

func TestMultiWriterNilAndSingle(t *testing.T) {
	t.Parallel()

	if MultiWriter() != io.Discard {
		t.Fatal("empty MultiWriter should discard")
	}
	var buffer bytes.Buffer
	single := MultiWriter(nil, &buffer)
	_, _ = single.Write([]byte("x"))
	if buffer.String() != "x" {
		t.Fatal("single non-nil writer should be returned directly")
	}
}

func TestLoggerFanoutWithDevAndJSONWriters(t *testing.T) {
	t.Parallel()

	var development bytes.Buffer
	var jsonOut bytes.Buffer
	logger := New(
		WithService("api"),
		WithColor(false),
		WithTheme(ThemeClassic),
		WithHandler(NewDevelopmentHandler(&development).SetTheme(ThemeClassic).SetColor(false)),
		WithHandler(NewJSONHandler(&jsonOut)),
	)
	logger.Info("dual")

	if !bytes.Contains(development.Bytes(), []byte("INFO dual")) {
		t.Fatalf("development sink: %q", development.String())
	}
	if !bytes.Contains(jsonOut.Bytes(), []byte(`"message":"dual"`)) {
		t.Fatalf("json sink: %q", jsonOut.String())
	}
}

func TestHandlerMinLevelSkipsInFanout(t *testing.T) {
	t.Parallel()

	var debugCapture countingHandler
	var warnOnly countingHandler
	logger := New(
		WithLevel(DebugLevel),
		WithHandler(&debugCapture),
		WithHandler(&levelGatedHandler{min: WarnLevel, inner: &warnOnly}),
		WithWriter(io.Discard),
	)
	logger.Info("info")
	logger.Warn("warn")

	if debugCapture.calls.Load() != 2 {
		t.Fatalf("ungated handler calls: got %d", debugCapture.calls.Load())
	}
	if warnOnly.calls.Load() != 1 {
		t.Fatalf("gated handler calls: got %d want 1", warnOnly.calls.Load())
	}
}

func TestConcurrentFilterAndSamplingRace(t *testing.T) {
	t.Parallel()

	var capture countingHandler
	logger := New(
		WithLevel(DebugLevel),
		WithFilter(func(entry Entry) bool { return entry.Message != "drop" }),
		WithSampling(DebugLevel, 1),
		WithHandler(&capture),
		WithWriter(io.Discard),
	)

	const goroutines, perGoroutine = 32, 40
	runConcurrentLogs(t, goroutines, func(worker int) {
		for call := 0; call < perGoroutine; call++ {
			logger.Debug("keep", Int("worker", worker), Int("n", call))
			logger.Debug("drop")
		}
	})

	want := int64(goroutines * perGoroutine)
	if capture.calls.Load() != want {
		t.Fatalf("concurrent filter/sample: got %d want %d", capture.calls.Load(), want)
	}
}

func runConcurrentLogs(t *testing.T, goroutines int, work func(worker int)) {
	t.Helper()
	var waitGroup sync.WaitGroup
	waitGroup.Add(goroutines)
	for index := 0; index < goroutines; index++ {
		go func(worker int) {
			defer waitGroup.Done()
			work(worker)
		}(index)
	}
	waitGroup.Wait()
}

type failingHandler struct {
	err error
}

func (handler *failingHandler) Enabled(Level) bool { return true }

func (handler *failingHandler) Handle(Entry) error { return handler.err }

type failingWriter struct {
	err error
}

func (writer *failingWriter) Write([]byte) (int, error) {
	return 0, writer.err
}

type shortWriter struct{}

func (writer *shortWriter) Write(payload []byte) (int, error) {
	if len(payload) == 0 {
		return 0, nil
	}
	return len(payload) - 1, nil
}

type levelGatedHandler struct {
	min   Level
	inner *countingHandler
}

func (handler *levelGatedHandler) Enabled(level Level) bool {
	return handler.min.Enabled(level)
}

func (handler *levelGatedHandler) Handle(entry Entry) error {
	return handler.inner.Handle(entry)
}
