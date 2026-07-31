package glow

import (
	"io"
	"os"
)

// ANSI SGR codes chosen for high contrast and colorblind-friendly separation:
// info uses blue (not green), warn uses yellow, error uses red, fatal/panic use magenta.
const (
	ansiReset         = "\033[0m"
	ansiBold          = "\033[1m"
	ansiLevelDebug    = "\033[90m" // bright black / gray
	ansiLevelInfo     = "\033[94m" // bright blue
	ansiLevelWarn     = "\033[93m" // bright yellow
	ansiLevelError    = "\033[91m" // bright red
	ansiLevelFatal    = "\033[95m" // bright magenta
	ansiContextAccent = "\033[36m" // cyan
)

const noColorEnvVar = "NO_COLOR"

// isTerminal reports whether writer is an interactive character device.
func isTerminal(writer io.Writer) bool {
	file, ok := writer.(*os.File)
	if !ok {
		return false
	}
	info, err := file.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}

// shouldColorize decides whether ANSI styling should be applied.
// An explicit override wins; otherwise color is used only for terminals
// when NO_COLOR is unset.
func shouldColorize(writer io.Writer, override *bool) bool {
	if override != nil {
		return *override
	}
	if os.Getenv(noColorEnvVar) != "" {
		return false
	}
	return isTerminal(writer)
}

func levelANSIColor(level Level) string {
	switch level {
	case DebugLevel:
		return ansiLevelDebug
	case InfoLevel:
		return ansiLevelInfo
	case WarnLevel:
		return ansiLevelWarn
	case ErrorLevel:
		return ansiLevelError
	case FatalLevel, PanicLevel:
		return ansiLevelFatal
	default:
		return ansiReset
	}
}

func colorize(text, code string, enabled bool) string {
	if !enabled || text == "" {
		return text
	}
	return code + text + ansiReset
}
