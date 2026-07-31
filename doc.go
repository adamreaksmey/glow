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
// # Stability
//
// Glow follows semantic versioning. Within a v1 major version, the minimal API
// above, typed field constructors, and these behavioral contracts are stable.
package glow
