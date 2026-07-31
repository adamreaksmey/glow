# Migration and Interoperability

Glow is designed so call sites stay stable while handlers change. This guide covers moving from common Go loggers and sharing Glow with `log/slog`.

## From `log` (stdlib)

```go
// Before
log.Println("server started")

// After
logger := glow.New()
logger.Info("server started")
```

Use `Context` for component labels instead of manually prefixing messages.

## From `log/slog`

Prefer keeping `slog` at library boundaries and Glow at application edges, or adapt either direction.

**slog → Glow (use Glow formatters):**

```go
handler := glow.NewHandler(
    glow.WithHandler(glow.NewJSONHandler(os.Stdout)),
)
slog.SetDefault(slog.New(handler))
```

**Existing Glow logger as slog.Handler:**

```go
slog.SetDefault(slog.New(logger.SlogHandler()))
```

Use `NewHandlerWithSource` / `SlogHandlerWithSource` when you need `source` attributes. Glow’s adapter is covered by Go’s `testing/slogtest` suite.

Field mapping notes:

| slog | Glow |
|------|------|
| `String`, `Int64`, `Float64`, `Bool`, … | matching typed fields |
| groups | nested maps in JSON / nested display |
| `Any` | `glow.Any` (prefer typed fields on hot paths) |

## From zap

```go
// zap
logger.Info("login", zap.Int("id", 42), zap.String("role", "admin"))

// glow
logger.Info("login", glow.Int("id", 42), glow.String("role", "admin"))
```

- Replace `logger.With(...)` sugar with Glow’s immutable `With` / `Context` / `Clone`
- Replace `zapcore` encoders with `NewDevelopmentHandler` or `NewJSONHandler`
- Sampling: `glow.WithSampling(level, rate)` instead of zap samplers
- Secrets: use `glow.Sensitive` rather than custom core hooks

## From zerolog / logrus

Replace cascading `.Str().Int().Msg()` (zerolog) or `WithFields` maps (logrus) with a single Glow call and typed fields. Move formatter choice into `WithHandler` / `WithTheme` so production JSON is a wiring change, not a call-site rewrite.

## Development → production

Keep the same logger construction site; swap handlers:

```go
opts := []glow.Option{glow.WithLevel(glow.InfoLevel)}
if os.Getenv("ENV") == "production" {
    opts = append(opts, glow.WithHandler(glow.NewJSONHandler(os.Stdout)))
} else {
    opts = append(opts, glow.WithWriter(os.Stdout)) // development default
}
logger := glow.New(opts...)
```

Or fan out both sinks during a transition period with repeated `WithHandler`.

## Tracing

- In-process: `logger.With(glow.TraceID(...), glow.SpanID(...))`
- OpenTelemetry: `integrations/otel` `Enrich` (explicit IDs win) or `With` (extraction overrides matching keys)

## Testing

Replace brittle stdout scrapes with `glowtest`:

```go
logger, logs := glowtest.NewLogger()
// ... exercise code ...
logs.AssertContains(t, "User logged in")
logs.AssertFieldEquals(t, "userId", 42)
```

## Integrations

HTTP and CLI adapters live in separate modules so apps only pull the frameworks they use. See `middleware/http` and `integrations/*` in the repository root.
