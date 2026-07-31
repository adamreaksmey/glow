package glow

import (
	"errors"
	"runtime"
	"strconv"
	"strings"
	"sync"
)

// ErrorDetail is the structured rendering of an error for handlers.
type ErrorDetail struct {
	Message  string
	Reason   string
	Chain    []string
	Location string
	Stack    string
}

// ErrorRenderer converts a specific error type into [ErrorDetail].
// Register renderers for third-party error packages in an integration's init
// so Glow's core never imports those packages.
type ErrorRenderer interface {
	Render(err error) (ErrorDetail, bool)
}

// ErrorRendererFunc adapts a function to [ErrorRenderer].
type ErrorRendererFunc func(err error) (ErrorDetail, bool)

// Render calls the function.
func (render ErrorRendererFunc) Render(err error) (ErrorDetail, bool) {
	return render(err)
}

var (
	errorRenderersMu sync.RWMutex
	errorRenderers   []ErrorRenderer
)

// RegisterErrorRenderer appends a renderer consulted before the default
// unwrap-based rendering. Renderers are tried in registration order; the first
// that returns ok=true wins. Safe for concurrent use; typically called from init.
func RegisterErrorRenderer(renderer ErrorRenderer) {
	if renderer == nil {
		return
	}
	errorRenderersMu.Lock()
	defer errorRenderersMu.Unlock()
	errorRenderers = append(errorRenderers, renderer)
}

// ErrorRenderOptions controls optional parts of [RenderError].
type ErrorRenderOptions struct {
	IncludeStack bool
}

// RenderError builds an [ErrorDetail] for err. Registered renderers run first;
// otherwise Glow walks the unwrap chain. A nil error yields a zero detail.
func RenderError(err error, options ErrorRenderOptions) ErrorDetail {
	if err == nil {
		return ErrorDetail{}
	}
	if detail, ok := renderWithRegistered(err); ok {
		return finalizeErrorDetail(detail, err, options)
	}
	return finalizeErrorDetail(defaultErrorDetail(err), err, options)
}

func renderWithRegistered(err error) (ErrorDetail, bool) {
	errorRenderersMu.RLock()
	defer errorRenderersMu.RUnlock()
	for _, renderer := range errorRenderers {
		if renderer == nil {
			continue
		}
		detail, ok := renderer.Render(err)
		if ok {
			return detail, true
		}
	}
	return ErrorDetail{}, false
}

func defaultErrorDetail(err error) ErrorDetail {
	chain := unwrapErrorChain(err)
	reason := chain[len(chain)-1]
	return ErrorDetail{
		Message: err.Error(),
		Reason:  reason,
		Chain:   chain,
	}
}

func finalizeErrorDetail(detail ErrorDetail, err error, options ErrorRenderOptions) ErrorDetail {
	if detail.Message == "" {
		detail.Message = err.Error()
	}
	if detail.Reason == "" {
		detail.Reason = detail.Message
	}
	if len(detail.Chain) == 0 {
		detail.Chain = unwrapErrorChain(err)
	}
	if !options.IncludeStack || detail.Stack != "" {
		return detail
	}
	detail.Stack = formatErrorStack(err)
	return detail
}

func unwrapErrorChain(err error) []string {
	chain := make([]string, 0, 4)
	seen := make(map[error]struct{}, 4)
	for err != nil {
		if _, exists := seen[err]; exists {
			break
		}
		seen[err] = struct{}{}
		chain = append(chain, err.Error())
		err = nextWrappedError(err)
	}
	return chain
}

func nextWrappedError(err error) error {
	unwrapped := errors.Unwrap(err)
	if unwrapped != nil {
		return unwrapped
	}
	type causer interface {
		Cause() error
	}
	cause, ok := err.(causer)
	if !ok {
		return nil
	}
	return cause.Cause()
}

// stackTracer matches error packages that expose program counters without
// importing those packages into Glow.
type stackTracer interface {
	StackTrace() []uintptr
}

func formatErrorStack(err error) string {
	tracer, ok := err.(stackTracer)
	if !ok {
		return ""
	}
	frames := tracer.StackTrace()
	if len(frames) == 0 {
		return ""
	}
	var builder strings.Builder
	for index, programCounter := range frames {
		if index > 0 {
			builder.WriteByte('\n')
		}
		writeStackFrame(&builder, programCounter)
	}
	return builder.String()
}

func writeStackFrame(builder *strings.Builder, programCounter uintptr) {
	function := runtime.FuncForPC(programCounter)
	if function == nil {
		builder.WriteString("unknown")
		return
	}
	file, line := function.FileLine(programCounter)
	builder.WriteString(function.Name())
	builder.WriteByte('\n')
	builder.WriteByte('\t')
	builder.WriteString(file)
	builder.WriteByte(':')
	builder.WriteString(strconv.Itoa(line))
}

// formatDevelopmentError renders a multi-line development representation.
func formatDevelopmentError(detail ErrorDetail) string {
	if detail.Message == "" && detail.Reason == "" {
		return ""
	}
	var builder strings.Builder
	builder.WriteString(detail.Message)
	if detail.Reason != "" && detail.Reason != detail.Message {
		builder.WriteString("\n")
		builder.WriteString(fieldIndent)
		builder.WriteString(fieldIndent)
		builder.WriteString("reason: ")
		builder.WriteString(detail.Reason)
	}
	if detail.Location != "" {
		builder.WriteString("\n")
		builder.WriteString(fieldIndent)
		builder.WriteString(fieldIndent)
		builder.WriteString("location: ")
		builder.WriteString(detail.Location)
	}
	if detail.Stack != "" {
		builder.WriteString("\n")
		builder.WriteString(fieldIndent)
		builder.WriteString(fieldIndent)
		builder.WriteString("stack:\n")
		writeIndentedBlock(&builder, detail.Stack, fieldIndent+fieldIndent+fieldIndent)
	}
	return builder.String()
}

func writeIndentedBlock(builder *strings.Builder, text, indent string) {
	lines := strings.Split(text, "\n")
	for index, line := range lines {
		if index > 0 {
			builder.WriteByte('\n')
		}
		builder.WriteString(indent)
		builder.WriteString(line)
	}
}
