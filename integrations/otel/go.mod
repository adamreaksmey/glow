module github.com/adamreaksmey/glow/integrations/otel

go 1.23.0

replace github.com/adamreaksmey/glow => ../..

require (
	github.com/adamreaksmey/glow v0.0.0
	go.opentelemetry.io/otel/trace v1.37.0
)

require go.opentelemetry.io/otel v1.37.0 // indirect
