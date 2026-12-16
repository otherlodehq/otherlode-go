---
status: accepted, amended by ADR 0018, ADR 0019 and ADR 0031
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

## Amended on 2026-12-16: which package gets an init task

Decided in the chunk 12 grilling, with ADR 0031. A Fable agent approved it in Luke's place.

gc gives a package an init task when it has an init function or a direct import that has an init task (go1.27.5 `cmd/compile/internal/pkginit/init.go:31-39, 120`). So a package with no init work still gets an 8-byte task when one direct import has one. This replaces "an init task only to a package that has init work" above, in the second paragraph and in the consequences. The linker orders tasks by their edges and their names alone, and lists a task's functions only when the task is larger than 8 bytes (go1.27.5 `cmd/link/internal/ld/inittask.go:113-181`).

- **New init work moves the application's init when it gives a task to a package that had none.** That package had no init function and no direct import with a task. A new task with a new name enters the linker's lexical heap. Each importer gains an edge to it, and an importer with no task of its own gains one, and so on up the import graph. An importer that was ready at some pop then waits for the new task, so a lexically later ready package pops first. The leaf measured above was such a package.
- **It moves nothing when the package already has a task.** The tasks, the edges and the names are the same with and without the new function, so every pop is the same. The package's function joins the run list at the place the package was already popped.
- **One exception rests on this:** mux's lock (ADR 0031). Every other woven package keeps "no init work."
- This is gc and linker behaviour, not the spec. A canary for it sits beside `TestCanaryInitOrderAndNoInitInMain` once ADR 0031's init-order spike has run.
