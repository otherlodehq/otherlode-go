---
status: accepted
---

# A `net/http` endpoint is a pattern a `ServeMux` accepted

Decided on 2026-12-14 in the chunk 7 grilling, with ADR 0019, agent ADR 0102 and server ADR 0111.

The Java agent's endpoints map onto Go's `ServeMux`: a pattern is declared when it is registered and counted when a request matches it. Go's patterns differ from Java's routes in four ways. A pattern can start with a host. A trailing slash means a subtree, and `{$}` means an exact match. `GET` also serves `HEAD`. A handler is any value with a `ServeHTTP` method, often a closure or another package's wrapper. The rules below settle each one so that no route reads never called while a request could have reached it.

## Declared and counted

- **Declared.** Every pattern a `ServeMux` accepts is declared, once it has passed the conflict check: on `DefaultServeMux`, on a mux the adopter builds and on one a library builds. The discovery source is `REGISTRATION`. A `Server.Handler` that is not a `ServeMux` declares nothing, so it has nothing to report.
- **A hit.** `ServeHTTP` counts a request when `findHandler` returned a matched pattern (`r.pat != nil`). A redirect, for a missing trailing slash or an unclean path, is not a call of the route and counts nothing. Nor does a 404.
- **`ServeMux.Handler` counts too.** A caller that looks up the handler and calls it itself never passes through `ServeHTTP`, and its routes must not read never called. `ServeHTTP` does not call `Handler`, so a served request counts once. A caller that uses both counts twice. That can only hide a never-called route, never invent one.
- **`GODEBUG=httpmuxgo121=1`** makes `ServeMux` match by Go 1.21's rules, with no pattern to count. The module declares nothing and reports itself disabled with `ROUTES_NOT_COUNTED`.

## Identity

- **Normalisation** follows the agent's route template rules, plus three for Go: a subtree `/a/` becomes `/a/*`, `/` becomes `/*`, and an exact `/a/{$}` becomes `/a`. `{name...}` already becomes `*`. The verbatim template keeps the pattern as written, its method and host included. The template kind is `PATH`. Normalising may merge two patterns into one endpoint but never splits one: `/a/{$}` and `/a` count as one endpoint, the union of both.
- **The host is not part of identity.** `example.com/a` and `/a` are one endpoint, and the host stays in the verbatim template.
- **The verb** is the pattern's method, or `*` when it has none. `GET` stays `GET`, and the `HEAD` requests `ServeMux` serves with it count into it.

## Slots

- **One slot per identity** (verb, route template, template kind), assigned at registration. Two muxes that register the same pattern share a slot, so a test suite that builds muxes over and over uses no new ones.
- **Slot 0 is no slot.** A pattern without a slot counts into slot 0, which nothing reports, so it never counts into a real route.
- **The array has a fixed size** and is never grown or replaced. When a new identity finds no free slot, the module is reported disabled with `TOO_MANY_ROUTES` (agent ADR 0102), never left counting part of its routes. `ROUTES_NOT_COUNTED` would say the module declared nothing.

## Handlers

- **The handler class is sent whenever the handler is known,** in scope or not. For a `HandlerFunc` the runtime parses the function's runtime name, without the `-fm` suffix of a method value, into the Go class the weaver would give that function (ADR 0004). For any other `Handler`, the class is its dynamic type, without the pointer. The runtime undoes the escaping of a dot in the last element of an import path, as in `gopkg.in/yaml%2ev3`.
- **The handler method and descriptor** are sent only when the parsed name matches a function the weaver wove exactly. Otherwise the endpoint joins no method.
- **The registrant package** is the import path of the first caller frame outside `net/http` when the pattern was registered (agent ADR 0102). `net/http/pprof`'s `init` names `net/http/pprof`. Adopter code that calls `http.HandleFunc` names its own package.
- **A slot with two answers sends neither.** When the registrations of one slot name two handler classes or two registrant packages, the endpoint carries no handler and no registrant.
- **Every Go run sends its build-time include rules** on its manifest (agent ADR 0102), so the server can tell an outside route (server ADR 0111).

## Framework markers

When the binary links gin, chi, echo, gorilla/mux or grpc-go, the run reports a framework marker for it, found from the packages the link holds. It is sent whatever endpoint modules exist, as agent ADR 0072 sets for markers, and the server decides whether that framework's routes are covered. The claim is narrow: the binary links that package, not that it serves routes. The server words it (server ADR 0071).

