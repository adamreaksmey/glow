# API Stability Policy

Glow follows [Semantic Versioning](https://semver.org/). Starting with **v1.0.0**, the contracts below are stable within a major version.

## Guaranteed stable (v1.x)

- **Minimal call-site API:** `New`, `Debug`, `Info`, `Warn`, `Error`, `Fatal`, `Panic`, `Context`, `With`, `Clone`
- **Typed field constructors:** `String`, `Int`, `Int64`, `Uint64`, `Float64`, `Bool`, `Duration`, `Time`, `Err`, `NamedErr`, `Sensitive`, `Caller`, `TraceID`, `SpanID`, and `Any`
- **Behavioral contracts** documented in package `glow` (`doc.go`) and the README: duplicate keys, reserved fields, nil errors, Fatal/Panic semantics, concurrency, and immutability
- **Handler interface:** existing built-in handlers (`DevelopmentHandler`, `JSONHandler`, fan-out) keep compatible `Enabled` / `Handle` behavior for the same `Entry` shape
- **Themes:** Default, Minimal, Compact, and Classic remain available with the same presentation intent

## Allowed in minor / patch releases

- New optional options, field kinds, themes, or handlers
- Performance improvements that do not change observed output for valid inputs
- Bug fixes that restore documented behavior
- New subpackages under `integrations/`, `middleware/`, `rotate/`, and `glowtest/`

## Not covered by stability guarantees

- Unexported helpers and internal package layout
- Exact byte-for-byte development color codes (accessible palette may be adjusted)
- Allocation counts or latency numbers (see [PERFORMANCE.md](PERFORMANCE.md))
- Optional integration modules’ transitive dependency upgrades
- Experimental APIs explicitly marked as such in godoc

## Breaking changes

Breaking changes to the guaranteed surface require a new major version (`v2` and a `/v2` module path per Go module conventions).

## Pre-v1 history

Tags before `v1.0.0` (if any) carried no stability promise. Treat them as development snapshots.
