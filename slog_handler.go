package glow

import (
	"context"
	"log/slog"
	"runtime"
)

const (
	slogSourceFileKey     = "file"
	slogSourceLineKey     = "line"
	slogSourceFunctionKey = "function"
)

// slogHandler adapts a Glow [Logger] to [slog.Handler].
//
// Records are converted to [Entry] values and run through the logger's normal
// pipeline (level gating, filter, sampling, handler fan-out). Context
// cancellation does not affect record processing.
//
// Groups are preserved as nested maps so JSON handlers emit nested objects.
// WithAttrs and WithGroup return derived handlers; the receiver is never mutated.
type slogHandler struct {
	logger         *Logger
	groupsOrAttrs  []groupOrAttrs
	addSource      bool
}

// groupOrAttrs holds either a group name or a list of attributes from
// interleaved WithGroup / WithAttrs calls (see the slog handler guide).
type groupOrAttrs struct {
	group string
	attrs []slog.Attr
}

// NewHandler returns an [slog.Handler] backed by [New] with the given options.
//
//	handler := glow.NewHandler(glow.WithHandler(glow.NewJSONHandler(os.Stdout)))
//	logger := slog.New(handler)
func NewHandler(options ...Option) slog.Handler {
	return newSlogHandler(New(options...), false)
}

// NewHandlerWithSource is like [NewHandler] but includes a [slog.SourceKey]
// attribute (file, line, function) when Record.PC is non-zero.
func NewHandlerWithSource(options ...Option) slog.Handler {
	return newSlogHandler(New(options...), true)
}

// SlogHandler returns an [slog.Handler] that emits through this logger.
// Derived slog handlers share the logger's configuration, context, and fields.
func (logger *Logger) SlogHandler() slog.Handler {
	if logger == nil {
		return NewHandler()
	}
	return newSlogHandler(logger, false)
}

// SlogHandlerWithSource is like [Logger.SlogHandler] but includes source
// location when Record.PC is non-zero.
func (logger *Logger) SlogHandlerWithSource() slog.Handler {
	if logger == nil {
		return NewHandlerWithSource()
	}
	return newSlogHandler(logger, true)
}

func newSlogHandler(logger *Logger, addSource bool) *slogHandler {
	return &slogHandler{
		logger:    logger,
		addSource: addSource,
	}
}

var _ slog.Handler = (*slogHandler)(nil)

// Enabled reports whether a record at level would be emitted.
func (handler *slogHandler) Enabled(_ context.Context, level slog.Level) bool {
	if handler == nil || handler.logger == nil {
		return false
	}
	return handler.logger.Enabled(levelFromSlog(level))
}

// Handle converts record into a Glow entry and dispatches it.
// Canceling ctx does not skip or abort handling.
func (handler *slogHandler) Handle(ctx context.Context, record slog.Record) error {
	_ = ctx
	if handler == nil || handler.logger == nil {
		return nil
	}

	level := levelFromSlog(record.Level)
	if !handler.logger.Enabled(level) {
		return nil
	}

	fields := handler.collectFields(record)
	entry := handler.logger.buildEntry(level, record.Message, fields)
	entry.Time = record.Time

	if handler.logger.config.filter != nil && !handler.logger.config.filter(entry) {
		return nil
	}
	if !handler.logger.sampleAllows(level) {
		return nil
	}
	handler.logger.dispatch(entry)
	return nil
}

// WithAttrs returns a derived handler that includes attrs on every record.
func (handler *slogHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	if handler == nil || len(attrs) == 0 {
		return handler
	}
	derived := handler.clone()
	derived.groupsOrAttrs = appendGroupOrAttrs(derived.groupsOrAttrs, groupOrAttrs{attrs: copySlogAttrs(attrs)})
	return derived
}

// WithGroup returns a derived handler that qualifies subsequent attributes
// with name. An empty name returns the receiver unchanged.
func (handler *slogHandler) WithGroup(name string) slog.Handler {
	if handler == nil || name == "" {
		return handler
	}
	derived := handler.clone()
	derived.groupsOrAttrs = appendGroupOrAttrs(derived.groupsOrAttrs, groupOrAttrs{group: name})
	return derived
}

func (handler *slogHandler) clone() *slogHandler {
	cloned := *handler
	if handler.groupsOrAttrs != nil {
		cloned.groupsOrAttrs = make([]groupOrAttrs, len(handler.groupsOrAttrs))
		copy(cloned.groupsOrAttrs, handler.groupsOrAttrs)
	}
	return &cloned
}

func appendGroupOrAttrs(existing []groupOrAttrs, next groupOrAttrs) []groupOrAttrs {
	result := make([]groupOrAttrs, len(existing)+1)
	copy(result, existing)
	result[len(existing)] = next
	return result
}

func copySlogAttrs(attrs []slog.Attr) []slog.Attr {
	copied := make([]slog.Attr, len(attrs))
	copy(copied, attrs)
	return copied
}

func (handler *slogHandler) collectFields(record slog.Record) []Field {
	recordAttrs := collectRecordAttrs(record)
	active := trimTrailingEmptyGroups(handler.groupsOrAttrs, len(recordAttrs) == 0)
	materialized := materializeGroupAttrs(active, recordAttrs)

	fields := make([]Field, 0, len(materialized)+1)
	for _, attr := range materialized {
		fields = appendFieldsFromAttr(fields, attr)
	}
	if handler.addSource {
		fields = appendSourceField(fields, record.PC, handler.logger.config.projectRoot)
	}
	return fields
}

func collectRecordAttrs(record slog.Record) []slog.Attr {
	if record.NumAttrs() == 0 {
		return nil
	}
	attrs := make([]slog.Attr, 0, record.NumAttrs())
	record.Attrs(func(attr slog.Attr) bool {
		attrs = append(attrs, attr)
		return true
	})
	return attrs
}

