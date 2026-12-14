---
status: accepted, amended by ADR 0018 and ADR 0019
---

# Counters are found through a static table in `main`, and nothing registers at init

Decided on 2026-12-09 with Luke, in the chunk 1 grilling.

Each woven package keeps its counters and its manifest in its own unexported variables. When the tool compiles `main`, it lists the in-scope packages and generates one static table there that reaches each package's variables by `//go:linkname`. The table is static data, so `main` gains no init function, and no woven package gains init work. A package inside the include rules that is missing from the table, or present without its counters, is reported as skipped, never sent as zero counts.

Go orders package inits by a topological sort with lexical priority, and gc gives an init task only to a package that has init work. Making any package do init work can move the application's own `init` functions: a leaf with init work, imported by woven packages, moved one package's init ahead of another's. With the table, the order stayed as it was without the agent, on go1.26.11 and go1.27.5. A woven package that comes from the build cache still holds its own counters and manifest, so the table survives the cache.

## Considered options

- **Each woven package registers itself from an `init` function.** Rejected: it adds an init task and can reorder the application's inits.
- **Counters in tool-generated helper packages, one per woven package.** Rejected. It needs a store of its own beside the build cache, and a package compiled unwoven while a stale helper existed reported zero counts, a false "never ran".

## Consequences

- Two things this rests on come from gc and its linker, not the spec: an init task only for a package with init work, and a linkname check only for standard-library symbols. A canary test checks both on each supported Go release.

## Amended on 2026-12-14: the table reaches `net/http`'s endpoint data

The table in `main` also reaches the data the woven `net/http` holds for endpoints (ADR 0019). The linker refuses a linkname reference to a standard-library symbol that its package does not push, so the woven file pushes each one with `//go:linkname`. The data is zero-valued static variables, so `net/http` gains no init work.
