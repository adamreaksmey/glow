package http

import (
	"net/http"
	"strings"
)

const (
	defaultContextName    = "HTTP"
	defaultBodyLimitBytes = 4 * 1024
)

// Field keys emitted by the middleware. Stable for filters and assertions.
const (
	FieldMethod       = "method"
	FieldPath         = "path"
	FieldStatus       = "status"
	FieldLatency      = "latency"
	FieldRequestBody  = "request_body"
	FieldResponseBody = "response_body"
)

// Option configures request-logging middleware.
type Option func(*Config)

// Config holds resolved middleware settings.
// Framework adapters may build a Config with [NewConfig] and call [Complete].
type Config struct {
	skip             func(*http.Request) bool
	bodyLimit        int64
	captureRequest   bool
	captureResponse  bool
	bodyContentTypes []string
	sensitiveHeaders map[string]struct{}
	logHeaders       []string
	contextName      string
	repanic          bool
	redactBodies     bool
}

// NewConfig applies options on top of defaults.
func NewConfig(options ...Option) Config {
	config := Config{
		bodyLimit:        defaultBodyLimitBytes,
		bodyContentTypes: defaultBodyContentTypes(),
		sensitiveHeaders: sensitiveHeaderSet(defaultSensitiveHeaders()),
		contextName:      defaultContextName,
		redactBodies:     true,
	}
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	if config.bodyLimit <= 0 {
		config.bodyLimit = defaultBodyLimitBytes
	}
	if len(config.bodyContentTypes) == 0 {
		config.bodyContentTypes = defaultBodyContentTypes()
	}
	if len(config.sensitiveHeaders) == 0 {
		config.sensitiveHeaders = sensitiveHeaderSet(defaultSensitiveHeaders())
	}
	return config
}

// WithSkip ignores requests for which skip returns true.
func WithSkip(skip func(*http.Request) bool) Option {
	return func(config *Config) {
		config.skip = skip
	}
}

// WithSkipPaths skips exact URL paths (for example "/healthz").
func WithSkipPaths(paths ...string) Option {
	skipped := make(map[string]struct{}, len(paths))
	for _, path := range paths {
		skipped[path] = struct{}{}
	}
	return WithSkip(func(request *http.Request) bool {
		if request == nil || request.URL == nil {
			return false
		}
		_, found := skipped[request.URL.Path]
		return found
	})
}

// WithBodyLimit sets the maximum number of body bytes captured per direction.
// Values <= 0 restore the default (4 KiB).
func WithBodyLimit(limit int64) Option {
	return func(config *Config) {
		config.bodyLimit = limit
	}
}

// WithRequestBody enables capturing the request body when its Content-Type is
// allowed (see [WithBodyContentTypes]).
func WithRequestBody(enabled bool) Option {
	return func(config *Config) {
		config.captureRequest = enabled
	}
}

// WithResponseBody enables capturing the response body when Content-Type is
// allowed.
func WithResponseBody(enabled bool) Option {
	return func(config *Config) {
		config.captureResponse = enabled
	}
}

// WithBodyContentTypes replaces the allowlist of Content-Types eligible for
// body capture. Matching is exact on the media type (parameters like
// "; charset=utf-8" are ignored) and case-insensitive.
func WithBodyContentTypes(contentTypes ...string) Option {
	return func(config *Config) {
		config.bodyContentTypes = append([]string(nil), contentTypes...)
	}
}

// WithSensitiveHeaders replaces the header denylist whose values are redacted
// when logged. Comparison is case-insensitive.
func WithSensitiveHeaders(headers ...string) Option {
	return func(config *Config) {
		config.sensitiveHeaders = sensitiveHeaderSet(headers)
	}
}

// WithHeaders selects request headers to include as fields. Sensitive header
// values are always redacted.
func WithHeaders(headers ...string) Option {
	return func(config *Config) {
		config.logHeaders = append([]string(nil), headers...)
	}
}

// WithContext sets the Glow context label for request logs (default "HTTP").
func WithContext(name string) Option {
	return func(config *Config) {
		config.contextName = strings.TrimSpace(name)
	}
}

// WithRepanic controls whether a recovered panic is re-thrown after logging.
// Plain net/http middleware defaults to false and answers 500 when possible.
// Framework adapters that rely on their own recovery middleware should enable
// repanic.
func WithRepanic(enabled bool) Option {
	return func(config *Config) {
		config.repanic = enabled
	}
}

// WithRedactBodies controls whether captured bodies are logged as [glow.Sensitive]
// fields (default true). Disable only in trusted local debugging.
func WithRedactBodies(enabled bool) Option {
	return func(config *Config) {
		config.redactBodies = enabled
	}
}

// Repanic reports whether recovered panics are re-thrown after logging.
func (config Config) Repanic() bool {
	return config.repanic
}

// DefaultSensitiveHeaders returns the built-in header denylist.
func DefaultSensitiveHeaders() []string {
	return defaultSensitiveHeaders()
}

func defaultSensitiveHeaders() []string {
	return []string{
		"Authorization",
		"Proxy-Authorization",
		"Cookie",
		"Set-Cookie",
		"X-API-Key",
		"X-Api-Key",
		"X-Auth-Token",
		"X-Access-Token",
	}
}

func defaultBodyContentTypes() []string {
	return []string{
		"application/json",
		"application/xml",
		"text/plain",
		"text/xml",
		"application/x-www-form-urlencoded",
	}
}

func sensitiveHeaderSet(headers []string) map[string]struct{} {
	set := make(map[string]struct{}, len(headers))
	for _, header := range headers {
		canonical := http.CanonicalHeaderKey(header)
		if canonical == "" {
			continue
		}
		set[canonical] = struct{}{}
	}
	return set
}
