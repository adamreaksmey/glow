package glowtest

import (
	"fmt"
	"strings"
	"time"

	"github.com/adamreaksmey/glow"
)

// TestingT is the subset of testing.TB used by assertions.
// *testing.T and *testing.B satisfy this interface.
type TestingT interface {
	Helper()
	Fatalf(format string, args ...any)
}

const (
	failureHeader = "glowtest: captured entries:"
	emptyCapture  = "(none)"
)

// AssertEmpty fails if any entries were captured.
func (capture *Capture) AssertEmpty(testTB TestingT) {
	testTB.Helper()
	if capture.Len() == 0 {
		return
	}
	testTB.Fatalf("glowtest: expected no entries, got %d\n%s", capture.Len(), capture.formatEntries())
}

// AssertLen fails unless exactly want entries were captured.
func (capture *Capture) AssertLen(testTB TestingT, want int) {
	testTB.Helper()
	got := capture.Len()
	if got == want {
		return
	}
	testTB.Fatalf("glowtest: entry count: got %d want %d\n%s", got, want, capture.formatEntries())
}

// AssertContains fails unless at least one entry message contains substring.
func (capture *Capture) AssertContains(testTB TestingT, substring string) {
	testTB.Helper()
	for _, entry := range capture.Entries() {
		if strings.Contains(entry.Message, substring) {
			return
		}
	}
	testTB.Fatalf("glowtest: no message contains %q\n%s", substring, capture.formatEntries())
}

// AssertNotContains fails if any entry message contains substring.
func (capture *Capture) AssertNotContains(testTB TestingT, substring string) {
	testTB.Helper()
	for _, entry := range capture.Entries() {
		if !strings.Contains(entry.Message, substring) {
			continue
		}
		testTB.Fatalf(
			"glowtest: message %q unexpectedly contains %q\n%s",
			entry.Message,
			substring,
			capture.formatEntries(),
		)
	}
}

// AssertMessage fails unless at least one entry has exactly message.
func (capture *Capture) AssertMessage(testTB TestingT, message string) {
	testTB.Helper()
	for _, entry := range capture.Entries() {
		if entry.Message == message {
			return
		}
	}
	testTB.Fatalf("glowtest: no entry with message %q\n%s", message, capture.formatEntries())
}

// AssertLevel fails unless at least one entry was emitted at level.
func (capture *Capture) AssertLevel(testTB TestingT, level glow.Level) {
	testTB.Helper()
	for _, entry := range capture.Entries() {
		if entry.Level == level {
			return
		}
	}
	testTB.Fatalf("glowtest: no entry at level %s\n%s", level, capture.formatEntries())
}

// AssertContext fails unless at least one entry has the given context label.
func (capture *Capture) AssertContext(testTB TestingT, name string) {
	testTB.Helper()
	for _, entry := range capture.Entries() {
		if entry.Context == name {
			return
		}
	}
	testTB.Fatalf("glowtest: no entry with context %q\n%s", name, capture.formatEntries())
}

// AssertFieldEquals fails unless at least one entry has a field whose key
// matches and whose value equals want.
//
// Sensitive fields compare using their stored (typically redacted) String
// value and [glow.Field.FormatValue], so secrets do not appear in failure
// output unless the logger opted out of redaction.
func (capture *Capture) AssertFieldEquals(testTB TestingT, key string, want any) {
	testTB.Helper()
	for _, entry := range capture.Entries() {
		field, found := findField(entry.Fields, key)
		if !found {
			continue
		}
		if fieldValueEquals(field, want) {
			return
		}
	}
	testTB.Fatalf(
		"glowtest: no entry with field %q equal to %v\n%s",
		key,
		want,
		capture.formatEntries(),
	)
}

// AssertFieldMissing fails if any entry has a field with key.
func (capture *Capture) AssertFieldMissing(testTB TestingT, key string) {
	testTB.Helper()
	for _, entry := range capture.Entries() {
		if _, found := findField(entry.Fields, key); !found {
			continue
		}
		testTB.Fatalf(
			"glowtest: field %q unexpectedly present on message %q\n%s",
			key,
			entry.Message,
			capture.formatEntries(),
		)
	}
}

