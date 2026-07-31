package glow

import (
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

// callerSkipFromCapture is the number of stack frames between runtime.Caller
// and the user's call site when capture runs through:
// captureCaller → resolveCaller → buildEntry → log → Debug/Info/... → user
const callerSkipFromCapture = 5

// captureCaller returns the source file and line for the caller's call site.
// skip is passed to runtime.Caller (0 = captureCaller itself).
func captureCaller(skip int) (file string, line int, ok bool) {
	_, file, line, ok = runtime.Caller(skip)
	return file, line, ok
}

// formatCallerLocation builds "path:line", trimming projectRoot when set.
func formatCallerLocation(file string, line int, projectRoot string) string {
	trimmed := trimProjectRoot(file, projectRoot)
	return trimmed + ":" + strconv.Itoa(line)
}

func trimProjectRoot(file, projectRoot string) string {
	if projectRoot == "" {
		return filepath.ToSlash(file)
	}
	cleanedRoot := filepath.Clean(projectRoot)
	cleanedFile := filepath.Clean(file)
	separator := string(filepath.Separator)
	prefix := cleanedRoot
	if !strings.HasSuffix(prefix, separator) {
		prefix += separator
	}
	if strings.HasPrefix(cleanedFile, prefix) {
		return filepath.ToSlash(cleanedFile[len(prefix):])
	}
	if cleanedFile == cleanedRoot {
		return filepath.Base(cleanedFile)
	}
	return filepath.ToSlash(cleanedFile)
}

// resolveCaller extracts a [FieldKindCaller] marker from fields, captures the
// call site, and returns the remaining fields without the marker.
func resolveCaller(fields []Field, projectRoot string, skip int) (caller string, remaining []Field) {
	callerIndex := -1
	for index, field := range fields {
		if field.Kind != FieldKindCaller {
			continue
		}
		callerIndex = index
		break
	}
	if callerIndex < 0 {
		return "", fields
	}

	remaining = make([]Field, 0, len(fields)-1)
	remaining = append(remaining, fields[:callerIndex]...)
	remaining = append(remaining, fields[callerIndex+1:]...)

	file, line, ok := captureCaller(skip)
	if !ok {
		return "", remaining
	}
	return formatCallerLocation(file, line, projectRoot), remaining
}
