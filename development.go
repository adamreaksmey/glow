package glow

import (
	"io"
	"strconv"
	"strings"
)

const (
	devTimestampLayout = "01/02/2006, 03:04:05 PM"
	devTimeOnlyLayout  = "15:04:05"
	levelColumnWidth   = 5
	fieldIndent        = "  "
	fieldKeySuffix     = ":"
)

// DevelopmentHandler writes human-readable, theme-aware log lines.
// Color is applied only when writing to a terminal unless overridden.
type DevelopmentHandler struct {
	writer              io.Writer
	theme               Theme
	colorOverride       *bool
	showTimestamp       bool
	showPID             bool
	minLevel            Level
	unsafeShowSensitive bool
	errorStacks         bool
}

var _ Handler = (*DevelopmentHandler)(nil)

// NewDevelopmentHandler constructs a development handler writing to writer.
// Defaults match [New]: ThemeDefault with timestamps and PID enabled.
func NewDevelopmentHandler(writer io.Writer) *DevelopmentHandler {
	if writer == nil {
		writer = io.Discard
	}
	return &DevelopmentHandler{
		writer:        writer,
		theme:         ThemeDefault,
		showTimestamp: true,
		showPID:       true,
		minLevel:      DebugLevel,
	}
}

// SetTheme selects the presentation theme. Returns the handler for chaining.
func (handler *DevelopmentHandler) SetTheme(theme Theme) *DevelopmentHandler {
	handler.theme = theme
	return handler
}

// SetColor forces ANSI color on or off.
func (handler *DevelopmentHandler) SetColor(enabled bool) *DevelopmentHandler {
	handler.colorOverride = boolPtr(enabled)
	return handler
}

// SetColorAuto restores terminal auto-detection (and NO_COLOR) for color.
func (handler *DevelopmentHandler) SetColorAuto() *DevelopmentHandler {
	handler.colorOverride = nil
	return handler
}

// SetShowTimestamp controls Default-theme timestamps.
func (handler *DevelopmentHandler) SetShowTimestamp(show bool) *DevelopmentHandler {
	handler.showTimestamp = show
	return handler
}

// SetShowPID controls Default-theme process ID display.
func (handler *DevelopmentHandler) SetShowPID(show bool) *DevelopmentHandler {
	handler.showPID = show
	return handler
}

// SetMinLevel sets the minimum severity this handler accepts.
// Entries below the minimum are skipped by [DevelopmentHandler.Enabled].
func (handler *DevelopmentHandler) SetMinLevel(level Level) *DevelopmentHandler {
	handler.minLevel = level
	return handler
}

// AllowUnsafeSensitiveValues disables redaction for [Sensitive] fields handled
// by this handler. Intentionally conspicuous; prefer the default redaction.
func (handler *DevelopmentHandler) AllowUnsafeSensitiveValues() *DevelopmentHandler {
	handler.unsafeShowSensitive = true
	return handler
}

// SetErrorStacks enables stack output for error fields when available.
func (handler *DevelopmentHandler) SetErrorStacks(enabled bool) *DevelopmentHandler {
	handler.errorStacks = enabled
	return handler
}

// Enabled reports whether the handler accepts entries at level.
func (handler *DevelopmentHandler) Enabled(level Level) bool {
	if handler == nil {
		return false
	}
	return handler.minLevel.Enabled(level)
}

// Handle formats and writes a development log line.
func (handler *DevelopmentHandler) Handle(entry Entry) error {
	if handler == nil || handler.writer == nil {
		return nil
	}
	useColor := shouldColorize(handler.writer, handler.colorOverride)
	line := formatDevelopment(entry, handler.theme, developmentStyle{
		color:               useColor,
		showTimestamp:       handler.showTimestamp,
		showPID:             handler.showPID,
		unsafeShowSensitive: handler.unsafeShowSensitive,
		errorStacks:         handler.errorStacks,
	})
	_, err := io.WriteString(handler.writer, line)
	return err
}

type developmentStyle struct {
	color               bool
	showTimestamp       bool
	showPID             bool
	unsafeShowSensitive bool
	errorStacks         bool
}

func formatDevelopment(entry Entry, theme Theme, style developmentStyle) string {
	var builder strings.Builder
	writeDevelopmentHeader(&builder, entry, theme, style)
	writeDevelopmentFields(&builder, entry.Fields, style)
	builder.WriteByte('\n')
	return builder.String()
}

func writeDevelopmentHeader(builder *strings.Builder, entry Entry, theme Theme, style developmentStyle) {
	switch theme {
	case ThemeMinimal:
		writeMinimalHeader(builder, entry, style.color)
	case ThemeCompact:
		writeCompactHeader(builder, entry, style.color)
	case ThemeClassic:
		writeClassicHeader(builder, entry, style.color)
	default:
		writeDefaultHeader(builder, entry, style)
	}
}

