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

## Amended on 2026-12-14: dropped code, oversize classes and the numbers

Decided in the review of the first build. The advisor's approval in Luke's place stands.

- **Dropped code sends no edge.** A reference in code the weave drops (ADR 0010) gives no edge, by the same rules that drop its probes: a constant-false branch, code after a terminating statement, a closure inside a constant expression. That code is not part of the program, so its edges would only hide a dead callee. An edge from code the compiler keeps at first and removes later is still sent, which hides and never invents.
- **An edge never costs a class its probes.** A class over the ingest limits with its edges is sent without them, with a warning naming it. Its callees then lack callers, so a run with such a class must leave `call_edges_recorded` unset, as for an unresolved edge. This is not the rejected per-class cap: the class still says its edges are missing.
- **Local and generic interfaces.** A call through an interface declared inside a function, or through a generic interface, is an unnamed edge, as an anonymous interface is: the server cannot name it.
- **The numbers** (go1.27.5; limits 16 MiB and 100,000 elements per manifest):

| | std minus `internal/runtime` | otherlode-server |
|---|---|---|
| Probes / edges | 13,806 / 33,067 | 2,558 / 4,641 |
| Encoded manifests, with vs without edges | 7.67 MB vs 6.89 MB (+11.4%) | 2.02 MB vs 1.71 MB (+18.1%) |
| Run start, without vs with edges | 139-173 ms vs 174-188 ms | 28-31 ms vs 36-40 ms |
| Peak heap above start, without vs with edges | 121-133 MB vs 130-134 MB | 34-35 MB vs 42-43 MB |
| Largest class by bytes | `go/types.Checker`, 790,893 B (4.7%) | `internal/store.Store`, 809,314 B (4.8%) |
| Largest class by elements | 17,300 (17.3%) | 11,760 (11.8%) |
| **Format 8, with interfaces and conversions** | | |
| Edges sent (interface edges, fallback, widened, conversion) | 117,342 (2,260, 136, 14,529, 68,723) | 6,220 (89, 0, 194, 1,392) |
| Encoded manifests, with vs without the method-set, interface and converted-type tables | 8.37 MB vs 8.02 MB (+4.4%) | 2.24 MB vs 2.04 MB (+9.8%) |
| Run start (in process) | 350 ms | 49 ms |
| Allocated during run start (in-process upper bound, not peak heap) | 398 MiB | 83 MiB |
| Largest class by bytes | `go/types.Checker`, 1,226,335 B (7.3%) | `internal/store.Store`, 812,173 B (4.8%) |
| Largest class by elements | 26,063 (26.1%) | 11,793 (11.8%) |
| Never-hit-capable methods with a caller from conversions alone | 1,663 | 33 |

  A real binary, otherlode-collector with 9 woven packages, grows by 16,304 bytes (0.11%) for its edges. No class in either set reaches the oversize fallback.
