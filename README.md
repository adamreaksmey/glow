# Glow

Developer-focused structured logging for Go.

[![CI](https://github.com/adamreaksmey/glow/actions/workflows/ci.yml/badge.svg)](https://github.com/adamreaksmey/glow/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/adamreaksmey/glow.svg)](https://pkg.go.dev/github.com/adamreaksmey/glow)
[![Release](https://img.shields.io/badge/release-v1.0.0-blue.svg)](CHANGELOG.md)

> Beautiful logs by default. Structured logs when you need them.

```go
logger := glow.New()
logger.Info("Server started")
```

Glow keeps a small, immutable API for call sites. Handlers own serialization, so switching from development output to JSON never changes how you log. **v1.0.0** locks the minimal API and behavioral contracts under [semantic versioning](docs/STABILITY.md).

## What it looks like

### Default theme — colored levels, service, PID, timestamp

![Default theme with colored DEBUG, INFO, WARN, and ERROR lines](screenshots/1-default-theme-colored-levels-service-pid-timestamp.png)

### Structured fields — aligned keys, mixed types

![Aligned structured fields including int, string, bool, float, duration, and time](screenshots/2-structured-fields-aligned-keys-mixed-types.png)

### Contexts — component labels inherit cleanly

![Context labels for AuthService, Database, and QueueWorker with inherited fields](screenshots/3-contexts-component-lables-inherit-cleanly.png)

### Safety — sensitive values redacted by default

![Sensitive apiKey and authorization fields rendered as REDACTED](screenshots/4-safety-sensitive-values-redacted-by-default.png)

### Errors — first-class rendering with unwrap chain

![Error field showing wrapped message and root reason](screenshots/5-errors-first-class-rendering-with-unwrap-chain.png)

### Diagnostics — caller + trace/span correlation

![Caller path with traceID and spanID fields](screenshots/6-diagnostics-caller-trace-span-correlation.png)

### Themes — same log call, different presentation

![Default, Minimal, Compact, and Classic themes side by side](screenshots/7-themes-same-log-call-different-presentation.png)

### Production JSON — same fields, machine-readable

![JSON log line with typed fields and redacted secrets](screenshots/8-production-json-same-fields-machine-readable.png)

## Install

```bash
go get github.com/adamreaksmey/glow
```

Requires Go 1.23 or newer. After the `v1.0.0` tag is published, pin with `@v1.0.0` or `@v1`.

## Quick start

```go
package main

import "github.com/adamreaksmey/glow"

func main() {
	logger := glow.New()
	auth := logger.Context("AuthService")
	auth.Info("User logged in", glow.Int("id", 42), glow.String("role", "admin"))
}
```

## Core API

| Method | Purpose |
|--------|---------|
| `New(opts...)` | Construct a logger |
| `Debug` / `Info` / `Warn` / `Error` / `Fatal` / `Panic` | Emit at a level |
| `Context(name)` | Label the component |
| `With(fields...)` | Inherit structured fields |
| `Clone()` | Copy without sharing field storage |

Typed fields include `String`, `Int`, `Int64`, `Uint64`, `Float64`, `Bool`, `Duration`, `Time`, `Err`, `Sensitive`, `Caller`, `TraceID`, `SpanID`, and `Any`.

## Guides

| Doc | Topic |
|-----|--------|
| [Stability](docs/STABILITY.md) | What is guaranteed in v1.x |
| [Security](docs/SECURITY.md) | Sensitive fields and redaction |
| [Migration](docs/MIGRATION.md) | Moving from log/slog/zap and interoperability |
| [Performance](docs/PERFORMANCE.md) | Benchmarks, allocation gates, I/O caveats |
| [Changelog](CHANGELOG.md) | Release history |

## Tracing

Attach correlation IDs with `TraceID` / `SpanID`. They inherit through `With`, `Context`, and `Clone` like any other field:

```go
logger = logger.With(glow.TraceID("abc-123-def"), glow.SpanID("xyz-789"))
auth := logger.Context("AuthService")
auth.Info("Processing request") // includes traceID and spanID
```

Optional OpenTelemetry extraction lives in [`integrations/otel`](integrations/otel/) so the core module stays dependency-light:

```go
import glowotel "github.com/adamreaksmey/glow/integrations/otel"

logger = glowotel.Enrich(logger, request.Context()) // explicit IDs already on logger win
// or: logger = glowotel.With(logger, ctx)          // extracted IDs override matching keys
```

Call-site fields always override inherited IDs. Prefer `Enrich` when request-scoped explicit IDs should beat span extraction.

## Safety and diagnostics

- **Sensitive:** `glow.Sensitive("apiKey", secret)` is redacted as `[REDACTED]` by default in development and JSON output. Reveal values only with the conspicuous `WithUnsafeShowSensitive()` option (and `AllowUnsafeSensitiveValues()` on standalone handlers). See [SECURITY.md](docs/SECURITY.md).
- **Caller:** pass `glow.Caller()` to capture `file:line`. Use `WithProjectRoot` to trim absolute prefixes.
- **Errors:** `glow.Err(err)` renders a structured detail (message, reason, unwrap chain). Optional stacks via `WithErrorStacks` when the error exposes `StackTrace() []uintptr`. Register custom renderers with `RegisterErrorRenderer` so third-party packages stay out of core.

## Production controls

Pipeline order is always **level → filter → sampling → handlers**.

```go
logger := glow.New(
    glow.WithLevel(glow.DebugLevel),
    glow.WithSampling(glow.DebugLevel, 0.1),
    glow.WithFilter(func(entry glow.Entry) bool {
        return entry.Message != "health check passed"
    }),
    glow.WithHandler(glow.NewDevelopmentHandler(os.Stdout).SetColor(false)),
    glow.WithHandler(glow.NewJSONHandler(logFile)),
)
```

- **Fan-out:** repeated `WithHandler` (or `glow.Fanout(...)`) delivers each entry to every enabled sink. One sink failure does not stop the others; the logger discards handler errors after fan-out.
- **Writers:** `glow.MultiWriter(a, b)` duplicates bytes to multiple `io.Writer`s and continues after errors/short writes (unlike `io.MultiWriter`).
- **Rotating files:** use the optional [`rotate`](rotate/) package so core stays dependency-light. Pass an empty path (or `rotate.WithEnabled(false)`) to turn dump files off without branching logger setup:

```go
file, err := rotate.Open(os.Getenv("LOG_FILE"), rotate.WithMaxBytes(10<<20), rotate.WithMaxBackups(3))
if err != nil {
    return err
}
defer file.Close()
logger := glow.New(glow.WithHandler(glow.NewJSONHandler(file)))
```

## Testing

Use the [`glowtest`](glowtest/) package to capture structured entries in unit tests
without pulling helpers into the production hot path:

```go
logger, logs := glowtest.NewLogger()
logger.Context("AuthService").Info("User logged in", glow.Int("userId", 42))

logs.AssertContains(t, "User logged in")
logs.AssertFieldEquals(t, "userId", 42)
logs.AssertLevel(t, glow.InfoLevel)
logs.AssertContext(t, "AuthService")
```

`Capture` is a concurrency-safe `glow.Handler` with `Reset`, level/context filters,
and assertion failures that dump what was captured (sensitive values stay redacted).

## HTTP middleware and framework integrations

Framework-neutral request logging lives in [`middleware/http`](middleware/http/):

```go
handler := glowhttp.Middleware(logger)(mux)
// or: glowhttp.Middleware(logger, glowhttp.WithSkipPaths("/healthz"), glowhttp.WithRequestBody(true))
```

Each request logs `method`, `path`, `status`, and `latency` (4xx → warn, 5xx → error).
Status capture is panic-safe. Optional body capture is size- and content-type-limited;
sensitive headers are redacted by default and bodies use `Sensitive` unless you pass
`WithRedactBodies(false)`.

Isolated adapters keep framework dependencies out of the core module:

| Import | Framework |
|--------|-----------|
| `github.com/adamreaksmey/glow/integrations/chi` | Chi |
| `github.com/adamreaksmey/glow/integrations/gin` | Gin |
| `github.com/adamreaksmey/glow/integrations/echo` | Echo |
| `github.com/adamreaksmey/glow/integrations/fiber` | Fiber |
| `github.com/adamreaksmey/glow/integrations/cobra` | Cobra |
| `github.com/adamreaksmey/glow/integrations/bubbletea` | Bubble Tea |
| `github.com/adamreaksmey/glow/integrations/otel` | OpenTelemetry span → `traceID`/`spanID` |

```go
import glowgin "github.com/adamreaksmey/glow/integrations/gin"

router.Use(glowgin.Middleware(logger))
```

## slog compatibility

Glow implements a complete `log/slog.Handler` so standard-library and third-party
loggers can use Glow's formatters:

```go
handler := glow.NewHandler(glow.WithHandler(glow.NewJSONHandler(os.Stdout)))
slog.SetDefault(slog.New(handler))
```

Or adapt an existing logger with `logger.SlogHandler()`. Use `NewHandlerWithSource`
when you want `source` file/line/function attributes. Compatibility is verified
with Go's `testing/slogtest` suite (groups, WithAttrs, zero time, empty PC, and
resolved values). See [MIGRATION.md](docs/MIGRATION.md) for more.

## Behavioral contracts

These are part of the public API:

- **Errors:** pass `glow.Err(err)`; an empty message uses the error text
- **Duplicates:** last value wins; first-seen key order is preserved
- **Reserved keys:** `timestamp`, `level`, `message`, `service`, `context`, `pid`, `caller` are rewritten to `user.<key>`
- **Context:** empty/whitespace clears the label; names replace, they do not nest
- **Nil errors:** `Err(nil)` is omitted
- **Fatal:** logs, then calls an injectable exit function (default `os.Exit(1)`)
- **Panic:** logs, then panics with the message
- **Concurrency:** loggers are safe for concurrent use; derived loggers never mutate parents

## Development

```bash
make test
make race
make vet
make fmt
make bench
make fuzz        # seed corpus
make fuzz-long   # timed fuzzing
make check       # fmt + vet + test + race + fuzz seeds
```

CI runs format checks, `go vet`, unit tests, race tests, benchmark compilation, and fuzz seeds on Go 1.23 and Go 1.25 (Linux), plus compatibility smoke tests on macOS and Windows. See [PERFORMANCE.md](docs/PERFORMANCE.md) for allocation gates and I/O caveats.

## License

MIT
