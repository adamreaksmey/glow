# Security and Redaction Guidance

Glow treats sensitive values as a first-class concern. Built-in handlers redact by default; revealing secrets requires an intentionally conspicuous opt-out.

## Mark secrets explicitly

```go
logger.Info("API request",
    glow.String("path", "/v1/charge"),
    glow.Sensitive("apiKey", apiKey),
    glow.Sensitive("authorization", token),
)
```

`Sensitive` values render as `[REDACTED]` in:

- Development themes
- JSON handler output
- `Field.FormatValue()` (debug printing)
- `glowtest` assertions and dumps

## Prefer field-level redaction over string interpolation

Do **not** embed secrets in the message string:

```go
// Bad — cannot be redacted
logger.Info("token=" + token)

// Good
logger.Info("issued token", glow.Sensitive("token", token))
```

## Opting out (unsafe)

Reveal sensitive values only when you deliberately accept the risk:

```go
logger := glow.New(glow.WithUnsafeShowSensitive())

handler := glow.NewJSONHandler(writer).AllowUnsafeSensitiveValues()
```

Both APIs are named to be obvious in code review. Prefer redaction in production, CI logs, and shared terminals.

## HTTP middleware

`middleware/http` redacts common sensitive headers by default and wraps captured bodies with `Sensitive` unless `WithRedactBodies(false)` is set. Review body capture limits and content-type filters before enabling request/response body logging.

## What Glow does not do

- Glow does not scan free-form messages for secrets (PII scrapers, credit-card regexes, etc.)
- Glow does not encrypt log files or manage key rotation
- Glow does not prevent a custom `Handler` from printing raw `Field.String` for sensitive kinds — custom handlers must call `FormatValue` or apply the same redaction policy

## Reporting issues

If you discover a redaction bypass in a built-in handler or test helper, open a security-minded issue or contact the maintainer privately before a public write-up.
