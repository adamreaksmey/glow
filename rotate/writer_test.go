package rotate_test

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/adamreaksmey/glow"
	"github.com/adamreaksmey/glow/rotate"
)

func TestOpenEmptyPathDisablesWriting(t *testing.T) {
	t.Parallel()

	writer, err := rotate.Open("")
	if err != nil {
		t.Fatalf("empty path should disable, not error: %v", err)
	}
	defer writer.Close()

	if writer.Enabled() {
		t.Fatal("empty path must disable the writer")
	}
	written, err := writer.Write([]byte("discarded\n"))
	if err != nil || written != len("discarded\n") {
		t.Fatalf("disabled write: written=%d err=%v", written, err)
	}
	if err := writer.Sync(); err != nil {
		t.Fatalf("disabled sync: %v", err)
	}
}

func TestWithEnabledFalseSkipsFile(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "app.log")
	writer, err := rotate.Open(path, rotate.WithEnabled(false))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer writer.Close()

	if writer.Enabled() {
		t.Fatal("WithEnabled(false) must disable the writer")
	}
	if _, err := writer.Write([]byte("no file\n")); err != nil {
		t.Fatalf("write: %v", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("disabled writer must not create a dump file")
	}
}

func TestRotateBySizeAndRetention(t *testing.T) {
	t.Parallel()

	directory := t.TempDir()
	path := filepath.Join(directory, "app.log")
	writer, err := rotate.Open(path, rotate.WithMaxBytes(32), rotate.WithMaxBackups(2))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer writer.Close()

	writeExact(t, writer, strings.Repeat("a", 20)+"\n")
	writeExact(t, writer, strings.Repeat("b", 20)+"\n")
	writeExact(t, writer, strings.Repeat("c", 20)+"\n")
	writeExact(t, writer, strings.Repeat("d", 20)+"\n")

	assertFileContains(t, path, "d")
	assertFileExists(t, path+".1")
	assertFileExists(t, path+".2")
	if _, err := os.Stat(path + ".3"); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("backup .3 must be pruned when MaxBackups is 2")
	}
}

func TestMaxBackupsZeroRemovesPreviousFile(t *testing.T) {
	t.Parallel()

	directory := t.TempDir()
	path := filepath.Join(directory, "app.log")
	writer, err := rotate.Open(path, rotate.WithMaxBytes(16), rotate.WithMaxBackups(0))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer writer.Close()

	writeExact(t, writer, strings.Repeat("x", 12)+"\n")
	writeExact(t, writer, strings.Repeat("y", 12)+"\n")

	assertFileContains(t, path, "y")
	if _, err := os.Stat(path + ".1"); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("MaxBackups=0 must not retain numbered backups")
	}
}

func TestWriteAfterCloseFails(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "app.log")
	writer, err := rotate.Open(path, rotate.WithMaxBytes(1024))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	if _, err := writer.Write([]byte("nope")); err == nil {
		t.Fatal("write after close must fail")
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("second close must be idempotent: %v", err)
	}
}

func TestOpenFailsWhenParentIsFile(t *testing.T) {
	t.Parallel()

	directory := t.TempDir()
	blocker := filepath.Join(directory, "not-a-dir")
	if err := os.WriteFile(blocker, []byte("x"), 0o644); err != nil {
		t.Fatalf("seed blocker: %v", err)
	}
	_, err := rotate.Open(filepath.Join(blocker, "app.log"))
	if err == nil {
		t.Fatal("expected open failure when parent path is a file")
	}
}

func TestWriteFailsOnPermissionDenied(t *testing.T) {
	t.Parallel()

	directory := t.TempDir()
	path := filepath.Join(directory, "app.log")
	if err := os.WriteFile(path, []byte("seed\n"), 0o644); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if err := os.Chmod(path, 0o444); err != nil {
		t.Fatalf("chmod: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(path, 0o644) })

	writer, err := rotate.Open(path, rotate.WithMaxBytes(1024))
	if err != nil {
		// Some platforms reject opening a read-only file for append.
		if !strings.Contains(err.Error(), "open") {
			t.Fatalf("unexpected open error: %v", err)
		}
		return
	}
	defer writer.Close()

	_, writeErr := writer.Write([]byte("denied\n"))
	if writeErr == nil {
		t.Fatal("expected write failure on read-only file")
	}
}

func TestConcurrentWritesStayConsistent(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "app.log")
	const maxBackups = 64
	writer, err := rotate.Open(path, rotate.WithMaxBytes(256), rotate.WithMaxBackups(maxBackups))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer writer.Close()

	const goroutines, perGoroutine = 16, 32
	failures := writeConcurrentLines(writer, goroutines, perGoroutine)
	if failures != 0 {
		t.Fatalf("concurrent write failures: %d", failures)
	}

	total := countLinesWithBackups(t, path, maxBackups)
	want := goroutines * perGoroutine
	if total != want {
		t.Fatalf("lines across rotations: got %d want %d", total, want)
	}
}

func writeConcurrentLines(writer *rotate.Writer, goroutines, perGoroutine int) int64 {
	var writeFailures atomic.Int64
	var waitGroup sync.WaitGroup
	waitGroup.Add(goroutines)
	for index := 0; index < goroutines; index++ {
		go func() {
			defer waitGroup.Done()
			for call := 0; call < perGoroutine; call++ {
				if _, writeErr := writer.Write([]byte("line\n")); writeErr != nil {
					writeFailures.Add(1)
					return
				}
			}
		}()
	}
	waitGroup.Wait()
	return writeFailures.Load()
}

func countLinesWithBackups(t *testing.T, path string, maxBackups int) int {
	t.Helper()
	total := countLogLines(t, path)
	for index := 1; index <= maxBackups; index++ {
		total += countLogLinesOptional(t, path+"."+strconv.Itoa(index))
	}
	return total
}

func TestGlowJSONHandlerUsesRotatingWriter(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "app.log")
	file, err := rotate.Open(path, rotate.WithMaxBytes(10<<20), rotate.WithMaxBackups(1))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer file.Close()

	logger := glow.New(glow.WithHandler(glow.NewJSONHandler(file)), glow.WithService("api"))
	logger.Info("rotated destination", glow.Int("n", 1))

	contents, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if !strings.Contains(string(contents), `"message":"rotated destination"`) {
		t.Fatalf("missing json payload: %s", contents)
	}
}

func writeExact(t *testing.T, writer *rotate.Writer, payload string) {
	t.Helper()
	written, err := writer.Write([]byte(payload))
	if err != nil {
		t.Fatalf("write: %v", err)
	}
	if written != len(payload) {
		t.Fatalf("short write: got %d want %d", written, len(payload))
	}
}

func assertFileContains(t *testing.T, path, needle string) {
	t.Helper()
	contents, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if !strings.Contains(string(contents), needle) {
		t.Fatalf("%s missing %q: %q", path, needle, contents)
	}
}

func assertFileExists(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("expected %s to exist: %v", path, err)
	}
}

func countLogLines(t *testing.T, path string) int {
	t.Helper()
	contents, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return strings.Count(string(contents), "\n")
}

func countLogLinesOptional(t *testing.T, path string) int {
	t.Helper()
	contents, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return 0
	}
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return strings.Count(string(contents), "\n")
}
