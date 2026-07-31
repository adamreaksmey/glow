package http

import (
	"bufio"
	"net"
	"net/http"
)

const defaultOKStatus = http.StatusOK

// statusWriter captures the response status and optionally tees the body.
type statusWriter struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
	capture     *captureBuffer
	captureOn   bool
}

func newStatusWriter(writer http.ResponseWriter, captureBody bool, limit int64) *statusWriter {
	wrapped := &statusWriter{
		ResponseWriter: writer,
		status:         defaultOKStatus,
		captureOn:      captureBody,
	}
	if captureBody {
		wrapped.capture = newCaptureBuffer(limit)
	}
	return wrapped
}

func (writer *statusWriter) WriteHeader(statusCode int) {
	if writer.wroteHeader {
		return
	}
	writer.status = statusCode
	writer.wroteHeader = true
	writer.ResponseWriter.WriteHeader(statusCode)
}

func (writer *statusWriter) Write(payload []byte) (int, error) {
	if !writer.wroteHeader {
		writer.WriteHeader(defaultOKStatus)
	}
	if writer.captureOn {
		writer.capture.Write(payload)
	}
	return writer.ResponseWriter.Write(payload)
}

func (writer *statusWriter) Status() int {
	return writer.status
}

func (writer *statusWriter) Body() string {
	if writer.capture == nil {
		return ""
	}
	return writer.capture.String()
}

func (writer *statusWriter) Unwrap() http.ResponseWriter {
	return writer.ResponseWriter
}

func (writer *statusWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	hijacker, ok := writer.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, http.ErrNotSupported
	}
	return hijacker.Hijack()
}

func (writer *statusWriter) Flush() {
	flusher, ok := writer.ResponseWriter.(http.Flusher)
	if !ok {
		return
	}
	flusher.Flush()
}

func (writer *statusWriter) Push(target string, opts *http.PushOptions) error {
	pusher, ok := writer.ResponseWriter.(http.Pusher)
	if !ok {
		return http.ErrNotSupported
	}
	return pusher.Push(target, opts)
}
