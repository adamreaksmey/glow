package glow_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"testing"
	"testing/slogtest"
	"time"

	"github.com/adamreaksmey/glow"
)

func TestSlogHandlerSlogtest(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer
	handler := glow.NewHandler(
		glow.WithService("slogtest"),
		glow.WithHandler(glow.NewJSONHandler(&buffer)),
	)

	err := slogtest.TestHandler(handler, func() []map[string]any {
		results, parseErr := parseSlogJSONLines(buffer.Bytes())
		if parseErr != nil {
			t.Fatal(parseErr)
		}
		return results
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestSlogHandlerSlogtestRun(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer
	var mutex sync.Mutex

	slogtest.Run(
		t,
		func(t *testing.T) slog.Handler {
			t.Helper()
			mutex.Lock()
			buffer.Reset()
			mutex.Unlock()
			return glow.NewHandler(
				glow.WithService("slogtest"),
				glow.WithHandler(glow.NewJSONHandler(&lockedWriter{mu: &mutex, buf: &buffer})),
			)
		},
		func(t *testing.T) map[string]any {
			t.Helper()
			mutex.Lock()
			defer mutex.Unlock()
			results, parseErr := parseSlogJSONLines(buffer.Bytes())
			if parseErr != nil {
				t.Fatal(parseErr)
			}
			if len(results) != 1 {
				t.Fatalf("got %d results, want 1", len(results))
			}
			return results[0]
		},
	)
}

func TestSlogHandlerNestedGroups(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer
	logger := slog.New(glow.NewHandler(
		glow.WithService("api"),
		glow.WithHandler(glow.NewJSONHandler(&buffer)),
	))

	logger.With("a", "b").
		WithGroup("G").
		With("c", "d").
		WithGroup("H").
		Info("msg", "e", "f")

	results, err := parseSlogJSONLines(buffer.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 {
		t.Fatalf("got %d lines, want 1", len(results))
	}

	record := results[0]
	if record["a"] != "b" {
		t.Fatalf("a: got %#v", record["a"])
	}
	groupG, ok := record["G"].(map[string]any)
	if !ok {
		t.Fatalf("G: got %#v", record["G"])
	}
	if groupG["c"] != "d" {
		t.Fatalf("G.c: got %#v", groupG["c"])
	}
	groupH, ok := groupG["H"].(map[string]any)
	if !ok {
		t.Fatalf("G.H: got %#v", groupG["H"])
	}
	if groupH["e"] != "f" {
		t.Fatalf("G.H.e: got %#v", groupH["e"])
	}
}

func TestSlogHandlerContextCancellationIgnored(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer
	handler := glow.NewHandler(
		glow.WithService("api"),
		glow.WithHandler(glow.NewJSONHandler(&buffer)),
	)
	logger := slog.New(handler)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	logger.InfoContext(ctx, "still logged", "ok", true)

	results, err := parseSlogJSONLines(buffer.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 {
		t.Fatalf("got %d lines, want 1", len(results))
	}
	if results[0]["msg"] != "still logged" {
		t.Fatalf("msg: got %#v", results[0]["msg"])
	}
}

func TestSlogHandlerLevelGating(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer
	handler := glow.NewHandler(
		glow.WithLevel(glow.WarnLevel),
		glow.WithService("api"),
		glow.WithHandler(glow.NewJSONHandler(&buffer)),
	)
	logger := slog.New(handler)

	logger.Info("skipped")
	logger.Warn("kept")
	logger.Error("also kept")

	results, err := parseSlogJSONLines(buffer.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 2 {
		t.Fatalf("got %d lines, want 2", len(results))
	}
	if results[0]["msg"] != "kept" || results[1]["msg"] != "also kept" {
		t.Fatalf("unexpected messages: %#v", results)
	}
}

func TestSlogHandlerEnabled(t *testing.T) {
	t.Parallel()

	handler := glow.NewHandler(glow.WithLevel(glow.InfoLevel))
	if handler.Enabled(context.Background(), slog.LevelDebug) {
		t.Fatal("debug should be disabled at info minimum")
	}
	if !handler.Enabled(context.Background(), slog.LevelInfo) {
		t.Fatal("info should be enabled")
	}
	if !handler.Enabled(context.Background(), slog.LevelError) {
		t.Fatal("error should be enabled")
	}
}

func TestSlogHandlerConcurrentDerivedHandlers(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer
	var mutex sync.Mutex
	base := glow.NewHandler(
		glow.WithService("api"),
		glow.WithHandler(glow.NewJSONHandler(&lockedWriter{mu: &mutex, buf: &buffer})),
	)

	const goroutines = 32
	const perGoroutine = 20
	var waitGroup sync.WaitGroup
	waitGroup.Add(goroutines)

	for index := 0; index < goroutines; index++ {
		go func(id int) {
			defer waitGroup.Done()
			derived := base.WithAttrs([]slog.Attr{slog.Int("worker", id)}).
				WithGroup("req").
				WithAttrs([]slog.Attr{slog.String("id", "x")})
			logger := slog.New(derived)
			for call := 0; call < perGoroutine; call++ {
				logger.Info("concurrent", "n", call)
			}
		}(index)
	}
	waitGroup.Wait()

	mutex.Lock()
	defer mutex.Unlock()
	results, err := parseSlogJSONLines(buffer.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	wantCount := goroutines * perGoroutine
	if len(results) != wantCount {
		t.Fatalf("got %d lines, want %d", len(results), wantCount)
	}
}

func TestSlogHandlerNativeValueConversion(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer
	logger := slog.New(glow.NewHandler(
		glow.WithService("api"),
		glow.WithHandler(glow.NewJSONHandler(&buffer)),
	))

	when := time.Date(2026, 7, 31, 12, 0, 0, 0, time.UTC)
	logger.Info("typed",
		slog.String("name", "glow"),
		slog.Int("count", 3),
		slog.Int64("big", 99),
		slog.Uint64("u", 7),
		slog.Float64("ratio", 1.5),
		slog.Bool("ok", true),
		slog.Duration("wait", time.Second),
		slog.Time("when", when),
	)

	results, err := parseSlogJSONLines(buffer.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	record := results[0]
	if record["name"] != "glow" {
		t.Fatalf("name: %#v", record["name"])
	}
	if record["count"] != float64(3) {
		t.Fatalf("count: %#v", record["count"])
	}
	if record["ok"] != true {
		t.Fatalf("ok: %#v", record["ok"])
	}
	if record["wait"] != time.Second.String() {
		t.Fatalf("wait: %#v", record["wait"])
	}
}

func TestSlogHandlerWithSource(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer
	logger := slog.New(glow.NewHandlerWithSource(
		glow.WithService("api"),
		glow.WithHandler(glow.NewJSONHandler(&buffer)),
	))
	logger.Info("with source")

	results, err := parseSlogJSONLines(buffer.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	source, ok := results[0]["source"].(map[string]any)
	if !ok {
		t.Fatalf("source: got %#v", results[0]["source"])
	}
	if source["file"] == nil || source["line"] == nil {
		t.Fatalf("incomplete source: %#v", source)
	}
}

func TestSlogHandlerFromLogger(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer
	glowLogger := glow.New(
		glow.WithService("api"),
		glow.WithHandler(glow.NewJSONHandler(&buffer)),
	).With(glow.String("serviceField", "inherited"))

	slog.New(glowLogger.SlogHandler()).Info("from logger", "extra", 1)

	results, err := parseSlogJSONLines(buffer.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if results[0]["serviceField"] != "inherited" {
		t.Fatalf("serviceField: %#v", results[0]["serviceField"])
	}
	if results[0]["extra"] != float64(1) {
		t.Fatalf("extra: %#v", results[0]["extra"])
	}
}

func TestJSONOmitsZeroTime(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer
	handler := glow.NewJSONHandler(&buffer)
	err := handler.Handle(glow.Entry{
		Level:   glow.InfoLevel,
		Message: "no time",
		Service: "api",
		PID:     1,
	})
	if err != nil {
		t.Fatal(err)
	}

	var decoded map[string]any
	if err := json.Unmarshal(buffer.Bytes(), &decoded); err != nil {
		t.Fatal(err)
	}
	if _, exists := decoded["timestamp"]; exists {
		t.Fatalf("zero time must omit timestamp: %s", buffer.String())
	}
	if decoded["message"] != "no time" {
		t.Fatalf("message: %#v", decoded["message"])
	}
}

// parseSlogJSONLines unmarshals Glow JSON lines into slogtest-compatible maps,
// remapping Glow metadata keys to slog's TimeKey / MessageKey.
func parseSlogJSONLines(payload []byte) ([]map[string]any, error) {
	var results []map[string]any
	for _, line := range bytes.Split(payload, []byte{'\n'}) {
		if len(line) == 0 {
			continue
		}
		var record map[string]any
		if err := json.Unmarshal(line, &record); err != nil {
			return nil, err
		}
		remapGlowKeysForSlog(record)
		results = append(results, record)
	}
	return results, nil
}

func remapGlowKeysForSlog(record map[string]any) {
	if timestamp, ok := record[glow.ReservedKeyTimestamp]; ok {
		record[slog.TimeKey] = timestamp
		delete(record, glow.ReservedKeyTimestamp)
	}
	if message, ok := record[glow.ReservedKeyMessage]; ok {
		record[slog.MessageKey] = message
		delete(record, glow.ReservedKeyMessage)
	}
}

type lockedWriter struct {
	mu  *sync.Mutex
	buf *bytes.Buffer
}

func (writer *lockedWriter) Write(payload []byte) (int, error) {
	writer.mu.Lock()
	defer writer.mu.Unlock()
	return writer.buf.Write(payload)
}
