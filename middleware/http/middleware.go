package http

import (
	"net/http"
	"time"

	"github.com/adamreaksmey/glow"
)

// Middleware returns net/http middleware that logs each request through logger.
//
// Status capture is panic-safe: a recovered panic is logged as status 500. By
// default the panic is not re-thrown and the middleware writes 500 when the
// handler has not already written a response. Use [WithRepanic] when an outer
// recovery middleware should handle the panic.
func Middleware(logger *glow.Logger, options ...Option) func(http.Handler) http.Handler {
	config := NewConfig(options...)
	return func(next http.Handler) http.Handler {
		if next == nil {
			next = http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
				http.Error(writer, http.StatusText(http.StatusNotFound), http.StatusNotFound)
			})
		}
		return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			serveLogged(logger, config, next, writer, request)
		})
	}
}

func serveLogged(
	logger *glow.Logger,
	config Config,
	next http.Handler,
	writer http.ResponseWriter,
	request *http.Request,
) {
	if config.ShouldSkip(request) {
		next.ServeHTTP(writer, request)
		return
	}

	requestBody := config.SniffRequestBody(request)
	// Response Content-Type is unknown until the handler writes; capture bytes
	// when enabled and decide at log time whether the type is allowed.
	tracker := newStatusWriter(writer, config.captureResponse, config.bodyLimit)
	started := time.Now()

	defer func() {
		recovered := recover()
		if recovered != nil {
			if !tracker.wroteHeader {
				http.Error(tracker, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
			}
			if tracker.status < http.StatusInternalServerError {
				tracker.status = http.StatusInternalServerError
			}
		}
		logFinished(logger, config, request, tracker, requestBody, time.Since(started))
		if recovered != nil && config.repanic {
			panic(recovered)
		}
	}()

	next.ServeHTTP(tracker, request)
}

func logFinished(
	logger *glow.Logger,
	config Config,
	request *http.Request,
	tracker *statusWriter,
	requestBody string,
	latency time.Duration,
) {
	method := http.MethodGet
	path := "/"
	var header http.Header
	if request != nil {
		method = request.Method
		if request.URL != nil {
			path = request.URL.Path
		}
		header = request.Header
	}

	responseBody := ""
	if config.captureResponse {
		responseType := tracker.Header().Get(contentTypeHeader)
		if responseType == "" || config.AllowsBodyContentType(responseType) {
			responseBody = tracker.Body()
		}
	}

	Complete(logger, config, Info{
		Method:       method,
		Path:         path,
		Status:       tracker.Status(),
		Latency:      latency,
		RequestBody:  requestBody,
		ResponseBody: responseBody,
		HeaderFields: config.HeaderFields(header),
	})
}

// PathFromRequest returns the request URL path, or "/" when unavailable.
func PathFromRequest(request *http.Request) string {
	if request == nil || request.URL == nil {
		return "/"
	}
	return request.URL.Path
}
