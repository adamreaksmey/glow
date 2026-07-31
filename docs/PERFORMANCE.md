# Performance

Glow optimizes for developer experience first. It aims to be efficient enough for production, not to win allocation micro-benchmarks.

## Reproducing numbers

```bash
make bench
# or
go test -run=^$ -bench=. -benchmem ./...
```

Allocation regression gates run in the normal test suite (skipped under `-short`):

```bash
go test -count=1 -run=TestAllocationBudgets ./...
```

## What we measure

| Benchmark | Intent |
|-----------|--------|
| `BenchmarkDisabledLog` | Level gating stays near-free |
| `BenchmarkSimpleMessage` | Happy-path Info with discard writer |
| `BenchmarkTypedFields` | Ordered typed fields without reflection |
| `BenchmarkWithContext` | Inherited context + fields |
| `BenchmarkDevelopmentOutput` | Theme formatting cost |
| `BenchmarkJSONOutput` | Deterministic JSON encoding |
| `BenchmarkCallerCapture` | Stack frame skip + path trim |
| `BenchmarkFanout` | Multi-handler delivery |

All of the above write to `io.Discard` so results reflect Glow’s pipeline, not disk or terminal I/O.

## Guarantees we do **not** make

Writer I/O dominates real deployments. Glow **does not** promise:

- Zero allocations for enabled log lines (formatting and `[]Field` merging allocate)
- Sub-microsecond latency once a real `os.File`, network sink, or terminal is attached
- Stable alloc/op counts across Go versions, architectures, or `GOMAXPROCS`
- That custom `Handler` implementations inherit core’s allocation profile

Treat published benchmark tables as regression signals under controlled conditions, not SLAs.

## Practical guidance

- Prefer typed field constructors over `Any` on hot paths
- Disable unused levels (`WithLevel`) so debug spam never builds entries
- Use `WithSampling` for ultra-high-volume debug/info
- Keep secrets in `Sensitive` fields (redaction is cheap string swap; leaking into messages is the costly mistake)
- Fan-out only the sinks you need; each handler encodes independently

## Fuzzing

Encoding and formatter inputs are fuzzed in `fuzz_test.go`:

```bash
make fuzz
# longer local run
go test -run=^$ -fuzz=FuzzEncodeEntryJSON -fuzztime=30s .
```