func findField(fields []glow.Field, key string) (glow.Field, bool) {
	for _, field := range fields {
		if field.Key == key {
			return field, true
		}
	}
	return glow.Field{}, false
}

func fieldValueEquals(field glow.Field, want any) bool {
	switch field.Kind {
	case glow.FieldKindString, glow.FieldKindSensitive:
		return stringEquals(field.String, want)
	case glow.FieldKindInt, glow.FieldKindInt64:
		return intEquals(field.Integer, want)
	case glow.FieldKindUint64:
		return uintEquals(field.Unsigned, want)
	case glow.FieldKindFloat64:
		return floatEquals(field.Float, want)
	case glow.FieldKindBool:
		return boolEquals(field.Boolean, want)
	case glow.FieldKindDuration:
		return durationEquals(time.Duration(field.Integer), want)
	case glow.FieldKindTime:
		return timeEquals(field.Interface, want)
	case glow.FieldKindError:
		return errorEquals(field.ErrorValue(), want)
	case glow.FieldKindAny:
		return anyEquals(field.Interface, want)
	default:
		return field.FormatValue() == fmt.Sprint(want)
	}
}

func anyEquals(got, want any) bool {
	if fmt.Sprint(got) == fmt.Sprint(want) {
		return true
	}
	switch want.(type) {
	case string, bool, int, int64, uint64, float64:
		return got == want
	default:
		return false
	}
}

func stringEquals(got string, want any) bool {
	wanted, ok := want.(string)
	return ok && got == wanted
}

func intEquals(got int64, want any) bool {
	switch value := want.(type) {
	case int:
		return got == int64(value)
	case int64:
		return got == value
	case int32:
		return got == int64(value)
	default:
		return false
	}
}

func uintEquals(got uint64, want any) bool {
	switch value := want.(type) {
	case uint64:
		return got == value
	case uint:
		return got == uint64(value)
	case int:
		return value >= 0 && got == uint64(value)
	default:
		return false
	}
}

func floatEquals(got float64, want any) bool {
	value, ok := want.(float64)
	return ok && got == value
}

func boolEquals(got bool, want any) bool {
	value, ok := want.(bool)
	return ok && got == value
}

func durationEquals(got time.Duration, want any) bool {
	value, ok := want.(time.Duration)
	return ok && got == value
}

func timeEquals(got any, want any) bool {
	gotTime, ok := got.(time.Time)
	if !ok {
		return false
	}
	wantTime, ok := want.(time.Time)
	return ok && gotTime.Equal(wantTime)
}

func errorEquals(got error, want any) bool {
	if got == nil {
		return want == nil
	}
	switch value := want.(type) {
	case error:
		return got.Error() == value.Error()
	case string:
		return got.Error() == value
	default:
		return false
	}
}

func (capture *Capture) formatEntries() string {
	entries := capture.Entries()
	if len(entries) == 0 {
		return failureHeader + "\n  " + emptyCapture
	}
	var builder strings.Builder
	builder.WriteString(failureHeader)
	for index, entry := range entries {
		builder.WriteByte('\n')
		builder.WriteString(formatEntry(index, entry))
	}
	return builder.String()
}

func formatEntry(index int, entry glow.Entry) string {
	line := fmt.Sprintf("  [%d] %s", index, entry.Level)
	if entry.Context != "" {
		line += fmt.Sprintf(" [%s]", entry.Context)
	}
	line += " " + entry.Message
	if len(entry.Fields) == 0 {
		return line
	}
	parts := make([]string, 0, len(entry.Fields))
	for _, field := range entry.Fields {
		parts = append(parts, field.Key+"="+field.FormatValue())
	}
	return line + " {" + strings.Join(parts, ", ") + "}"
}
