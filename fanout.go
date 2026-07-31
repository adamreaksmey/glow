package glow

import "io"

// Fanout returns a Handler that delivers each entry to every non-nil handler
// in registration order.
//
// Sink failures are isolated: an error from one handler does not prevent later
// handlers from running. After every handler is attempted, Fanout returns the
// first non-nil error, or nil if all handlers succeeded.
//
// Prefer registering multiple handlers with [WithHandler] when configuring a
// Logger. Fanout is useful when a single Handler value must wrap several sinks
// (for example, when composing handlers for adapters).
func Fanout(handlers ...Handler) Handler {
	return &fanoutHandler{handlers: copyHandlers(handlers)}
}

type fanoutHandler struct {
	handlers []Handler
}

var _ Handler = (*fanoutHandler)(nil)

// Enabled reports whether any underlying handler accepts level.
func (handler *fanoutHandler) Enabled(level Level) bool {
	if handler == nil {
		return false
	}
	for _, nested := range handler.handlers {
		if nested != nil && nested.Enabled(level) {
			return true
		}
	}
	return false
}

// Handle delivers entry to every enabled handler, isolating sink failures.
func (handler *fanoutHandler) Handle(entry Entry) error {
	if handler == nil {
		return nil
	}
	return dispatchHandlers(handler.handlers, entry)
}

// MultiWriter returns an io.Writer that duplicates each write to every non-nil
// destination.
//
// Partial-write / sink-failure contract: each destination is attempted
// independently. An error or short write on one destination does not stop
// writes to the others. After all destinations are attempted, Write returns
// (len(p), firstErr) where firstErr is the first failure observed, or nil.
//
// This differs from [io.MultiWriter], which stops at the first error.
func MultiWriter(writers ...io.Writer) io.Writer {
	filtered := make([]io.Writer, 0, len(writers))
	for _, writer := range writers {
		if writer != nil {
			filtered = append(filtered, writer)
		}
	}
	switch len(filtered) {
	case 0:
		return io.Discard
	case 1:
		return filtered[0]
	default:
		return &multiWriter{writers: filtered}
	}
}

type multiWriter struct {
	writers []io.Writer
}

func (writer *multiWriter) Write(payload []byte) (int, error) {
	var firstError error
	for _, destination := range writer.writers {
		written, err := destination.Write(payload)
		if err == nil && written < len(payload) {
			err = io.ErrShortWrite
		}
		if err != nil && firstError == nil {
			firstError = err
		}
	}
	return len(payload), firstError
}

// dispatchHandlers writes entry to every enabled handler, isolating failures.
// Returns the first non-nil error after all handlers have been attempted.
func dispatchHandlers(handlers []Handler, entry Entry) error {
	var firstError error
	for _, handler := range handlers {
		if handler == nil || !handler.Enabled(entry.Level) {
			continue
		}
		if err := handler.Handle(entry); err != nil && firstError == nil {
			firstError = err
		}
	}
	return firstError
}