func trimTrailingEmptyGroups(items []groupOrAttrs, recordHasNoAttrs bool) []groupOrAttrs {
	if !recordHasNoAttrs {
		return items
	}
	trimmed := items
	for len(trimmed) > 0 && trimmed[len(trimmed)-1].group != "" {
		trimmed = trimmed[:len(trimmed)-1]
	}
	return trimmed
}

// materializeGroupAttrs turns interleaved WithGroup/WithAttrs state plus record
// attrs into a flat list of top-level slog attributes (groups nested inside).
func materializeGroupAttrs(items []groupOrAttrs, recordAttrs []slog.Attr) []slog.Attr {
	for index, item := range items {
		if item.group == "" {
			continue
		}
		prefix := attrsBeforeIndex(items, index)
		inner := materializeGroupAttrs(items[index+1:], recordAttrs)
		if len(inner) == 0 {
			return prefix
		}
		return append(prefix, slog.Attr{Key: item.group, Value: slog.GroupValue(inner...)})
	}
	return appendAttrsFromItems(items, recordAttrs)
}

func attrsBeforeIndex(items []groupOrAttrs, index int) []slog.Attr {
	var prefix []slog.Attr
	for _, item := range items[:index] {
		prefix = append(prefix, item.attrs...)
	}
	return prefix
}

func appendAttrsFromItems(items []groupOrAttrs, recordAttrs []slog.Attr) []slog.Attr {
	var result []slog.Attr
	for _, item := range items {
		result = append(result, item.attrs...)
	}
	return append(result, recordAttrs...)
}

func appendFieldsFromAttr(fields []Field, attr slog.Attr) []Field {
	attr.Value = attr.Value.Resolve()
	if attr.Equal(slog.Attr{}) {
		return fields
	}
	if attr.Value.Kind() != slog.KindGroup {
		return append(fields, attrToField(attr))
	}

	groupAttrs := attr.Value.Group()
	if len(groupAttrs) == 0 {
		return fields
	}
	if attr.Key == "" {
		for _, nested := range groupAttrs {
			fields = appendFieldsFromAttr(fields, nested)
		}
		return fields
	}

	nestedMap := groupAttrsToMap(groupAttrs)
	if len(nestedMap) == 0 {
		return fields
	}
	return append(fields, Any(attr.Key, nestedMap))
}

func groupAttrsToMap(attrs []slog.Attr) map[string]any {
	result := make(map[string]any, len(attrs))
	for _, attr := range attrs {
		attr.Value = attr.Value.Resolve()
		if attr.Equal(slog.Attr{}) {
			continue
		}
		if attr.Value.Kind() == slog.KindGroup {
			mergeGroupIntoMap(result, attr)
			continue
		}
		result[attr.Key] = slogValueToAny(attr.Value)
	}
	return result
}

func mergeGroupIntoMap(result map[string]any, attr slog.Attr) {
	groupAttrs := attr.Value.Group()
	if len(groupAttrs) == 0 {
		return
	}
	nested := groupAttrsToMap(groupAttrs)
	if len(nested) == 0 {
		return
	}
	if attr.Key == "" {
		for key, value := range nested {
			result[key] = value
		}
		return
	}
	result[attr.Key] = nested
}

func attrToField(attr slog.Attr) Field {
	switch attr.Value.Kind() {
	case slog.KindString:
		return String(attr.Key, attr.Value.String())
	case slog.KindInt64:
		return Int64(attr.Key, attr.Value.Int64())
	case slog.KindUint64:
		return Uint64(attr.Key, attr.Value.Uint64())
	case slog.KindFloat64:
		return Float64(attr.Key, attr.Value.Float64())
	case slog.KindBool:
		return Bool(attr.Key, attr.Value.Bool())
	case slog.KindDuration:
		return Duration(attr.Key, attr.Value.Duration())
	case slog.KindTime:
		return Time(attr.Key, attr.Value.Time())
	case slog.KindAny:
		return anyAttrToField(attr.Key, attr.Value.Any())
	default:
		return Any(attr.Key, slogValueToAny(attr.Value))
	}
}

func anyAttrToField(key string, value any) Field {
	if err, ok := value.(error); ok {
		return NamedErr(key, err)
	}
	return Any(key, value)
}

func slogValueToAny(value slog.Value) any {
	switch value.Kind() {
	case slog.KindString:
		return value.String()
	case slog.KindInt64:
		return value.Int64()
	case slog.KindUint64:
		return value.Uint64()
	case slog.KindFloat64:
		return value.Float64()
	case slog.KindBool:
		return value.Bool()
	case slog.KindDuration:
		return value.Duration()
	case slog.KindTime:
		return value.Time()
	case slog.KindGroup:
		return groupAttrsToMap(value.Group())
	default:
		return value.Any()
	}
}

func appendSourceField(fields []Field, programCounter uintptr, projectRoot string) []Field {
	if programCounter == 0 {
		return fields
	}
	frames := runtime.CallersFrames([]uintptr{programCounter})
	frame, _ := frames.Next()
	source := map[string]any{
		slogSourceFileKey:     trimProjectRoot(frame.File, projectRoot),
		slogSourceLineKey:     frame.Line,
		slogSourceFunctionKey: frame.Function,
	}
	return append(fields, Any(slog.SourceKey, source))
}

func levelFromSlog(level slog.Level) Level {
	switch {
	case level >= slog.LevelError:
		return ErrorLevel
	case level >= slog.LevelWarn:
		return WarnLevel
	case level >= slog.LevelInfo:
		return InfoLevel
	default:
		return DebugLevel
	}
}
