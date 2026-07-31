package glow

import (
	"io"
	"os"
)

// Option configures a Logger at construction time.
type Option func(*loggerConfig)

type loggerConfig struct {
	level     Level
	service   string
	writer    io.Writer
	color     *bool
	timestamp bool
	pid       bool
	exitFunc  func(int)
	handlers  []Handler
	filter    FilterFunc
	samplers  map[Level]float64
}

// FilterFunc decides whether an entry should be emitted.
// Returning false drops the entry. Filters run after level gating and before
// sampling. FilterFuncs must be safe for concurrent use.
type FilterFunc func(entry Entry) bool

// Handler serializes and writes log entries to one or more destinations.
// Handlers own formatting; themes affect only development handlers.
type Handler interface {
	Enabled(level Level) bool
	Handle(entry Entry) error
}

// WithLevel sets the minimum enabled severity. Entries below this level are
// discarded before fields are merged or handlers run.
func WithLevel(level Level) Option {
	return func(config *loggerConfig) {
		config.level = level
	}
}

// WithService overrides the automatic executable-derived service name.
func WithService(name string) Option {
	return func(config *loggerConfig) {
		config.service = name
	}
}

// WithWriter sets the default destination for built-in handlers.
// When no explicit handlers are configured, Glow writes development-formatted
// output to this writer (default: os.Stdout).
func WithWriter(writer io.Writer) Option {
	return func(config *loggerConfig) {
		if writer != nil {
			config.writer = writer
		}
	}
}

// WithColor forces ANSI color on (true) or off (false). When unset, color is
// enabled only when the writer is a terminal.
func WithColor(enabled bool) Option {
	return func(config *loggerConfig) {
		config.color = boolPtr(enabled)
	}
}

// WithTimestamp enables inclusion of timestamps in development output.
// Timestamps are always present on structured Entry values for handlers.
func WithTimestamp() Option {
	return func(config *loggerConfig) {
		config.timestamp = true
	}
}

// WithPID enables inclusion of the process ID in development output.
// PID is always present on structured Entry values for handlers.
func WithPID() Option {
	return func(config *loggerConfig) {
		config.pid = true
	}
}

// WithExitFunc replaces os.Exit for [Logger.Fatal]. The function receives the
// process exit code (always 1 for Fatal). Tests must set this to avoid
// terminating the test process.
func WithExitFunc(exit func(int)) Option {
	return func(config *loggerConfig) {
		if exit != nil {
			config.exitFunc = exit
		}
	}
}

// WithHandler appends a Handler to the logger's fan-out list.
// When at least one handler is configured, the default development writer
// path is not used unless also registered explicitly.
func WithHandler(handler Handler) Option {
	return func(config *loggerConfig) {
		if handler != nil {
			config.handlers = append(config.handlers, handler)
		}
	}
}

// WithFilter installs a dynamic entry filter. A nil filter clears filtering.
func WithFilter(filter FilterFunc) Option {
	return func(config *loggerConfig) {
		config.filter = filter
	}
}

// WithSampling sets a per-level probabilistic sample rate in the range
// [0, 1]. A rate of 1.0 keeps every entry; 0.0 drops all entries at that
// level. Sampling runs after level gating and filtering.
func WithSampling(level Level, rate float64) Option {
	return func(config *loggerConfig) {
		if config.samplers == nil {
			config.samplers = make(map[Level]float64)
		}
		config.samplers[level] = clampSampleRate(rate)
	}
}

func defaultConfig() loggerConfig {
	return loggerConfig{
		level:     InfoLevel,
		writer:    os.Stdout,
		timestamp: true,
		pid:       true,
		exitFunc:  os.Exit,
	}
}

func boolPtr(value bool) *bool {
	return &value
}

func clampSampleRate(rate float64) float64 {
	const minRate = 0.0
	const maxRate = 1.0
	if rate < minRate {
		return minRate
	}
	if rate > maxRate {
		return maxRate
	}
	return rate
}
