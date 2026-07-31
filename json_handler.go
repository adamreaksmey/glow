package glow

import (
	"bytes"
	"encoding/json"
	"io"
	"strconv"
	"time"
)

const (
	jsonTimestampLayout  = time.RFC3339Nano
	jsonObjectOpen       = '{'
	jsonObjectClose      = '}'
	jsonColon            = ':'
	jsonComma            = ','
	jsonNullLiteral      = "null"
	jsonTrueLiteral      = "true"
	jsonFalseLiteral     = "false"
	unencodableValue     = "<unencodable>"
	jsonErrorMessageKey  = "message"
	jsonErrorReasonKey   = "reason"
	jsonErrorChainKey    = "chain"
	jsonErrorLocationKey = "location"
	jsonErrorStackKey    = "stack"
)

// JSONHandler writes deterministic, machine-readable JSON log lines.
// Output never includes ANSI styling. Metadata keys use stable names and
// order; user fields follow call order with typed JSON values.
type JSONHandler struct {
	writer              io.Writer
	minLevel            Level
	unsafeShowSensitive bool
	errorStacks         bool
}

var _ Handler = (*JSONHandler)(nil)

// NewJSONHandler constructs a JSON handler writing one object per line.
func NewJSONHandler(writer io.Writer) *JSONHandler {
	if writer == nil {
		writer = io.Discard
	}
	return &JSONHandler{
		writer:   writer,
		minLevel: DebugLevel,
	}
}

// AllowUnsafeSensitiveValues disables redaction for [Sensitive] fields handled
// by this handler. Intentionally conspicuous; prefer the default redaction.
func (handler *JSONHandler) AllowUnsafeSensitiveValues() *JSONHandler {
	handler.unsafeShowSensitive = true
	return handler
}

// SetErrorStacks enables stack output for error fields when available.
func (handler *JSONHandler) SetErrorStacks(enabled bool) *JSONHandler {
	handler.errorStacks = enabled
	return handler
}

// SetMinLevel sets the minimum severity this handler accepts.
// Entries below the minimum are skipped by [JSONHandler.Enabled].
func (handler *JSONHandler) SetMinLevel(level Level) *JSONHandler {
	handler.minLevel = level
	return handler
}

// Enabled reports whether the handler accepts entries at level.
func (handler *JSONHandler) Enabled(level Level) bool {
	if handler == nil {
		return false
	}
	return handler.minLevel.Enabled(level)
}

// Handle encodes the entry as a single JSON object followed by a newline.
func (handler *JSONHandler) Handle(entry Entry) error {
	if handler == nil || handler.writer == nil {
		return nil
	}
	payload, err := encodeEntryJSON(entry, jsonEncodeOptions{
		unsafeShowSensitive: handler.unsafeShowSensitive,
		errorStacks:         handler.errorStacks,
	})
	if err != nil {
		return err
	}
	_, err = handler.writer.Write(payload)
	return err
}

type jsonEncodeOptions struct {
	unsafeShowSensitive bool
	errorStacks         bool
}

func encodeEntryJSON(entry Entry, options jsonEncodeOptions) ([]byte, error) {
	var buffer bytes.Buffer
	buffer.WriteByte(jsonObjectOpen)

	if err := writeJSONMetadata(&buffer, entry); err != nil {
		return nil, err
	}
	if err := writeJSONFields(&buffer, entry.Fields, options); err != nil {
		return nil, err
	}

	buffer.WriteByte(jsonObjectClose)
	buffer.WriteByte('\n')
	return buffer.Bytes(), nil
}

func writeJSONMetadata(buffer *bytes.Buffer, entry Entry) error {
	needsComma := false
	if !entry.Time.IsZero() {
		if err := writeJSONKeyedString(buffer, ReservedKeyTimestamp, entry.Time.Format(jsonTimestampLayout), false); err != nil {
			return err
		}
		needsComma = true
	}
	if err := writeJSONKeyedString(buffer, ReservedKeyLevel, entry.Level.String(), needsComma); err != nil {
		return err
	}
	if err := writeJSONKeyedString(buffer, ReservedKeyService, entry.Service, true); err != nil {
		return err
	}
	if err := writeJSONKeyedInt(buffer, ReservedKeyPID, entry.PID, true); err != nil {
		return err
	}
	if entry.Context != "" {
		if err := writeJSONKeyedString(buffer, ReservedKeyContext, entry.Context, true); err != nil {
			return err
		}
	}
	if entry.Caller != "" {
		if err := writeJSONKeyedString(buffer, ReservedKeyCaller, entry.Caller, true); err != nil {
			return err
		}
	}
	return writeJSONKeyedString(buffer, ReservedKeyMessage, entry.Message, true)
}

func writeJSONFields(buffer *bytes.Buffer, fields []Field, options jsonEncodeOptions) error {
	for _, field := range fields {
		if !field.IsValid() || field.Kind == FieldKindCaller {
			continue
		}
		if err := writeJSONField(buffer, field, options); err != nil {
			return err
		}
	}
	return nil
}

func writeJSONField(buffer *bytes.Buffer, field Field, options jsonEncodeOptions) error {
	buffer.WriteByte(jsonComma)
	if err := writeJSONKey(buffer, field.Key); err != nil {
		return err
	}
	buffer.WriteByte(jsonColon)
	return writeJSONFieldValue(buffer, field, options)
}