## Considered options

- **A hit as `r.Pattern != ""`.** Rejected: a redirect sets the pattern string with no matched pattern.
- **Count in `ServeHTTP` alone.** Rejected: a route served through `Handler` would read never called.
- **A kind of its own for Go patterns,** as for servlet patterns. Rejected: a subtree is a tail wildcard, which the path rules already write as `*`, and a new kind would never merge with the same route of a JVM service.
- **The host as a prefix of the template.** Rejected: one route served on two hosts would split into two endpoints, and either could read never called.
- **`HEAD` apart from `GET`.** Rejected: the adopter registered one route, and `ServeMux` serves both with it.
- **One slot per registration.** Rejected: repeated muxes would use up the array and turn the module off.
- **A counter field on `pattern`, with no array.** Rejected: the table in `main` cannot reach counts held in heap objects without a list that grows, and a mux's counts would go when the mux is collected, though hit totals are cumulative.
- **Report nothing under `httpmuxgo121`.** Rejected: the service would read as serving nothing.
- **Static handler names from the adopter's call sites.** Rejected: registrations outside the include rules have none (ADR 0019).
- **No handler class for a handler outside the include rules.** Rejected: the server could not tell `pprof`'s routes from the adopter's.
- **The registering caller as the handler class.** Rejected: it mixes two facts in one field. With the handler class alone, a wrapper such as `otelhttp.NewHandler(h)` names the wrapper's package, which would move the adopter's route out of the service's own count. The registrant package settles that case.
- **No markers.** Rejected: a gin service would read as serving nothing.
- **A marker only when otherlode-go has no module for the framework.** Rejected: coverage changes as modules ship, and the wire has no retraction. The server decides it from the agent version and the modules on the wire.

## Consequences

- `pprof` and `expvar` routes are declared. With the include rules on the manifest, the server counts them apart.
- A route on a mux that is built and never served reads never called.
- A caller that calls `Handler` and then `ServeHTTP` counts a request twice, and a lookup with no call counts once. Counting too much never makes a route read never called.
- Merged patterns count the union, and a merged endpoint whose registrations disagree has no handler.
- A Go marker claims less than a Java marker: a binary that uses gRPC only as a client links grpc-go and reports its marker.

## Amended on 2026-12-14: settled while building it

- **A mux `net/http` builds for itself declares nothing.** `CrossOriginProtection` keeps its bypass patterns on a private `ServeMux` and looks them up with `Handler`. A registration whose call into `ServeMux` comes from `net/http` itself declares nothing and is never counted. The package-level `Handle` and `HandleFunc` onto `DefaultServeMux` are the adopter's registrations, and their caller is the registrant. Otherwise every bypass pattern would read never called, and a real route sharing its identity would lose its handler.
- **An answer is what the record sends.** A slot dedupes registrations on the handler and the registrant package, not on the function that registered it, so many registering functions in one package are one answer.
- **A handler name the weaver cannot confirm is an inlined copy.** Go 1.26 names a closure that inlining copied after the function it was copied into. A name that is not a function, a closure of one, a method value or a closure of a method on a type the weaver saw is read as such a copy: its class is the file it is in, with no method.
- **A test binary names the package under test.** A directory shared with an external `_test` package maps to the package under test.
- **The framework name is `net-http`, the endpoint id is the slot, and there are 8192 slots.** Marker ids are `go-gin`, `go-chi`, `go-echo`, `go-gorilla-mux` and `go-grpc`, each sent when the binary links that framework's own import path.
- **A build that covers `net/http`,** such as `-coverpkg=all`, hands the compiler rewritten files, so the weave does not match and the module reports `HOOK_UNMATCHED`.
- **Follow-up.** Go unescapes a pattern's literal segments, so `/caf%C3%A9` and `/café` are one pattern to Go but two identities here.

## Amended on 2026-12-18: the revisit items, ruled

A Fable agent ruled on the items this record marked *revisit*, at Luke's delegation, after a check of each against the code.

- **Identity stands:** the normalisation rules, the host kept out of identity, and one slot per identity. They merge endpoints and never split one, the shape Luke accepted for chi, gorilla/mux and grpc-go.
- **The other *revisit* items stand as written:** the weave of std `ServeMux`, a hit as `r.pat != nil`, `httpmuxgo121`, handler naming and the registrant package, and framework markers meaning "linked".
