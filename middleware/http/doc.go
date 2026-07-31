// Package http provides framework-neutral net/http request logging for Glow.
//
//	logger := glow.New()
//	mux := http.NewServeMux()
//	handler := glowhttp.Middleware(logger)(mux)
//
// The middleware records method, path, status, and latency on every request.
// Optional body capture is off by default and gated by size limits and
// content-type allowlists. Sensitive headers are redacted by default.
//
// Framework adapters under github.com/adamreaksmey/glow/integrations reuse the
// same options and field contracts so behavior stays consistent across stacks.
package http
