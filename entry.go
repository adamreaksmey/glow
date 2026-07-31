package glow

import "time"

// Reserved metadata field keys owned by Glow. User fields that collide with
// these keys are rewritten with the [ReservedKeyPrefix] by [MergeFields].
const (
	ReservedKeyTimestamp = "timestamp"
	ReservedKeyLevel     = "level"
	ReservedKeyMessage   = "message"
	ReservedKeyService   = "service"
	ReservedKeyContext   = "context"
	ReservedKeyPID       = "pid"
	ReservedKeyCaller    = "caller"

	// ReservedKeyPrefix is prepended to user field keys that collide with
	// reserved metadata keys (for example, "level" becomes "user.level").
	ReservedKeyPrefix = "user."
)

// ReservedFieldKeys lists every metadata key that user fields must not overwrite.
func ReservedFieldKeys() []string {
	return []string{
		ReservedKeyTimestamp,
		ReservedKeyLevel,
		ReservedKeyMessage,
		ReservedKeyService,
		ReservedKeyContext,
		ReservedKeyPID,
		ReservedKeyCaller,
	}
}

// Entry is the immutable unit of work passed through the logging pipeline.
// Handlers serialize Entries; changing a handler never changes call sites.
type Entry struct {
	Time    time.Time
	Level   Level
	Message string
	Service string
	Context string
	PID     int
	Caller  string
	Fields  []Field
}

// Clone returns a shallow copy of the entry with an independent Fields slice.
func (entry Entry) Clone() Entry {
	cloned := entry
	if entry.Fields == nil {
		return cloned
	}
	cloned.Fields = make([]Field, len(entry.Fields))
	copy(cloned.Fields, entry.Fields)
	return cloned
}

// MergeFields combines inherited and call-site fields under Glow's field
// contracts: invalid fields are dropped, reserved keys are prefixed, duplicate
// keys keep first-seen order with last-write-wins values, and call-site fields
// override inherited fields with the same key.
func MergeFields(inherited, callSite []Field) []Field {
	merged := make([]Field, 0, len(inherited)+len(callSite))
	indexByKey := make(map[string]int, len(inherited)+len(callSite))

	appendField := func(field Field) {
		if !field.IsValid() {
			return
		}
		normalized := normalizeFieldKey(field)
		if position, exists := indexByKey[normalized.Key]; exists {
			merged[position] = normalized
			return
		}
		indexByKey[normalized.Key] = len(merged)
		merged = append(merged, normalized)
	}

	for _, field := range inherited {
		appendField(field)
	}
	for _, field := range callSite {
		appendField(field)
	}
	return merged
}

func normalizeFieldKey(field Field) Field {
	if field.Kind == FieldKindCaller {
		field.Key = ReservedKeyCaller
		return field
	}
	if isReservedKey(field.Key) {
		field.Key = ReservedKeyPrefix + field.Key
	}
	return field
}

func isReservedKey(key string) bool {
	switch key {
	case ReservedKeyTimestamp, ReservedKeyLevel, ReservedKeyMessage,
		ReservedKeyService, ReservedKeyContext, ReservedKeyPID, ReservedKeyCaller:
		return true
	default:
		return false
	}
}
