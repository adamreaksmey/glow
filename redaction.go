package glow

// RedactedValue is the placeholder emitted for [Sensitive] fields when
// redaction is active (the default).
const RedactedValue = "[REDACTED]"

// resolveSensitiveValue returns the display value for a sensitive field.
// Redaction is the default; showSensitive must be set deliberately via
// [WithUnsafeShowSensitive] or a handler's AllowUnsafeSensitiveValues.
func resolveSensitiveValue(field Field, showSensitive bool) string {
	if showSensitive {
		return field.String
	}
	return RedactedValue
}

// redactFields replaces sensitive field values in place for a copied slice
// when redaction is enabled. The original field Kind stays [FieldKindSensitive]
// so handlers can still recognize sensitive keys.
func redactFields(fields []Field, showSensitive bool) []Field {
	if showSensitive || len(fields) == 0 {
		return fields
	}
	redacted := make([]Field, len(fields))
	copy(redacted, fields)
	for index := range redacted {
		if redacted[index].Kind != FieldKindSensitive {
			continue
		}
		redacted[index].String = RedactedValue
	}
	return redacted
}
