package glow

import "strconv"

// Level represents the severity of a log entry.
type Level int

// Severity levels in ascending order of importance.
const (
	DebugLevel Level = iota
	InfoLevel
	WarnLevel
	ErrorLevel
	FatalLevel
	PanicLevel
)

// Ergonomic aliases matching the documented call-site API.
const (
	Debug = DebugLevel
	Info  = InfoLevel
	Warn  = WarnLevel
	Error = ErrorLevel
	Fatal = FatalLevel
	Panic = PanicLevel
)

const (
	levelNameDebug = "debug"
	levelNameInfo  = "info"
	levelNameWarn  = "warn"
	levelNameError = "error"
	levelNameFatal = "fatal"
	levelNamePanic = "panic"
)

// String returns the lowercase name of the level.
func (level Level) String() string {
	switch level {
	case DebugLevel:
		return levelNameDebug
	case InfoLevel:
		return levelNameInfo
	case WarnLevel:
		return levelNameWarn
	case ErrorLevel:
		return levelNameError
	case FatalLevel:
		return levelNameFatal
	case PanicLevel:
		return levelNamePanic
	default:
		return "level(" + strconv.Itoa(int(level)) + ")"
	}
}

// Enabled reports whether an event at target should be emitted when the
// logger's minimum level is level. Higher-severity levels are always enabled
// when a lower minimum is configured.
func (level Level) Enabled(target Level) bool {
	return target >= level
}
