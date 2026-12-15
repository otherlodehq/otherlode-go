---
status: accepted, amends ADR 0003, amended by ADR 0028
---

# An exit hook is woven into the standard library, and test binaries flush through it

Decided on 2026-12-14 in the chunk 8 grilling. The advisor approved it in Luke's place.

The runtime flushes on a timer, so a short test sends nothing. A hook after `m.Run()` in the generated test main misses `os.Exit` inside a test and a user `TestMain` that exits itself. The runtime's own exit hooks run on both, and on a return from main, through `internal/runtime/exithook`, as `-cover` writes its counters. That package is internal, so the tool weaves it as it weaves `net/http` (ADR 0019).

## The rule

- **What is woven.** The tool matches the exact bodies of `exithook.Hook`, `Add` and `Run` for each release line, edits none of them and adds one file. The file pushes a linkname to `Add`, which the table in `main` names. Any difference, or a release line the tool does not know, leaves the package unwoven. The table then carries no exit hook, and the link says so.
- **Woven everywhere, registered in test binaries only.** Every build through the tool weaves the package. The runtime adds its hook only in a binary the table flags as a test binary (ADR 0021). A production binary's exit is unchanged.
- **The final flush.** The hook hands the final flush to the runtime's loop and waits at most 10 seconds. It sends once, with no retry. It recovers every panic and never exits. It prints nothing.
- **What it does not cover.** A panic and a `-timeout` expiry run no exit hook, so the tail of that run is lost and the run reads as not ended cleanly.
- **The runtime never started.** The hook is added from the runtime's start, so a binary whose runtime is off adds none.

## Considered options

- **No final flush.** Rejected: most package tests run for less than one flush interval and would send nothing.
- **Rewrite the exit in `_testmain.go`.** Rejected: it misses `os.Exit` inside a test and a `TestMain` that exits itself.
- **Weave the end of `testing.M.Run`.** Rejected for the same misses.
- **Push the linkname from `os`.** Rejected: the linker refuses a reference from `os` to `exithook.Add`.
- **Edit `Run` to record the exit code.** Rejected: nothing on the wire carries it.
- **Retry the final send.** Rejected: with nothing listening on the default port, each test process and each child it starts would wait for the retries.
- **Register the hook in every binary.** Deferred: a production binary's exit is decided with SIGTERM handling.

## Consequences

- Every binary built through the tool carries the woven `exithook` and its seam, whether it registers a hook or not.
- Hooks run in reverse order of `Add`. Hooks that `-cover` adds after the runtime starts run first.
- With the endpoint unreachable and connections dropped, a test process can take up to 10 seconds longer to exit.
- A patch release that changes a matched body turns the final flush off until a release of the tool reads it.

## Amended on 2026-12-14: the seam is always added

Decided in the chunk 8 build review, after a `-coverpkg=all` build failed to link. The compiler receives a coverage-rewritten `hooks.cover.go` there, so the bodies do not match.

- **The exithook compile always adds the seam file.** When the bodies match, the seam pushes the real `Add`. Otherwise it adds a stamp that adds no hook and records why in the package archive. The main compile never reads `GOROOT` to decide, so the two compiles cannot disagree.
- **The link reports the stamp.** For a test binary, the link reads the reason from the exithook archive and warns that the binary sends no final flush. A production binary's link says nothing, since it registers no hook.
- **At exit, the hook stops a scheduled send that is retrying,** so the exit never waits on a backoff.
- **A `-coverpkg=all` build gets no final flush.** Its periodic flush still runs.
