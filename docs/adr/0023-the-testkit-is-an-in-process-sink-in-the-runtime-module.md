---
status: accepted
---

# The testkit is an in-process sink in the runtime's module

Decided on 2026-12-14 in the chunk 8 grilling. The advisor approved it in Luke's place; its scope shapes what a test can conclude and waits for Luke's look in `GO-STATUS.md`.

A test asks what the agent counted, the way the Java testkit answers. The Java testkit is a collector on a fixed port. `go test ./...` runs one process per package in parallel, so a fixed port fails, and a separate module would let its version differ from the runtime's.

## The rule

- **Home.** The testkit is package `otherlodetest` in `go.otherlode.dev/go`, so its version is the runtime's (ADR 0002).
- **Transport.** It is a sink inside the test process. The runtime hands it each payload as encoded wire bytes, and the testkit decodes them with the standard library. A test in `wiretest` pins that decoder against the generated bindings.
- **Attach after start.** The runtime starts at init and a `TestMain` attaches the testkit later. From the attach on, the sink is the runtime's only destination, and the network exporter sends nothing more. On attach the runtime gives the sink its whole manifest again and its cumulative counts, so the sink sees every probe whatever was sent before.
- **Scope.** Waits for a settled state, hit and call counts, and errors. A probe the run never declared is an error. So is a count asked of a probe the run declares but does not count, such as an inline, generated, routine or unread-shape probe, or a route in a disabled endpoint module. Neither reads as 0.
- **No zero-count findings yet.** A query that concludes code was never run comes only when the server's Go rules are ported to the testkit rule for rule. A finding that differs from the server's is worse than none.
- **The API only grows.**

## Considered options

- **A separate module with an HTTP collector.** Rejected: parallel package processes break a fixed port, and its version could differ from the runtime's.
- **Read the counters directly.** Rejected: it skips the manifest, so a probe the run declares as not counted would read as 0.
- **Keep the network exporter sending beside the sink.** Rejected: a test that asserts on the agent would also report to the configured endpoint, which the Java testkit does not do.
- **A full port of the Java testkit, zero-count findings included.** Rejected for now: the server's Go rules are not settled.

## Consequences

- A test that imports `otherlodetest` links the runtime, so its binary reports without a blank import.
- Each new server rule for Go needs the same rule in the testkit before a zero-count query covers it.

## Amended on 2026-12-14: what counts as not counted

Decided in the chunk 8 build. The rule above names generated and routine probes as not counted, but the runtime counts them. Only the server's claims leave them out.

- **A probe with a counter returns its count,** generated, routine and unread-shape probes included, as the Java testkit's hit count does. The testkit has no zero-count finding, so a real count claims nothing.
- **A probe the run declares with no counter is an error,** such as a route in a disabled endpoint module. It never reads as 0.
