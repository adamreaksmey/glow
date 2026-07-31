package glow

import (
	"fmt"
	"time"
)

// FieldKind identifies the typed payload stored in a Field.
type FieldKind uint8

// Supported typed field kinds. Native constructors never use reflection.
const (
	FieldKindInvalid FieldKind = iota
	FieldKindString
	FieldKindInt
	FieldKindInt64
	FieldKindUint64
	FieldKindFloat64
	FieldKindBool
	FieldKindDuration
	FieldKindTime
	FieldKindError
	FieldKindSensitive
	FieldKindCaller
	FieldKindAny
)

// Field is an ordered, typed key/value pair attached to a log entry or logger.
// Fields are values; copying a Field does not share mutable state.
type Field struct {
	Key       string
	Kind      FieldKind
	Integer   int64
	Unsigned  uint64
	Float     float64
	String    string
	Boolean   bool
	Interface any
}

// String constructs a string field.
func String(key, value string) Field {
	return Field{Key: key, Kind: FieldKindString, String: value}
}

// Int constructs a signed integer field.
func Int(key string, value int) Field {
	return Field{Key: key, Kind: FieldKindInt, Integer: int64(value)}
}

// Int64 constructs an int64 field.
func Int64(key string, value int64) Field {
	return Field{Key: key, Kind: FieldKindInt64, Integer: value}
}

// Uint64 constructs a uint64 field.
func Uint64(key string, value uint64) Field {
	return Field{Key: key, Kind: FieldKindUint64, Unsigned: value}
}

// Float64 constructs a float64 field.
func Float64(key string, value float64) Field {
	return Field{Key: key, Kind: FieldKindFloat64, Float: value}
}

// Bool constructs a boolean field.
func Bool(key string, value bool) Field {
	return Field{Key: key, Kind: FieldKindBool, Boolean: value}
}

// Duration constructs a time.Duration field.
func Duration(key string, value time.Duration) Field {
	return Field{Key: key, Kind: FieldKindDuration, Integer: int64(value)}
}

// Time constructs a time.Time field stored in Interface.
func Time(key string, value time.Time) Field {
	return Field{Key: key, Kind: FieldKindTime, Interface: value}
}

// Err constructs a first-class error field.
//
// A nil error returns a zero Field with Kind [FieldKindInvalid], which
// [MergeFields] and entry builders omit. Non-nil errors use key "error" unless
// a custom key is needed via [NamedErr].
func Err(err error) Field {
	return NamedErr(errorFieldKey, err)
}

// NamedErr constructs an error field with an explicit key.
// A nil error returns a zero Field that callers must treat as absent.
func NamedErr(key string, err error) Field {
	if err == nil {
		return Field{}
	}
	return Field{Key: key, Kind: FieldKindError, Interface: err}
}

// Sensitive marks a string value for redaction in every built-in handler.
// Redaction is enabled by default; opting out requires an explicit handler
// configuration that is intentionally conspicuous.
func Sensitive(key, value string) Field {
	return Field{Key: key, Kind: FieldKindSensitive, String: value}
}

// Caller requests capture of the call-site file and line.
// The key is ignored by handlers; caller metadata uses the reserved "caller"
// key. Prefer the zero-argument form at call sites.
func Caller() Field {
	return Field{Kind: FieldKindCaller, Key: callerFieldKey}
}

// Any stores an arbitrary value. Prefer typed constructors on hot paths;
// Any may require reflection in handlers and is not allocation-free.
func Any(key string, value any) Field {
	return Field{Key: key, Kind: FieldKindAny, Interface: value}
}

// IsValid reports whether the field carries a usable kind and key
// (or is a caller marker, which has a reserved key).
func (field Field) IsValid() bool {
	if field.Kind == FieldKindInvalid {
		return false
	}
	if field.Kind == FieldKindCaller {
		return true
	}
	return field.Key != ""
}

// ErrorValue returns the error payload when Kind is [FieldKindError].
func (field Field) ErrorValue() error {
	if field.Kind != FieldKindError {
		return nil
	}
	err, _ := field.Interface.(error)
	return err
}

// FormatValue renders a debug representation of the field value.
// [FieldKindSensitive] values are always shown as [RedactedValue] here so
// accidental debug printing cannot leak secrets; use the field's String
// only after an explicit unsafe override.
func (field Field) FormatValue() string {
	switch field.Kind {
	case FieldKindString:
		return field.String
	case FieldKindSensitive:
		return RedactedValue
	case FieldKindInt, FieldKindInt64:
		return fmt.Sprintf("%d", field.Integer)
	case FieldKindUint64:
		return fmt.Sprintf("%d", field.Unsigned)
	case FieldKindFloat64:
		return fmt.Sprintf("%v", field.Float)
	case FieldKindBool:
		return fmt.Sprintf("%t", field.Boolean)
	case FieldKindDuration:
		return time.Duration(field.Integer).String()
	case FieldKindTime:
		return formatTimeValue(field.Interface)
	case FieldKindError:
		return formatErrorValue(field.ErrorValue())
	case FieldKindCaller:
		return callerFieldKey
	case FieldKindAny:
		return fmt.Sprint(field.Interface)
	default:
		return ""
	}
}

func formatTimeValue(value any) string {
	timestamp, ok := value.(time.Time)
	if !ok {
		return ""
	}
	return timestamp.Format(time.RFC3339Nano)
}

func formatErrorValue(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

const (
	errorFieldKey  = "error"
	callerFieldKey = "caller"
)
