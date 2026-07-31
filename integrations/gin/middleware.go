// Package gin provides Gin middleware that logs requests with Glow.
//
//	router := gin.New()
//	router.Use(glowgin.Middleware(logger))
//
// This module depends on github.com/gin-gonic/gin and is not imported by the
// core glow package.
package gin

import (
	"time"

	"github.com/adamreaksmey/glow"
	glowhttp "github.com/adamreaksmey/glow/middleware/http"
	"github.com/gin-gonic/gin"
)

// Middleware returns Gin middleware that logs each request through logger.
// Panics are logged as status 500 and re-thrown by default so gin.Recovery can
// finish the response. Pass glowhttp.WithRepanic(false) to swallow them.
func Middleware(logger *glow.Logger, options ...glowhttp.Option) gin.HandlerFunc {
	merged := append([]glowhttp.Option{glowhttp.WithRepanic(true)}, options...)
	config := glowhttp.NewConfig(merged...)
	return func(context *gin.Context) {
		serveGin(logger, config, context)
	}
}

func serveGin(logger *glow.Logger, config glowhttp.Config, context *gin.Context) {
	if context == nil || context.Request == nil {
		return
	}
	if config.ShouldSkip(context.Request) {
		context.Next()
		return
	}

	requestBody := config.SniffRequestBody(context.Request)
	started := time.Now()

	defer func() {
		recovered := recover()
		status := context.Writer.Status()
		if recovered != nil {
			status = 500
		}
		path := context.FullPath()
		if path == "" {
			path = glowhttp.PathFromRequest(context.Request)
		}
		glowhttp.Complete(logger, config, glowhttp.Info{
			Method:       context.Request.Method,
			Path:         path,
			Status:       status,
			Latency:      time.Since(started),
			RequestBody:  requestBody,
			HeaderFields: config.HeaderFields(context.Request.Header),
		})
		if recovered != nil && config.Repanic() {
			panic(recovered)
		}
	}()

	context.Next()
}
