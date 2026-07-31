// Package echo provides Echo middleware that logs requests with Glow.
//
//	e := echo.New()
//	e.Use(glowecho.Middleware(logger))
//
// This module depends on github.com/labstack/echo/v4 and is not imported by the
// core glow package.
package echo

import (
	"errors"
	"time"

	"github.com/adamreaksmey/glow"
	glowhttp "github.com/adamreaksmey/glow/middleware/http"
	"github.com/labstack/echo/v4"
)

const internalServerError = 500

// Middleware returns Echo middleware that logs each request through logger.
// Panics are logged as status 500 and re-thrown by default so Echo's Recover
// middleware can finish the response.
func Middleware(logger *glow.Logger, options ...glowhttp.Option) echo.MiddlewareFunc {
	merged := append([]glowhttp.Option{glowhttp.WithRepanic(true)}, options...)
	config := glowhttp.NewConfig(merged...)
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(context echo.Context) error {
			return serveEcho(logger, config, context, next)
		}
	}
}

func serveEcho(
	logger *glow.Logger,
	config glowhttp.Config,
	context echo.Context,
	next echo.HandlerFunc,
) (err error) {
	request := context.Request()
	if request == nil {
		return next(context)
	}
	if config.ShouldSkip(request) {
		return next(context)
	}

	requestBody := config.SniffRequestBody(request)
	started := time.Now()

	defer func() {
		recovered := recover()
		status := context.Response().Status
		if status == 0 {
			status = 200
		}
		if recovered != nil {
			status = internalServerError
		}
		if err != nil {
			status = echoStatusFromError(err, status)
		}
		path := context.Path()
		if path == "" {
			path = glowhttp.PathFromRequest(request)
		}
		glowhttp.Complete(logger, config, glowhttp.Info{
			Method:       request.Method,
			Path:         path,
			Status:       status,
			Latency:      time.Since(started),
			RequestBody:  requestBody,
			HeaderFields: config.HeaderFields(request.Header),
		})
		if recovered != nil && config.Repanic() {
			panic(recovered)
		}
	}()

	err = next(context)
	return err
}

func echoStatusFromError(err error, fallback int) int {
	var httpError *echo.HTTPError
	if errors.As(err, &httpError) && httpError.Code > 0 {
		return httpError.Code
	}
	if fallback >= 400 {
		return fallback
	}
	return internalServerError
}
