package glow

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Logger is an immutable, concurrency-safe structured logger.
//
// Methods that change configuration or fields ([With], [Context], [Clone])
// return a new Logger. Level methods emit entries through the configured
// handlers without mutating the receiver.
type Logger struct {
	config  loggerConfig
	context string
	fields  []Field
	mu      *sync.Mutex
}

// New constructs a Logger with optional configuration.
// With no options, the logger writes at [InfoLevel] to os.Stdout using the
// executable base name as the service name.
//
// Options are applied in order; later options override earlier ones for the
// same setting. [WithHandler] appends; it does not replace prior handlers.
func New(options ...Option) *Logger {
	config := defaultConfig()
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	if config.service == "" {
		config.service = defaultServiceName()
	}
	config.handlers = copyHandlers(config.handlers)
	config.samplers = copySamplers(config.samplers)
	return &Logger{
		config: config,
		mu:     &sync.Mutex{},
		fields: nil,
	}
}

// Enabled reports whether an entry at level would be emitted after level gating.
func (logger *Logger) Enabled(level Level) bool {
	if logger == nil {
		return false
	}
	return logger.config.level.Enabled(level)
}

// Debug logs a message at [DebugLevel].
func (logger *Logger) Debug(msg string, fields ...Field) {
	logger.log(DebugLevel, msg, fields)
}

// Info logs a message at [InfoLevel].
func (logger *Logger) Info(msg string, fields ...Field) {
	logger.log(InfoLevel, msg, fields)
}

// Warn logs a message at [WarnLevel].
func (logger *Logger) Warn(msg string, fields ...Field) {
	logger.log(WarnLevel, msg, fields)
}

// Error logs a message at [ErrorLevel].
//
// Prefer attaching errors with [Err]. When msg is empty and an error field is
// present, the error's message becomes the entry message.
func (logger *Logger) Error(msg string, fields ...Field) {
	logger.log(ErrorLevel, msg, fields)
}

// Fatal logs a message at [FatalLevel], then calls the configured exit
// function with code 1. Use [WithExitFunc] in tests.
func (logger *Logger) Fatal(msg string, fields ...Field) {
	logger.log(FatalLevel, msg, fields)
	logger.config.exitFunc(fatalExitCode)
}

// Panic logs a message at [PanicLevel], then panics with msg.
// The panic occurs even when the level is disabled, after a best-effort log.
func (logger *Logger) Panic(msg string, fields ...Field) {
	logger.log(PanicLevel, msg, fields)
	panic(msg)
}

// Context returns a derived logger labeled with name.
// Empty or whitespace-only names clear the context.
func (logger *Logger) Context(name string) *Logger {
	derived := logger.clone()
	derived.context = normalizeContext(name)
	return derived
}

// With returns a derived logger that includes fields on every subsequent entry.
// Fields are merged with call-site fields under [MergeFields] contracts.
func (logger *Logger) With(fields ...Field) *Logger {
	derived := logger.clone()
	derived.fields = MergeFields(logger.fields, fields)
	return derived
}

// Clone returns a derived logger with the same configuration, context, and
// fields as the receiver. The parent and clone do not share field slices.
func (logger *Logger) Clone() *Logger {
	return logger.clone()
}

func (logger *Logger) clone() *Logger {
	if logger == nil {
		return New()
	}
	cloned := *logger
	if logger.fields != nil {
		cloned.fields = make([]Field, len(logger.fields))
		copy(cloned.fields, logger.fields)
	}
	return &cloned
}

// log runs the core pipeline: level gate → entry build → filter → sample → write.
//
// Ordering is fixed and documented: disabled levels never reach the filter;
// filters that return false skip sampling and handlers; sampling that drops an
// entry never reaches handlers. Filters must be safe for concurrent use and
// must not mutate the entry's Fields slice.
//
// Derived loggers share the write mutex so concurrent callers stay serialized
// at the handler/writer boundary without mutating logger state.
func (logger *Logger) log(level Level, msg string, fields []Field) {
	if logger == nil || !logger.Enabled(level) {
		return
	}
	entry := logger.buildEntry(level, msg, fields)
	if logger.config.filter != nil && !logger.config.filter(entry) {
		return
	}
	if !logger.sampleAllows(level) {
		return
	}
	logger.dispatch(entry)
}

func (logger *Logger) buildEntry(level Level, msg string, fields []Field) Entry {
	merged := MergeFields(logger.fields, fields)
	caller, merged := resolveCaller(merged, logger.config.projectRoot, callerSkipFromCapture)
	merged = redactFields(merged, logger.config.unsafeShowSensitive)
	message := resolveMessage(msg, merged)
	return Entry{
		Time:    time.Now(),
		Level:   level,
		Message: message,
		Service: logger.config.service,
		Context: logger.context,
		PID:     os.Getpid(),
		Caller:  caller,
		Fields:  merged,
	}
}

func (logger *Logger) dispatch(entry Entry) {
	logger.mu.Lock()
	defer logger.mu.Unlock()

	if len(logger.config.handlers) == 0 {
		// Best-effort: writer errors are discarded so logging never fails the caller.
		_ = writeDevelopmentTo(logger.config, entry)
		return
	}
	// Fan-out isolates sink failures; the logger still discards the aggregate
	// error so a broken destination cannot interrupt application flow.
	_ = dispatchHandlers(logger.config.handlers, entry)
}

func (logger *Logger) sampleAllows(level Level) bool {
	if len(logger.config.samplers) == 0 {
		return true
	}
	rate, configured := logger.config.samplers[level]
	if !configured {
		return true
	}
	return samplePass(rate)
}

const fatalExitCode = 1

func normalizeContext(name string) string {
	return strings.TrimSpace(name)
}

func resolveMessage(msg string, fields []Field) string {
	if msg != "" {
		return msg
	}
	for _, field := range fields {
		if field.Kind != FieldKindError {
			continue
		}
		if err := field.ErrorValue(); err != nil {
			return err.Error()
		}
	}
	return ""
}

func defaultServiceName() string {
	executable, err := os.Executable()
	if err != nil {
		return "glow"
	}
	return filepath.Base(executable)
}

func copyHandlers(handlers []Handler) []Handler {
	if len(handlers) == 0 {
		return nil
	}
	copied := make([]Handler, len(handlers))
	copy(copied, handlers)
	return copied
}

func copySamplers(samplers map[Level]float64) map[Level]float64 {
	if len(samplers) == 0 {
		return nil
	}
	copied := make(map[Level]float64, len(samplers))
	for level, rate := range samplers {
		copied[level] = rate
	}
	return copied
}
