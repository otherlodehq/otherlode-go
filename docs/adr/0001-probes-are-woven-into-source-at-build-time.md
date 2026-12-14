---
status: accepted, amended by ADR 0019
---

# Probes are woven into the source at build time, through `-toolexec`

Decided on 2026-12-09 with Luke, in the chunk 1 grilling. The Java agent's principles hold; only the way probes get in changes.

A Go binary is compiled and linked before it runs, and Go has no load-time hook like `-javaagent`. So the Go agent puts its probes in while the application is built. Its build tool runs as `go build -toolexec`. For each compile of a package inside the include rules, it reads and type-checks the original source and inserts one counter increment per probe, as text on the same line, so stack traces keep their line numbers. Each probe compiles to one instruction (`INCQ` on amd64) with no bounds check.

Adopting the Go agent is therefore a rebuild, not a restart flag.

## Considered options

- **Go's own coverage (`go build -cover`, `runtime/coverage`).** Rejected. Reading counters in-process requires `-covermode=atomic`, which breaks "no atomic on a probe hit": measured on a 4-core VM with go1.26.11, a plain increment costs about 1.3 ns over an empty call and an atomic add about 6.3 ns. Its counters are per block, so an `if` with no `else` has no counter of its own for the side not taken. Its file format lives in `internal/coverage`, and it carries no shape.
- **eBPF uprobes.** Rejected. It needs no rebuild, but every hit traps into the kernel, it needs Linux with `CAP_BPF` or root, and branch outcomes would need disassembly.
- **A shared native core in Rust.** Rejected. The increment has to be inline in the application's own language, and reading shape needs the language's own source and types. A Rust runtime would only cover the flush, and linking it would need cgo.
- **`-overlay` instead of `-toolexec`.** Rejected. A stale overlay builds old code with no warning: after a source edit, `go build` and `go test` used the old woven copy and the binary held no trace of the edit. `-toolexec` behaves the same in an IDE, in CI and in `go test`.

## Consequences

- `go build` takes one `-toolexec`. OpenTelemetry's `otelc` and Datadog's Orchestrion use the same slot, so working alongside them needs its own design (ADR 0007).
- The tool must be built with the build's Go release or a newer one. `go/importer` from go1.26.11 panics on go1.27.5 export data, and go1.26's `go/types` rejects files that need go1.27. The tool catches the panic and stops with an error naming both releases.

## Amended on 2026-12-14: `net/http` is woven for endpoints

ADR 0019 weaves `net/http` though it lies outside the include rules. Its functions get no probes: the weave adds only what declares and counts endpoints. An endpoint hit is a field load, a bounds check and an increment, not one instruction.
