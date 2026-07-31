// Package glowtest provides concurrency-safe log capture and assertions for tests.
//
// Keep this package out of production code paths. Wire [Capture] as a
// [glow.Handler] so tests inspect structured entries without depending on
// formatter output:
//
//	capture := glowtest.NewCapture()
//	logger := glow.New(
//		glow.WithHandler(capture),
//		glow.WithWriter(io.Discard),
//	)
//
// Or construct both together:
//
//	logger, capture := glowtest.NewLogger()
//	logger.Info("User logged in", glow.Int("userId", 42))
//	capture.AssertContains(t, "User logged in")
//	capture.AssertFieldEquals(t, "userId", 42)
//	capture.AssertLevel(t, glow.InfoLevel)
package glowtest

import (
	"io"
	"sync"

	"github.com/adamreaksmey/glow"
)

// Capture is an in-memory [glow.Handler] that records every entry it receives.
// All methods are safe for concurrent use.
type Capture struct {
	mu      sync.Mutex
	entries []glow.Entry
}

// NewCapture returns an empty concurrency-safe capture handler.
func NewCapture() *Capture {
	return &Capture{}
}

// NewLogger returns a logger that records to a new [Capture] and discards the
// default development writer. The logger starts at [glow.DebugLevel] so tests
// see every severity unless overridden by options.
//
// Options are applied after the capture defaults; later options win for the
// same setting, and [glow.WithHandler] appends alongside the capture.
func NewLogger(options ...glow.Option) (*glow.Logger, *Capture) {
	capture := NewCapture()
	defaults := []glow.Option{
		glow.WithLevel(glow.DebugLevel),
		glow.WithHandler(capture),
		glow.WithWriter(io.Discard),
	}
	combined := make([]glow.Option, 0, len(defaults)+len(options))
	combined = append(combined, defaults...)
	combined = append(combined, options...)
	return glow.New(combined...), capture
}

// Enabled always reports true so level gating stays on the logger.
func (capture *Capture) Enabled(glow.Level) bool {
	return capture != nil
}

// Handle clones and stores entry. It never returns an error.
func (capture *Capture) Handle(entry glow.Entry) error {
	if capture == nil {
		return nil
	}
	capture.mu.Lock()
	defer capture.mu.Unlock()
	capture.entries = append(capture.entries, entry.Clone())
	return nil
}

// Len returns the number of captured entries.
func (capture *Capture) Len() int {
	if capture == nil {
		return 0
	}
	capture.mu.Lock()
	defer capture.mu.Unlock()
	return len(capture.entries)
}

// Entries returns a defensive copy of all captured entries in arrival order.
func (capture *Capture) Entries() []glow.Entry {
	if capture == nil {
		return nil
	}
	capture.mu.Lock()
	defer capture.mu.Unlock()
	return cloneEntries(capture.entries)
}

// Last returns the most recently captured entry, or false when empty.
func (capture *Capture) Last() (glow.Entry, bool) {
	if capture == nil {
		return glow.Entry{}, false
	}
	capture.mu.Lock()
	defer capture.mu.Unlock()
	if len(capture.entries) == 0 {
		return glow.Entry{}, false
	}
	return capture.entries[len(capture.entries)-1].Clone(), true
}

// Reset clears all captured entries.
func (capture *Capture) Reset() {
	if capture == nil {
		return
	}
	capture.mu.Lock()
	defer capture.mu.Unlock()
	capture.entries = nil
}

// Filter returns a defensive copy of entries for which keep returns true.
func (capture *Capture) Filter(keep func(glow.Entry) bool) []glow.Entry {
	if capture == nil || keep == nil {
		return nil
	}
	capture.mu.Lock()
	defer capture.mu.Unlock()
	filtered := make([]glow.Entry, 0)
	for _, entry := range capture.entries {
		if keep(entry) {
			filtered = append(filtered, entry.Clone())
		}
	}
	return filtered
}

// FilterLevel returns entries at exactly the given level.
func (capture *Capture) FilterLevel(level glow.Level) []glow.Entry {
	return capture.Filter(func(entry glow.Entry) bool {
		return entry.Level == level
	})
}

// FilterContext returns entries whose context label equals name.
func (capture *Capture) FilterContext(name string) []glow.Entry {
	return capture.Filter(func(entry glow.Entry) bool {
		return entry.Context == name
	})
}

func cloneEntries(entries []glow.Entry) []glow.Entry {
	if len(entries) == 0 {
		return nil
	}
	cloned := make([]glow.Entry, len(entries))
	for index, entry := range entries {
		cloned[index] = entry.Clone()
	}
	return cloned
}

var _ glow.Handler = (*Capture)(nil)
