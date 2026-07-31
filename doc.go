// Package glow is a developer-focused structured logging library for Go.
//
// Glow prioritizes readable development output while remaining production-ready
// through interchangeable handlers. The logging call sites stay identical when
// switching between development and structured (JSON) output.
//
// # Minimal API
//
// The stable call-site surface is intentionally small:
//
//	logger := glow.New()
//	logger.Info("Server started")
//	logger.Warn("Redis disconnected")
//	logger.Error("Database timeout", glow.Err(err))
//	logger.Debug("cache miss", glow.String("key", key))
//	logger.Fatal("unrecoverable configuration error")
//	logger.Panic("invariant violated")
//
//	auth := logger.Context("AuthService")
//	req := auth.With(glow.String("requestID", id))
//	child := req.Clone()
//
// # Behavioral Contracts
//
// The following contracts are part of Glow's public API stability guarantees.
// Implementations and handlers must honor them.
//
// Message methods and the error path: Level methods accept a message string
// plus zero or more typed fields. First-class error rendering uses
// [Err]. When a log call includes an Err field and the message is empty, handlers
// use the error's message as the entry message. A nil error passed to Err is
// omitted from the entry (see Nil errors).
//
// Duplicate keys: Within a single log call, and when merging logger-inherited
// fields with call-site fields, the last value for a given key wins. The winning
// field keeps the position of the key's first occurrence so field order remains
// stable and deterministic.
//
// Reserved fields: Keys named by [ReservedFieldKeys] are owned by Glow metadata
// (timestamp, level, message, service, context, pid, caller). User fields that
// collide with a reserved key are emitted under the "user." prefix
// (for example, "user.level") and never overwrite metadata.
//
// Invalid contexts: [Logger.Context] treats an empty or whitespace-only name as
// clearing the context (no component label). Non-empty names replace any prior
// context; contexts are not nested.
//
// Nil errors: [Err](nil) produces no field. Handlers never render a synthetic
// nil-error value for that constructor.
//
// Fatal: [Logger.Fatal] emits a log entry at [FatalLevel], then calls the
// configured exit function (default: os.Exit(1)). Tests should inject
// [WithExitFunc] so Fatal does not terminate the process.
//
// Panic: [Logger.Panic] emits a log entry at [PanicLevel], then panics with the
// message string. The panic always occurs after the entry has been handed to
// handlers, even if a handler returns an error.
//
// Concurrency: A Logger value is safe for concurrent use. [Logger.With],
// [Logger.Context], and [Logger.Clone] return new loggers and never mutate the
// receiver. Concurrent writes through a shared logger are synchronized by the
// logger before reaching handlers.
//
// Immutability: Derived loggers inherit fields and configuration by copy.
// Changes to a child logger never affect its parent or siblings.
//
// # Handlers and themes
//
// By default, [New] writes development-formatted output using [ThemeDefault].
// Use [WithTheme] to switch presentation (Minimal, Compact, Classic) without
// changing call sites. [NewJSONHandler] produces deterministic structured
// output; register it with [WithHandler]. Color is enabled automatically for
// terminals unless [WithColor] or NO_COLOR overrides it.
//
// # Production controls
//
// Pipeline order for every log call is fixed: level gating → [WithFilter] →
// [WithSampling] → handler fan-out. Filters must be concurrency-safe and must
// not mutate entry fields. Sampling is per-level and probabilistic; unconfigured
// levels are never sampled.
//
// Register multiple destinations with repeated [WithHandler] calls (or wrap
// them with [Fanout]). Sink failures are isolated across handlers; the logger
// discards handler errors after fan-out so a broken destination cannot interrupt
// callers. [MultiWriter] mirrors that isolation for raw [io.Writer] sinks and
// continues after short writes or errors (unlike [io.MultiWriter]).
//
// Size-based rotating files live in the optional subpackage
// github.com/adamreaksmey/glow/rotate so rotation stays out of the core module
// path.
//
// # slog interoperability
//
// [NewHandler] returns a complete [log/slog.Handler] adapter. Records flow
// through Glow's pipeline so the same development and JSON handlers apply.
// [Logger.SlogHandler] adapts an existing logger. Use [NewHandlerWithSource]
// (or [Logger.SlogHandlerWithSource]) to attach slog source attributes when
// Record.PC is non-zero. Groups become nested maps; typed slog values map to
// Glow fields without reflection on the native kinds.
//
// # Safety and diagnostics
//
// [Sensitive] fields are redacted as [RedactedValue] in every built-in handler
// and in [Field.FormatValue]. Opting out requires an intentionally conspicuous
// API: [WithUnsafeShowSensitive] on the logger and/or AllowUnsafeSensitiveValues
// on a handler.
//
// [Caller] captures the call-site file and line when present on a log call (or
// inherited via [Logger.With]). Paths are trimmed with [WithProjectRoot] when set.
//
// [Err] fields render as structured [ErrorDetail] values (message, reason,
// unwrap chain, optional location/stack). Enable stacks with [WithErrorStacks]
// when errors expose StackTrace() []uintptr. Register third-party formatting
// through [RegisterErrorRenderer] without importing those packages into Glow.
//
// # Testing
//
// Package github.com/adamreaksmey/glow/glowtest provides an in-memory,
// concurrency-safe capture [Handler] and assertions for messages, fields,
// levels, and contexts. Keep it out of production code paths; wire it with
// [WithHandler] (or glowtest.NewLogger) only in tests.
//
// # Tracing
//
// [TraceID] and [SpanID] attach correlation fields that inherit through
// [Logger.With], [Logger.Context], and [Logger.Clone]. Empty IDs are omitted.
// Optional OpenTelemetry extraction lives in
// github.com/adamreaksmey/glow/integrations/otel: Enrich fills missing IDs from
// the active span without overriding explicit values; With applies extraction
// with normal last-write-wins merge semantics. Call-site fields always override
// inherited IDs.
//
// # HTTP middleware and integrations
//
// Package github.com/adamreaksmey/glow/middleware/http provides framework-neutral
// net/http request logging (method, path, status, latency) with panic-safe
// status capture, optional body limits/content-type filters, and sensitive
// header/body redaction. Framework adapters live in separate modules under
// github.com/adamreaksmey/glow/integrations so Gin, Echo, Fiber, Chi, Cobra,
// Bubble Tea, and OpenTelemetry never become dependencies of the core module.
//
// # Performance
//
// Benchmarks cover disabled logs, simple messages, typed fields, contexts,
// development and JSON output, caller capture, and handler fan-out. Allocation
// regression gates live alongside those benchmarks. Numbers measured against
// io.Discard are regression signals only: real writer I/O (files, terminals,
// network) dominates latency and can prevent strict allocation or timing
// guarantees. Prefer typed fields over [Any] on hot paths. See
// docs/PERFORMANCE.md in the repository.
//
// # Stability
//
// Glow follows semantic versioning. v1.0.0 graduates the minimal API above,
// typed field constructors, and these behavioral contracts to a stable surface.
// Breaking changes require a new major version. See docs/STABILITY.md,
// docs/SECURITY.md, and docs/MIGRATION.md in the repository.
package glow
