package glow

// Canonical field keys for distributed tracing metadata.
//
// These are ordinary user fields (not reserved metadata). Prefer [TraceID] and
// [SpanID] so keys stay consistent across call sites, HTTP middleware, and
// OpenTelemetry extraction.
const (
	FieldTraceID = "traceID"
	FieldSpanID  = "spanID"
)

// TraceID constructs a string field with key [FieldTraceID].
// An empty id is omitted (same contract as [Err](nil)).
func TraceID(id string) Field {
	if id == "" {
		return Field{}
	}
	return String(FieldTraceID, id)
}

// SpanID constructs a string field with key [FieldSpanID].
// An empty id is omitted (same contract as [Err](nil)).
func SpanID(id string) Field {
	if id == "" {
		return Field{}
	}
	return String(FieldSpanID, id)
}

// WithUnlessPresent returns a derived logger that adds fields only for keys
// that are not already inherited. Existing keys keep their values and first-seen
// positions. Call-site fields still override inherited values via [MergeFields].
//
// Use this when attaching defaults such as extracted OpenTelemetry IDs so
// explicit [TraceID]/[SpanID] values set earlier on the logger win.
func (logger *Logger) WithUnlessPresent(fields ...Field) *Logger {
	if logger == nil {
		return New().WithUnlessPresent(fields...)
	}
	additions := absentFields(logger.fields, fields)
	if len(additions) == 0 {
		return logger
	}
	return logger.With(additions...)
}

func absentFields(inherited, candidates []Field) []Field {
	if len(candidates) == 0 {
		return nil
	}
	present := make(map[string]struct{}, len(inherited))
	for _, field := range inherited {
		if !field.IsValid() {
			continue
		}
		key := normalizeFieldKey(field).Key
		present[key] = struct{}{}
	}
	additions := make([]Field, 0, len(candidates))
	for _, field := range candidates {
		if !field.IsValid() {
			continue
		}
		key := normalizeFieldKey(field).Key
		if _, exists := present[key]; exists {
			continue
		}
		present[key] = struct{}{}
		additions = append(additions, field)
	}
	return additions
}
