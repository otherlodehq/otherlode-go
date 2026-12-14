---
status: accepted
---

# Call edges come from the type-checked weave and are resolved before they are sent

Decided on 2026-12-14 in the chunk 9 grilling, with agent ADR 0103 and server ADR 0112. The advisor approved it in Luke's place; the choices that shape a dead-code claim wait for his look in `GO-STATUS.md`.

The server reads a never-hit function as uncalled when no edge reaches it, and it drops an edge whose callee it cannot find. So a missing or misnamed edge invents dead code, while an extra edge only hides some. Every choice here takes the side that hides: where the weave is unsure, it widens.

## The rule

- **Source.** The weaver already type-checks each woven package from the compile's `-importcfg` (ADR 0001). It walks the same syntax tree for every reference to a function, method or closure and records an edge on the referring function's entry probe. Each reference is a CALL or a CREATES edge, and none is dropped; a test pins that.
- **Kinds.** A direct call, a call through `go` or `defer`, and a method call are CALL. A closure, a function value, a method value and a method expression are CREATES, since the value can run later. `implemented_interface` stays empty.
- **No guards.** Edges carry no guard. A wrong guard would stop a hit caller from counting.
- **Generated files carry edges** like any other woven file. Generated wiring is often the only caller of adopter code.
- **Naming the callee.** A method callee is named by its receiver type and descriptor, as its own probe is (ADR 0004, ADR 0016). A free function in another package is named by package and function, and the runtime finds its file class in the linked manifest, since export data can name the wrong file under a `//line` directive. A generic callee whose descriptor cannot match its probe's string gets a direct edge by name and arity instead.
- **Resolved before sending.** The runtime resolves every edge whose callee package has probes against the manifest the binary links. When all resolve, the run sets `call_edges_recorded`, with the same value on every manifest it sends, one that carries no classes included. When one does not, the run leaves it unset on every manifest, and the server claims no uncalled root (server ADR 0112).
- **Size.** Edges travel in the manifest's existing fields. The weave stores their strings once per package in a table, and the ADR's numbers are measured in the build: binary size, heap cost and a std-sized manifest against the ingest body limit.

## Considered options

- **Edges from the syntax tree alone.** Rejected: without types a method call cannot name its receiver.
- **Name a free-function callee from export data.** Rejected: a mid-file `//line` names the wrong file.
- **Guards from the branch-site nesting.** Deferred to its own grilling and spike.
- **A per-class edge cap.** Rejected: it drops callers.

## Consequences

- A never-hit function with a hit caller reads as reached from a hit, and one whose callers never ran joins their cluster.
- Code with no edges of its own, a cgo-skipped package or a class too large to report, holds back uncalled for the service while it exists.
- Called only by tests stays out of reach for Go while the package listing is parked (server ADR 0047).
