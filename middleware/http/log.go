package http

import (
	"fmt"
	"time"

	"github.com/adamreaksmey/glow"
)

// Info describes a completed HTTP request for logging.
type Info struct {
	Method       string
	Path         string
	Status       int
	Latency      time.Duration
	RequestBody  string
	ResponseBody string
	HeaderFields []HeaderField
}

// LevelForStatus maps an HTTP status to a Glow level.
// 5xx → Error, 4xx → Warn, everything else → Info.
func LevelForStatus(status int) glow.Level {
	switch {
	case status >= 500:
		return glow.ErrorLevel
	case status >= 400:
		return glow.WarnLevel
	default:
		return glow.InfoLevel
	}
}

// Complete emits a structured request log for info using config.
func Complete(logger *glow.Logger, config Config, info Info) {
	if logger == nil {
		return
	}
	requestLogger := logger
	if config.contextName != "" {
		requestLogger = logger.Context(config.contextName)
	}
	fields := buildFields(config, info)
	message := fmt.Sprintf("%s %s", info.Method, info.Path)
	level := LevelForStatus(info.Status)
	switch level {
	case glow.ErrorLevel:
		requestLogger.Error(message, fields...)
	case glow.WarnLevel:
		requestLogger.Warn(message, fields...)
	default:
		requestLogger.Info(message, fields...)
	}
}

func buildFields(config Config, info Info) []glow.Field {
	fields := []glow.Field{
		glow.String(FieldMethod, info.Method),
		glow.String(FieldPath, info.Path),
		glow.Int(FieldStatus, info.Status),
		glow.Duration(FieldLatency, info.Latency),
	}
	fields = appendBodyField(fields, FieldRequestBody, info.RequestBody, config.redactBodies)
	fields = appendBodyField(fields, FieldResponseBody, info.ResponseBody, config.redactBodies)
	for _, pair := range info.HeaderFields {
		if pair.Sensitive {
			fields = append(fields, glow.Sensitive(pair.Key, pair.Value))
			continue
		}
		fields = append(fields, glow.String(pair.Key, pair.Value))
	}
	return fields
}

func appendBodyField(fields []glow.Field, key, body string, redact bool) []glow.Field {
	if body == "" {
		return fields
	}
	if redact {
		return append(fields, glow.Sensitive(key, body))
	}
	return append(fields, glow.String(key, body))
}
