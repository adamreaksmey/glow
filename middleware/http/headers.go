package http

import (
	"net/http"
	"strings"
)

const (
	contentTypeHeader = "Content-Type"
	headerFieldPrefix = "header."
)

// IsSensitiveHeader reports whether name is on the denylist.
func (config Config) IsSensitiveHeader(name string) bool {
	_, found := config.sensitiveHeaders[http.CanonicalHeaderKey(name)]
	return found
}

// AllowsBodyContentType reports whether contentType may be captured.
func (config Config) AllowsBodyContentType(contentType string) bool {
	mediaType := mediaTypeOnly(contentType)
	if mediaType == "" {
		return false
	}
	for _, allowed := range config.bodyContentTypes {
		if mediaType == strings.ToLower(strings.TrimSpace(allowed)) {
			return true
		}
	}
	return false
}

// HeaderField is a request header prepared for logging.
type HeaderField struct {
	Key       string
	Value     string
	Sensitive bool
}

// HeaderFields builds log fields for configured request headers.
// Sensitive values use [glow.Sensitive]; others use [glow.String].
func (config Config) HeaderFields(header http.Header) []HeaderField {
	if len(config.logHeaders) == 0 || header == nil {
		return nil
	}
	fields := make([]HeaderField, 0, len(config.logHeaders))
	for _, name := range config.logHeaders {
		canonical := http.CanonicalHeaderKey(name)
		values := header.Values(canonical)
		if len(values) == 0 {
			continue
		}
		fields = append(fields, HeaderField{
			Key:       headerFieldPrefix + strings.ToLower(canonical),
			Value:     strings.Join(values, ", "),
			Sensitive: config.IsSensitiveHeader(canonical),
		})
	}
	return fields
}

func mediaTypeOnly(contentType string) string {
	mediaType, _, _ := strings.Cut(contentType, ";")
	return strings.ToLower(strings.TrimSpace(mediaType))
}

// ShouldSkip reports whether the request should bypass logging.
func (config Config) ShouldSkip(request *http.Request) bool {
	return config.skip != nil && request != nil && config.skip(request)
}

// SniffRequestBody reads a limited request body for logging when capture is
// enabled and the Content-Type is allowed, restoring the body for handlers.
func (config Config) SniffRequestBody(request *http.Request) string {
	return config.sniffRequestBody(request)
}

func (config Config) sniffRequestBody(request *http.Request) string {
	if !config.captureRequest || request == nil || request.Body == nil {
		return ""
	}
	if !config.AllowsBodyContentType(request.Header.Get(contentTypeHeader)) {
		return ""
	}
	content, restored := readLimitedBody(request.Body, config.bodyLimit)
	request.Body = restored
	return content
}
