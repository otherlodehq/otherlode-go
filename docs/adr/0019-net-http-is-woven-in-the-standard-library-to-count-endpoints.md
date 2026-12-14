---
status: accepted, amends ADR 0001 and ADR 0003
---

# `net/http` is woven in the standard library to count endpoints

Decided on 2026-12-14 in the chunk 7 grilling, with ADR 0020 and agent ADR 0102.

An endpoint is declared when a `ServeMux` accepts a pattern and counted when a request matches it. Both happen inside `net/http`. Weaving the adopter's calls to `Handle` and `HandleFunc` would miss every route registered outside the include rules, such as `net/http/pprof`'s and `expvar`'s, and those routes would be served undeclared. So the tool weaves `net/http` itself. The go command compiles it through `-toolexec` like any other package, as `compile -p net/http -std -complete`.

## The rule

- **Edits in the received file.** The tool edits the `net/http` files the compiler receives, at fixed points in named functions, and adds one file of its own. It never replaces a file with an edited copy. Each edit stays on its own line, so line numbers stay as they are (ADR 0001).
- **An exact body for each release line.** The tool holds the body of each function it edits, and of `findHandler`, whose results the count reads, for each Go release line it supports, such as 1.26 and 1.27. On every build it compares them with the received source. Any difference, or a release line it does not know, leaves `net/http` unwoven, and the run reports the `net/http` endpoint module disabled with `HOOK_UNMATCHED`.
- **What the weave adds.** An unexported field on `pattern` that holds its slot; zero-valued package variables for the slot array, the registration records and the lock that guards them; the code that records a registration and assigns its slot by the endpoint's identity (ADR 0020), and the code that counts a hit. It adds no exported identifier, no method, no init work and no import that the package's importcfg lacks.
- **The woven `net/http` calls nothing outside the standard library.** It cannot import the otherlode runtime, since the runtime imports `net/http`. It holds the data, and the runtime reads it through the table in `main` (ADR 0003).
- **A push linkname is the seam.** The added file names each variable the runtime reads with `//go:linkname`, so the table in `main` can refer to it. A reference from `main` alone fails the linker's check on standard-library symbols (`invalid reference to net/http.otherlodeHits`). With the push it links; that was proved on go1.26.11.
- **`-race`.** The standard library is race-instrumented like any other package. Under `-race` the count calls the woven package's `//go:norace` function, as every probe does (ADR 0009). Registration takes the lock; dispatch does not.

## Considered options

- **Weave the adopter's call sites.** It names the handler exactly from `go/types`, but it misses registrations outside the include rules, which is silent absence. It also sees an attempt, not a registration, since registering can panic on a conflict. Wrapping the handler to count changes behaviour: it hides a nil handler from the panic, changes what `ServeMux.Handler` returns and adds a stack frame. It would also need a list in the adopter's package that grows at run time, which ADR 0003 avoids.
- **Both the call sites and the standard library.** Rejected: it keeps the call sites' costs and adds nothing the standard library does not see. Two sources for one route could also disagree.
- **Compile edited copies of `server.go` and `pattern.go`,** as the spike did. Rejected: a copy taken from one patch release would replace another release's code, a security fix included.
- **A seam package in the standard library.** Rejected: `net/http` would need an import its importcfg lacks.

## Consequences

- Every build through the tool weaves `net/http`. A rule change already recompiles the standard library (ADR 0005).
- An endpoint hit is a field load, a bounds check and an increment, not ADR 0001's one instruction. It takes no lock, map, allocation or atomic.
- `pattern` gains an unexported field. Only reflection on the unexported `Request.pat` can see it.
- A patch release that changes a matched body turns endpoints off with `HOOK_UNMATCHED` until a release of the tool reads it. So does each new release line.

## Amended on 2026-12-14: the bodies it reads

- **The tool also holds the bodies whose calls decide a registration's owner:** `ServeMux.register`, `ServeMux.Handle`, `ServeMux.HandleFunc`, the package-level `Handle` and `HandleFunc`, and `CrossOriginProtection.AddInsecureBypassPattern`. A mux `net/http` builds for itself declares nothing (ADR 0020), and the tool tells it apart by who called into `ServeMux`. A changed body of any of these leaves `net/http` unwoven with `HOOK_UNMATCHED`.
- **A limit.** A new caller of `ServeMux.Handle` elsewhere in `net/http`, in a release whose read bodies are unchanged, would declare nothing. The bodies are compared per release line, and a new line needs its bodies read before the tool weaves it.