func writeDefaultHeader(builder *strings.Builder, entry Entry, style developmentStyle) {
	builder.WriteByte('[')
	builder.WriteString(entry.Service)
	builder.WriteByte(']')
	if style.showPID {
		builder.WriteByte(' ')
		builder.WriteString(strconv.Itoa(entry.PID))
	}
	if style.showTimestamp {
		builder.WriteString(" - ")
		builder.WriteString(entry.Time.Format(devTimestampLayout))
	}
	builder.WriteString("  ")
	writeAlignedLevel(builder, entry.Level, style.color)
	builder.WriteString("  ")
	writeCallerPrefix(builder, entry.Caller)
	writeContextAndMessage(builder, entry, style.color)
}

func writeMinimalHeader(builder *strings.Builder, entry Entry, useColor bool) {
	builder.WriteString(entry.Time.Format(devTimeOnlyLayout))
	builder.WriteByte(' ')
	writePlainLevel(builder, entry.Level, useColor)
	builder.WriteByte(' ')
	writeCallerPrefix(builder, entry.Caller)
	writeContextAndMessage(builder, entry, useColor)
}

func writeCompactHeader(builder *strings.Builder, entry Entry, useColor bool) {
	letter := compactLevelLetter(entry.Level)
	builder.WriteString(colorize(letter, levelANSIColor(entry.Level), useColor))
	builder.WriteByte(' ')
	writeCallerPrefix(builder, entry.Caller)
	writeContextAndMessage(builder, entry, useColor)
}

func writeClassicHeader(builder *strings.Builder, entry Entry, useColor bool) {
	writePlainLevel(builder, entry.Level, useColor)
	builder.WriteByte(' ')
	writeCallerPrefix(builder, entry.Caller)
	writeContextAndMessage(builder, entry, useColor)
}

func writeCallerPrefix(builder *strings.Builder, caller string) {
	if caller == "" {
		return
	}
	builder.WriteString(caller)
	builder.WriteByte(' ')
}

func writeContextAndMessage(builder *strings.Builder, entry Entry, useColor bool) {
	if entry.Context != "" {
		label := "[" + entry.Context + "]"
		builder.WriteString(colorize(label, ansiContextAccent, useColor))
		builder.WriteByte(' ')
	}
	builder.WriteString(entry.Message)
}

func writeAlignedLevel(builder *strings.Builder, level Level, useColor bool) {
	name := strings.ToUpper(level.String())
	padded := padLeft(name, levelColumnWidth)
	builder.WriteString(colorize(padded, levelANSIColor(level)+ansiBold, useColor))
}

func writePlainLevel(builder *strings.Builder, level Level, useColor bool) {
	name := strings.ToUpper(level.String())
	builder.WriteString(colorize(name, levelANSIColor(level)+ansiBold, useColor))
}

func compactLevelLetter(level Level) string {
	name := strings.ToUpper(level.String())
	if name == "" {
		return "?"
	}
	return name[:1]
}

func writeDevelopmentFields(builder *strings.Builder, fields []Field, style developmentStyle) {
	visible := visibleDevelopmentFields(fields)
	if len(visible) == 0 {
		return
	}
	width := maxFieldKeyWidth(visible)
	for _, field := range visible {
		builder.WriteByte('\n')
		builder.WriteString(fieldIndent)
		builder.WriteString(field.Key)
		builder.WriteString(fieldKeySuffix)
		builder.WriteString(strings.Repeat(" ", valuePadding(width, len(field.Key))))
		builder.WriteString(renderDevelopmentFieldValue(field, style))
	}
}

func valuePadding(maxKeyWidth, keyLength int) int {
	const minSpacesAfterColon = 1
	padding := maxKeyWidth - keyLength + minSpacesAfterColon
	if padding < minSpacesAfterColon {
		return minSpacesAfterColon
	}
	return padding
}

func visibleDevelopmentFields(fields []Field) []Field {
	visible := make([]Field, 0, len(fields))
	for _, field := range fields {
		if !field.IsValid() || field.Kind == FieldKindCaller {
			continue
		}
		visible = append(visible, field)
	}
	return visible
}

func maxFieldKeyWidth(fields []Field) int {
	width := 0
	for _, field := range fields {
		if len(field.Key) > width {
			width = len(field.Key)
		}
	}
	return width
}

func renderDevelopmentFieldValue(field Field, style developmentStyle) string {
	switch field.Kind {
	case FieldKindSensitive:
		return resolveSensitiveValue(field, style.unsafeShowSensitive)
	case FieldKindError:
		detail := RenderError(field.ErrorValue(), ErrorRenderOptions{
			IncludeStack: style.errorStacks,
		})
		return formatDevelopmentError(detail)
	default:
		return field.FormatValue()
	}
}

func padLeft(text string, width int) string {
	if len(text) >= width {
		return text
	}
	return strings.Repeat(" ", width-len(text)) + text
}

func writeDevelopmentTo(config loggerConfig, entry Entry) error {
	if config.writer == nil {
		return nil
	}
	line := formatDevelopment(entry, config.theme, developmentStyle{
		color:               shouldColorize(config.writer, config.color),
		showTimestamp:       config.timestamp,
		showPID:             config.pid,
		unsafeShowSensitive: config.unsafeShowSensitive,
		errorStacks:         config.errorStacks,
	})
	_, err := io.WriteString(config.writer, line)
	return err
}
