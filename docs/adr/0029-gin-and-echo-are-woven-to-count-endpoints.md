---
status: accepted, follows ADR 0019, amended during the build (see the end)
---

# gin and echo are woven to count endpoints

Decided on 2026-12-16 in the chunk 11 grilling, with ADR 0030 and server ADR 0114. A Fable agent approved it in Luke's place; Luke decided how a module that was never woven is judged (server ADR 0114).

gin and echo match and dispatch requests in their own router code. Neither goes through a `ServeMux`, so the `net/http` weave (ADR 0019) sees none of their routes. The tool weaves gin's root package and the root packages of echo v4 and echo v5 the way it weaves `net/http`: edits inserted in the files the compiler receives, at fixed points in named functions, plus one file of its own.

Unlike `net/http`, these packages ship far more often than Go. Over the releases a modern adopter uses, the functions the weave reads have 4 distinct body sets in gin 1.9.0 to 1.12.0, 5 in echo v4 4.11.0 to 4.16.6 and 9 in echo v5 5.0.0 to 5.5.0. The compile step does not see the module version: a vendored or replaced copy carries none, and the frameworks' own `Version` constants lag their tags.

## The rule

- **A body set, not a version.** The tool holds every body set it has read for each framework. A set covers every function the weave edits, every function whose result the count reads, and every function whose stack frame the runtime recognises (ADR 0030). A compile is woven only when every one of those bodies equals one read set. Any other body, a mix of sets, or a caller of a registration function that the set does not list leaves the package unwoven. The run reports that module disabled with `HOOK_UNMATCHED`, naming the first function that differed.
- **Files are matched by content.** A build that rewrites the framework's files, such as `-cover -coverpkg=all`, hands the compiler renamed files with changed bodies. It is unmatched, and the reason names a cover build.
- **Completeness is checked on every compile.** Every assignment of a route's handlers, and every literal or whole-value copy of a type that carries the route's slot, must have an edit. One without an edit fails the match. A missed site would leave a declared route counting into slot 0, so it would read never called while it serves.
- **An unwoven package still links.** On any mismatch the tool adds only a stamp file. It declares the module's data empty, with a nonzero version and the reason, so `main` links. `main`'s table reaches each module's data with a pull `//go:linkname`. That links even for a variable the package never defines, and reads zero. So a seam that reads version 0 is reported `HOOK_UNMATCHED` as "not woven".
- **Weaving ignores the include rules.** The frameworks are woven whatever the rules say, as `net/http` is. Their functions get no method probes, since the include rules still decide that.
- **The same limits as `net/http`.** The edits stay on their own lines. The packages gain no exported identifier, no method, no init work and no import their import config lacks. A hit is a field load, a bounds check and an increment. Under `-race` it goes through the `//go:norace` function (ADR 0009).
- **One module per framework major:** `gin`, `echo-4` and `echo-5`. Each has its own slot array, seam and disabled reports, so one module turning off never stops another.
- **A CI canary** builds each module's hit oracle against the newest release of its framework, so a release with a new body set fails a build before it reaches an adopter.

## Considered options

- **Match on anchor lines only.** This is closer to the Java agent's hook check (agent ADR 0017). Rejected: a changed body around an unchanged anchor can change what a match means, such as a new redirect branch before the match block.
- **Key by module version.** Rejected: the compile step does not know it.
- **Read each release's routes at run time** through `Routes()`. Rejected: it gives a declared list but no count, and the runtime cannot reach an adopter's engines.
- **Weave the adopter's calls to gin and echo.** Rejected for ADR 0019's reasons: routes registered outside the include rules would go undeclared.
- **A pulled function in the seam,** so an unwoven package fails the link. Rejected: a build that breaks is worse than a module reported off.

## Consequences

- A framework release with a new body set switches its module off with `HOOK_UNMATCHED` until a tool release reads it. Server ADR 0114 limits what that withholds to the framework's own endpoints.
- echo v5 has a new body set about every second release. It is built last in the chunk, behind a kill criterion recorded in `GO-STATUS.md`.
- A woven framework's `node` or `routeMethod` gains an unexported field.
- The server covers the `go-gin` and `go-echo` framework markers from the first otherlode-go release that holds the modules. `go-echo` is covered only once both echo modules ship.
- There is no setting yet to turn one module off.

## Amendment: a framework inside the include rules is not woven

Amended on 2026-12-16, during the build of the gin module and before any release held it.

"Weaving ignores the include rules" holds only for a framework outside them. A framework inside the include rules gets its method probes and a stamp, and its module reports `HOOK_UNMATCHED` with a reason that names the include rules. The two weaves do not compose. The framework weave checks every body it edits against a read set, and the method probes change those bodies. The framework weave cannot run first either, since the probe weave would then count otherlode-go's own glue and read its shape from rewritten source.

Placing a third-party router inside the include rules is rare, and the module reports why it is off. Server ADR 0114 keeps what that withholds to the framework's own endpoints.

Rejected: **probe the original bodies and weave the framework into the result.** It needs a second set of edit anchors per read release, one for each probe layout, which doubles the surface the completeness check guards.

## Amended on 2026-12-18: the revisit items, ruled

A Fable agent ruled on the items this record marked *revisit*, at Luke's delegation, after a check of each against the code.

- **The module name `gin` stands**, with `echo-4` and `echo-5`, which Luke accepted on 2026-12-17. The server reads the name as written, and it freezes at v0.1.0.
- **The other *revisit* items stand:** match by exact body set with the completeness check, and weaving outside the include rules as amended.