func writeJSONFieldValue(buffer *bytes.Buffer, field Field, options jsonEncodeOptions) error {
	switch field.Kind {
	case FieldKindString:
		return writeJSONStringValue(buffer, field.String)
	case FieldKindSensitive:
		return writeJSONStringValue(buffer, resolveSensitiveValue(field, options.unsafeShowSensitive))
	case FieldKindInt, FieldKindInt64:
		buffer.WriteString(strconv.FormatInt(field.Integer, 10))
		return nil
	case FieldKindUint64:
		buffer.WriteString(strconv.FormatUint(field.Unsigned, 10))
		return nil
	case FieldKindFloat64:
		return writeJSONFloat(buffer, field.Float)
	case FieldKindBool:
		writeJSONBool(buffer, field.Boolean)
		return nil
	case FieldKindDuration:
		return writeJSONStringValue(buffer, time.Duration(field.Integer).String())
	case FieldKindTime:
		return writeJSONTimeValue(buffer, field.Interface)
	case FieldKindError:
		return writeJSONErrorValue(buffer, field.ErrorValue(), options)
	case FieldKindAny:
		return writeJSONAnyValue(buffer, field.Interface)
	default:
		buffer.WriteString(jsonNullLiteral)
		return nil
	}
}

func writeJSONKeyedString(buffer *bytes.Buffer, key, value string, leadingComma bool) error {
	if leadingComma {
		buffer.WriteByte(jsonComma)
	}
	if err := writeJSONKey(buffer, key); err != nil {
		return err
	}
	buffer.WriteByte(jsonColon)
	return writeJSONStringValue(buffer, value)
}

func writeJSONKeyedInt(buffer *bytes.Buffer, key string, value int, leadingComma bool) error {
	if leadingComma {
		buffer.WriteByte(jsonComma)
	}
	if err := writeJSONKey(buffer, key); err != nil {
		return err
	}
	buffer.WriteByte(jsonColon)
	buffer.WriteString(strconv.Itoa(value))
	return nil
}

func writeJSONKey(buffer *bytes.Buffer, key string) error {
	return writeJSONStringValue(buffer, key)
}

func writeJSONStringValue(buffer *bytes.Buffer, value string) error {
	encoded, err := json.Marshal(value)
	if err != nil {
		return err
	}
	buffer.Write(encoded)
	return nil
}

func writeJSONBool(buffer *bytes.Buffer, value bool) {
	if value {
		buffer.WriteString(jsonTrueLiteral)
		return
	}
	buffer.WriteString(jsonFalseLiteral)
}

func writeJSONFloat(buffer *bytes.Buffer, value float64) error {
	encoded, err := json.Marshal(value)
	if err != nil {
		// NaN/Inf are not valid JSON numbers; emit null rather than failing the line.
		buffer.WriteString(jsonNullLiteral)
		return nil
	}
	buffer.Write(encoded)
	return nil
}

func writeJSONTimeValue(buffer *bytes.Buffer, value any) error {
	timestamp, ok := value.(time.Time)
	if !ok {
		buffer.WriteString(jsonNullLiteral)
		return nil
	}
	return writeJSONStringValue(buffer, timestamp.Format(jsonTimestampLayout))
}

func writeJSONErrorValue(buffer *bytes.Buffer, err error, options jsonEncodeOptions) error {
	if err == nil {
		buffer.WriteString(jsonNullLiteral)
		return nil
	}
	detail := RenderError(err, ErrorRenderOptions{IncludeStack: options.errorStacks})
	return writeJSONErrorDetail(buffer, detail)
}

func writeJSONErrorDetail(buffer *bytes.Buffer, detail ErrorDetail) error {
	buffer.WriteByte(jsonObjectOpen)
	if err := writeJSONKeyedString(buffer, jsonErrorMessageKey, detail.Message, false); err != nil {
		return err
	}
	if detail.Reason != "" {
		if err := writeJSONKeyedString(buffer, jsonErrorReasonKey, detail.Reason, true); err != nil {
			return err
		}
	}
	if len(detail.Chain) > 0 {
		if err := writeJSONStringSlice(buffer, jsonErrorChainKey, detail.Chain); err != nil {
			return err
		}
	}
	if detail.Location != "" {
		if err := writeJSONKeyedString(buffer, jsonErrorLocationKey, detail.Location, true); err != nil {
			return err
		}
	}
	if detail.Stack != "" {
		if err := writeJSONKeyedString(buffer, jsonErrorStackKey, detail.Stack, true); err != nil {
			return err
		}
	}
	buffer.WriteByte(jsonObjectClose)
	return nil
}

func writeJSONStringSlice(buffer *bytes.Buffer, key string, values []string) error {
	buffer.WriteByte(jsonComma)
	if err := writeJSONKey(buffer, key); err != nil {
		return err
	}
	buffer.WriteByte(jsonColon)
	encoded, err := json.Marshal(values)
	if err != nil {
		return err
	}
	buffer.Write(encoded)
	return nil
}

func writeJSONAnyValue(buffer *bytes.Buffer, value any) error {
	encoded, err := json.Marshal(value)
	if err != nil {
		return writeJSONStringValue(buffer, unencodableValue)
	}
	buffer.Write(encoded)
	return nil
}
