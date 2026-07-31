package http

import (
	"bytes"
	"io"
)

// readLimitedBody consumes at most limit bytes from body and returns a
// replacement ReadCloser that replays the captured prefix plus any remainder.
func readLimitedBody(body io.ReadCloser, limit int64) (content string, restored io.ReadCloser) {
	if body == nil {
		return "", httpNoBody{}
	}
	if limit <= 0 {
		return "", body
	}
	limited := io.LimitReader(body, limit)
	captured, err := io.ReadAll(limited)
	if err != nil {
		_ = body.Close()
		return "", io.NopCloser(bytes.NewReader(captured))
	}
	remainder := io.MultiReader(bytes.NewReader(captured), body)
	return string(captured), &bodyReplay{Reader: remainder, closer: body}
}

type bodyReplay struct {
	io.Reader
	closer io.Closer
}

func (replay *bodyReplay) Close() error {
	if replay.closer == nil {
		return nil
	}
	return replay.closer.Close()
}

type httpNoBody struct{}

func (httpNoBody) Read([]byte) (int, error) { return 0, io.EOF }
func (httpNoBody) Close() error             { return nil }

// captureBuffer records up to limit bytes while still writing through.
type captureBuffer struct {
	limit   int64
	written int64
	buffer  bytes.Buffer
}

func newCaptureBuffer(limit int64) *captureBuffer {
	return &captureBuffer{limit: limit}
}

func (capture *captureBuffer) Write(payload []byte) {
	if capture == nil || capture.limit <= 0 {
		return
	}
	remaining := capture.limit - capture.written
	if remaining <= 0 {
		return
	}
	if int64(len(payload)) > remaining {
		payload = payload[:remaining]
	}
	_, _ = capture.buffer.Write(payload)
	capture.written += int64(len(payload))
}

func (capture *captureBuffer) String() string {
	if capture == nil {
		return ""
	}
	return capture.buffer.String()
}
