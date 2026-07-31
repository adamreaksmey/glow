// Package chi provides Chi middleware that logs requests with Glow.
//
//	router := chi.NewRouter()
//	router.Use(glowchi.Middleware(logger))
//
// Chi uses the standard net/http middleware signature, so this package is a
// thin adapter around github.com/adamreaksmey/glow/middleware/http.
package chi

import (
	"net/http"

	"github.com/adamreaksmey/glow"
	glowhttp "github.com/adamreaksmey/glow/middleware/http"
)

// Middleware returns Chi-compatible middleware that logs each request.
func Middleware(logger *glow.Logger, options ...glowhttp.Option) func(http.Handler) http.Handler {
	return glowhttp.Middleware(logger, options...)
}
