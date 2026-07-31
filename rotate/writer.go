// Package rotate provides a size-based rotating file writer for Glow.
//
// Use it as an [io.Writer] destination for development or JSON handlers without
// pulling rotation into the core glow package:
//
//	file, err := rotate.Open("app.log", rotate.WithMaxBytes(10<<20), rotate.WithMaxBackups(3))
//	if err != nil {
//		return err
//	}
//	defer file.Close()
//
//	logger := glow.New(glow.WithHandler(glow.NewJSONHandler(file)))
//
// File logging is optional. An empty filename, or [WithEnabled](false), returns
// a no-op writer that discards bytes and never touches the filesystem — useful
// when some environments want dump files and others do not:
//
//	file, err := rotate.Open(os.Getenv("LOG_FILE")) // unset → no dump file
package rotate

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"sync"
)

const (
	defaultMaxBytes   = 100 * 1024 * 1024 // 100 MiB
	defaultMaxBackups = 5
	defaultFileMode   = 0o644
)

var errWriterClosed = errors.New("rotate: writer is closed")

// Option configures a [Writer].
type Option func(*Writer)

// WithMaxBytes sets the maximum size of the active log file in bytes before
// rotation. Values <= 0 restore the default (100 MiB).
func WithMaxBytes(maxBytes int64) Option {
	return func(writer *Writer) {
		if maxBytes <= 0 {
			writer.maxBytes = defaultMaxBytes
			return
		}
		writer.maxBytes = maxBytes
	}
}

// WithMaxBackups sets how many rotated files to retain (filename.1 .. N).
// Zero retains no backups (the previous file is removed on rotate).
// Negative values restore the default (5).
func WithMaxBackups(maxBackups int) Option {
	return func(writer *Writer) {
		if maxBackups < 0 {
			writer.maxBackups = defaultMaxBackups
			return
		}
		writer.maxBackups = maxBackups
	}
}

// WithFileMode sets the permission bits used when creating the log file.
// Zero restores the default (0o644).
func WithFileMode(mode os.FileMode) Option {
	return func(writer *Writer) {
		if mode == 0 {
			writer.fileMode = defaultFileMode
			return
		}
		writer.fileMode = mode
	}
}

// WithEnabled turns file writing on or off. When false, [Open] returns a
// no-op writer that discards all writes and never opens a file — even if a
// filename was provided. Defaults to true.
func WithEnabled(enabled bool) Option {
	return func(writer *Writer) {
		writer.enabled = enabled
	}
}

// Writer is an [io.WriteCloser] that rotates the destination file by size.
// Methods are safe for concurrent use. A disabled writer (empty path or
// [WithEnabled](false)) discards writes without touching disk.
type Writer struct {
	filename   string
	maxBytes   int64
	maxBackups int
	fileMode   os.FileMode
	enabled    bool

	mu     sync.Mutex
	file   *os.File
	size   int64
	closed bool
}

var (
	_ io.WriteCloser = (*Writer)(nil)
	_ io.Writer      = (*Writer)(nil)
)

// Open creates or appends to filename and returns a rotating writer.
//
// If filename is empty, or [WithEnabled](false) is set, Open returns a
// disabled writer that discards writes and does not create any files.
func Open(filename string, options ...Option) (*Writer, error) {
	writer := &Writer{
		filename:   filename,
		maxBytes:   defaultMaxBytes,
		maxBackups: defaultMaxBackups,
		fileMode:   defaultFileMode,
		enabled:    true,
	}
	for _, option := range options {
		if option != nil {
			option(writer)
		}
	}
	if filename == "" || !writer.enabled {
		writer.enabled = false
		writer.filename = ""
		return writer, nil
	}
	if err := writer.openFile(); err != nil {
		return nil, err
	}
	return writer, nil
}

// Enabled reports whether this writer creates and rotates a real dump file.
func (writer *Writer) Enabled() bool {
	if writer == nil {
		return false
	}
	return writer.enabled
}

// Write appends payload to the active file, rotating first when the write
// would exceed MaxBytes. A single payload larger than MaxBytes is still written
// after rotation so log lines are not dropped.
//
// Disabled writers accept the full payload and discard it.
func (writer *Writer) Write(payload []byte) (int, error) {
	writer.mu.Lock()
	defer writer.mu.Unlock()

	if writer.closed {
		return 0, errWriterClosed
	}
	if !writer.enabled {
		return len(payload), nil
	}
	if err := writer.rotateIfNeeded(int64(len(payload))); err != nil {
		return 0, err
	}
	written, err := writer.file.Write(payload)
	writer.size += int64(written)
	return written, err
}

// Close closes the underlying file. Further writes return an error.
// Close on a disabled writer is a no-op.
func (writer *Writer) Close() error {
	writer.mu.Lock()
	defer writer.mu.Unlock()

	if writer.closed {
		return nil
	}
	writer.closed = true
	if !writer.enabled {
		return nil
	}
	return writer.closeFile()
}

// Sync flushes the active file to stable storage.
// Sync on a disabled writer is a no-op.
func (writer *Writer) Sync() error {
	writer.mu.Lock()
	defer writer.mu.Unlock()

	if !writer.enabled {
		return nil
	}
	if writer.closed || writer.file == nil {
		return errWriterClosed
	}
	return writer.file.Sync()
}

func (writer *Writer) openFile() error {
	if err := os.MkdirAll(filepath.Dir(writer.filename), 0o755); err != nil {
		return fmt.Errorf("rotate: create directory: %w", err)
	}
	file, err := os.OpenFile(writer.filename, os.O_CREATE|os.O_WRONLY|os.O_APPEND, writer.fileMode)
	if err != nil {
		return fmt.Errorf("rotate: open %q: %w", writer.filename, err)
	}
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return fmt.Errorf("rotate: stat %q: %w", writer.filename, err)
	}
	writer.file = file
	writer.size = info.Size()
	return nil
}

func (writer *Writer) closeFile() error {
	if writer.file == nil {
		return nil
	}
	err := writer.file.Close()
	writer.file = nil
	writer.size = 0
	return err
}

func (writer *Writer) rotateIfNeeded(incoming int64) error {
	if writer.maxBytes <= 0 || writer.size+incoming <= writer.maxBytes {
		return nil
	}
	return writer.rotateLocked()
}

func (writer *Writer) rotateLocked() error {
	if err := writer.closeFile(); err != nil {
		return fmt.Errorf("rotate: close before rotate: %w", err)
	}
	if err := writer.shiftBackups(); err != nil {
		return err
	}
	return writer.openFile()
}

func (writer *Writer) shiftBackups() error {
	if writer.maxBackups == 0 {
		if err := os.Remove(writer.filename); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("rotate: remove %q: %w", writer.filename, err)
		}
		return nil
	}

	oldest := backupPath(writer.filename, writer.maxBackups)
	if err := os.Remove(oldest); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("rotate: remove oldest backup %q: %w", oldest, err)
	}

	for index := writer.maxBackups - 1; index >= 1; index-- {
		source := backupPath(writer.filename, index)
		destination := backupPath(writer.filename, index+1)
		if err := os.Rename(source, destination); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("rotate: rename %q to %q: %w", source, destination, err)
		}
	}

	if err := os.Rename(writer.filename, backupPath(writer.filename, 1)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("rotate: rename active file: %w", err)
	}
	return nil
}

func backupPath(filename string, index int) string {
	return filename + "." + strconv.Itoa(index)
}
