// Package fiber provides Fiber middleware that logs requests with Glow.
//
//	app := fiber.New()
//	app.Use(glowfiber.Middleware(logger))
//
// Fiber uses fasthttp, so this adapter is implemented natively rather than
// wrapping net/http middleware. This module depends on github.com/gofiber/fiber/v2
// and is not imported by the core glow package.
package fiber

import (
	"bytes"
	"net/http"
	"time"

	"github.com/adamreaksmey/glow"
	glowhttp "github.com/adamreaksmey/glow/middleware/http"
	"github.com/gofiber/fiber/v2"
)

const internalServerError = 500

// Middleware returns Fiber middleware that logs each request through logger.
// Panics are logged as status 500 and re-thrown by default so Fiber's recover
// middleware can finish the response.
func Middleware(logger *glow.Logger, options ...glowhttp.Option) fiber.Handler {
	merged := append([]glowhttp.Option{glowhttp.WithRepanic(true)}, options...)
	config := glowhttp.NewConfig(merged...)
	return func(context *fiber.Ctx) error {
		return serveFiber(logger, config, context)
	}
}

func serveFiber(logger *glow.Logger, config glowhttp.Config, context *fiber.Ctx) (err error) {
	if context == nil {
		return nil
	}
	bridge := fiberHTTPRequest(context)
	if config.ShouldSkip(bridge) {
		return context.Next()
	}

	requestBody := sniffFiberBody(config, context)
	started := time.Now()

	defer func() {
		recovered := recover()
		status := context.Response().StatusCode()
		if recovered != nil {
			status = internalServerError
		}
		if err != nil && status < fiber.StatusBadRequest {
			status = internalServerError
		}
		path := context.Route().Path
		if path == "" {
			path = context.Path()
		}
		glowhttp.Complete(logger, config, glowhttp.Info{
			Method:       context.Method(),
			Path:         path,
			Status:       status,
			Latency:      time.Since(started),
			RequestBody:  requestBody,
			HeaderFields: config.HeaderFields(http.Header(context.GetReqHeaders())),
		})
		if recovered != nil && config.Repanic() {
			panic(recovered)
		}
	}()

	err = context.Next()
	return err
}

func fiberHTTPRequest(context *fiber.Ctx) *http.Request {
	request, err := http.NewRequest(context.Method(), context.OriginalURL(), nil)
	if err != nil {
		request = &http.Request{Method: context.Method()}
	}
	context.Request().Header.VisitAll(func(key, value []byte) {
		request.Header.Add(string(key), string(value))
	})
	return request
}

func sniffFiberBody(config glowhttp.Config, context *fiber.Ctx) string {
	bridge := fiberHTTPRequest(context)
	body := context.Body()
	if len(body) > 0 {
		bridge.Body = nopCloser{Reader: bytes.NewReader(body)}
		bridge.ContentLength = int64(len(body))
	}
	contentType := string(context.Request().Header.ContentType())
	if contentType != "" {
		bridge.Header.Set("Content-Type", contentType)
	}
	return config.SniffRequestBody(bridge)
}

type nopCloser struct {
	*bytes.Reader
}

func (nopCloser) Close() error { return nil }
