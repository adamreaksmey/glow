# Changelog

All notable changes to Glow are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/).

## [1.0.0] - 2026-07-31

First stable release. The minimal call-site API, typed fields, and behavioral contracts in package docs are covered by the [v1 stability policy](docs/STABILITY.md).

### Added

- Immutable logger with ordered typed fields, contexts, and clones
- Development themes (Default, Minimal, Compact, Classic) and deterministic JSON handler
- Sensitive-field redaction, caller capture, and extensible error rendering
- Level filters, per-level sampling, handler fan-out, and `MultiWriter`
- Optional rotating-file writer (`rotate`)
- Complete `log/slog.Handler` adapter verified with `slogtest`
- `glowtest` capture helpers and assertions
- `net/http` middleware plus Gin, Echo, Fiber, Chi, Cobra, Bubble Tea, and OpenTelemetry integrations
- Trace/span field helpers with optional OTel extraction
- Benchmarks, allocation regression gates, and fuzz targets for JSON/development encoding
- Guides: [stability](docs/STABILITY.md), [security/redaction](docs/SECURITY.md), [migration](docs/MIGRATION.md), [performance](docs/PERFORMANCE.md)

[1.0.0]: https://github.com/adamreaksmey/glow/releases/tag/v1.0.0
