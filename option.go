package glow

import (
	"io"
	"os"
)

// Option configures a Logger at construction time.
type Option func(*loggerConfig)

type loggerConfig struct {
	level               Level
	service             string
	writer              io.Writer
	color               *bool
	timestamp           bool
	pid                 bool
	theme               Theme
	exitFunc            func(int)
	handlers            []Handler
	filter              FilterFunc
	samplers            map[Level]float64
	unsafeShowSensitive bool
	projectRoot         string
	errorStacks         bool
}

// FilterFunc decides whether an entry should be emitted.
// Returning false drops the entry.
//
// Pipeline order: level gating → filter → sampling → handlers.
// Filters run only for enabled levels and before sampling. A filter that
// returns false skips sampling and handler fan-out entirely.
//
// FilterFuncs must be safe for concurrent use and must not mutate entry.Fields.
type FilterFunc func(entry Entry) bool

// Handler serializes and writes log entries to one or more destinations.
// Handlers own formatting; themes affect only development handlers.
//
// When multiple handlers are registered with [WithHandler], each enabled
// handler receives every emitted entry. Sink failures are isolated: one
// handler error does not prevent later handlers from running. The logger
// discards handler errors after fan-out (best-effort logging).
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

// WithWriter sets the default destination for the built-in development handler.
// When no explicit handlers are configured, Glow writes theme-formatted
// development output to this writer (default: os.Stdout).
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

// WithTheme selects the development presentation theme.
// Themes affect only development formatting; JSON and custom handlers ignore them.
func WithTheme(theme Theme) Option {
	return func(config *loggerConfig) {
		config.theme = theme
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
//
// When at least one handler is configured, the default development writer
// path ([WithWriter]) is not used unless that destination is also registered
// explicitly as a handler (for example, [NewDevelopmentHandler](os.Stdout)).
// Later WithHandler calls append; they do not replace earlier handlers.
//
// Fan-out isolates sink failures across handlers. See [Handler] and [Fanout].
func WithHandler(handler Handler) Option {
	return func(config *loggerConfig) {
		if handler != nil {
			config.handlers = append(config.handlers, handler)
		}
	}
}

// WithFilter installs a dynamic entry filter. A nil filter clears filtering.
// See [FilterFunc] for pipeline ordering and concurrency requirements.
func WithFilter(filter FilterFunc) Option {
	return func(config *loggerConfig) {
		config.filter = filter
	}
}

// WithSampling sets a per-level probabilistic sample rate in the range
// [0, 1]. Rates outside that range are clamped. A rate of 1.0 keeps every
// entry; 0.0 drops all entries at that level. Levels without a configured
// rate are never sampled (always kept).
//
// Sampling runs after level gating and filtering, and is safe for concurrent
// use. Calling WithSampling repeatedly for the same level keeps the last rate.
func WithSampling(level Level, rate float64) Option {
	return func(config *loggerConfig) {
		if config.samplers == nil {
			config.samplers = make(map[Level]float64)
		}
		config.samplers[level] = clampSampleRate(rate)
	}
}

// WithUnsafeShowSensitive disables redaction of [Sensitive] fields for this
// logger. The name is intentionally conspicuous: secrets will appear in every
// handler that honors the entry as built. Prefer leaving redaction enabled.
func WithUnsafeShowSensitive() Option {
	return func(config *loggerConfig) {
		config.unsafeShowSensitive = true
	}
}

// WithProjectRoot sets the directory prefix stripped from [Caller] paths.
// When empty, caller paths are emitted as cleaned absolute (slash-normalized)
// paths. Trailing separators are optional.
func WithProjectRoot(path string) Option {
	return func(config *loggerConfig) {
		config.projectRoot = path
	}
}

// WithErrorStacks enables stack traces on error fields when the error
// implements StackTrace() []uintptr (as used by popular error packages).
// Stacks are omitted when the error does not expose program counters.
func WithErrorStacks() Option {
	return func(config *loggerConfig) {
		config.errorStacks = true
	}
}

func defaultConfig() loggerConfig {
	return loggerConfig{
		level:     InfoLevel,
		writer:    os.Stdout,
		timestamp: true,
		pid:       true,
		theme:     ThemeDefault,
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
