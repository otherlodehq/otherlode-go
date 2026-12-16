---
status: accepted, follows ADR 0030
---

# A gorilla/mux endpoint is a route a served router holds

Decided on 2026-12-16 in the chunk 12 grilling, with ADR 0031. A Fable agent approved it in Luke's place. *Revisit* marks a decision that shapes a dead-code claim.

A mux `Route` is matchable from `NewRoute`, before it has a matcher or a handler, and a later `Methods` or `Path` changes it, even after it has served. There is no "route complete" event in any release. A `Route` has no link to its router from v1.7.0 (route.go:17-33). `Router.Match` wraps the matched handler in middleware (v1.8.1 mux.go:142-146), so after `Match` on a router that calls `Use` the handler cannot be compared with the route's own. This record says when mux routes are declared, what identifies them and where they count.

## Declared *(revisit)*

- **Every `Router.ServeHTTP` runs the check,** root or not. A router that serves and that no walk has reached is walked and declared. The walk visits the router's routes and sub-routers and declares each route with a handler. mux strips no prefix, so templates are already full.
- **Stale is a package generation count.** `NewRoute`, `Route.Handler` and `addMatcher` raise it. A walk records the value it read before it walked, and the check compares the two. A route has no link to its router, so stale cannot be a field on the router.
- **`addMatcher` raises it because every matcher goes through it** (route.go:176-181), `Subrouter` included (route.go:497), and `Subrouter` calls neither `NewRoute` nor `Route.Handler`. Without it a `Subrouter()` or a `Methods` call made after the walk leaves either switch-off shape below unseen. This adds one edit site and `addMatcher` to each read set. A re-walk declares nothing new for a declared route. It looks for the two shapes and for new routes.
- **The check costs two loads and a branch on each request.** It is outside the hit.
- **A declared route keeps its slot and identity for life.** A later `Methods` or `Path` declares nothing.
- **Not declared, and given slot 1 at the walk:** a route with no handler, a `BuildOnly` route, a route with an error, and a route that has a sub-router and no handler.
- **A router that never serves declares nothing.** A router behind `http.StripPrefix` serves and is walked, and its templates lack the stripped prefix.

## Identity *(revisit)*

- **The host is not part of identity.** It stays in the verbatim template, as ADR 0020 and ADR 0030 have it.
- **The template is the route template of the path:** regexp dropped, trailing slash dropped. A `PathPrefix` ends in a tail `*`, so `/static/` and `/static` both become `/static/*`. A route with no path matcher is `/*`, as ADR 0020 writes `/`. An exact route and a prefix route never share an identity.
- **Verb.** One method gives that method. No method matcher gives `*`. `GET` with `HEAD` gives `GET`. Any other set gives `*` until Luke decides. The methods are the ones every method matcher on the route allows. An empty set declares nothing.
- **Queries, headers, schemes and matcher funcs** are not part of identity. Two routes that differ only by them share one identity and one slot, and their counts add.
- **Exact duplicates share a slot,** so the second, which never matches, does not read never called on its own.
- **A sub-router's routes** use their full template. v1.6.x is not read, so inherited methods are always in the route's own matchers.
- **A `*Router` as a route's handler** is plumbing with slot 1. The inner router's own `ServeHTTP` counts its routes.

## The hit *(revisit)*

- **Every `Router.ServeHTTP` counts** in its match block, into `match.Route`'s slot, when `match.Route` is not nil. There is no handler comparison, no `unsafe` and no field on `RouteMatch`.
- **Slot 1 makes that safe.** Every route that is matched without serving its own handler has slot 1: a nil handler, a sub-router's parent for a 404 or for any release's 405 variant, and a nested router's outer route.
- **A route with both a handler and a sub-router switches the module off** with `ROUTES_NOT_COUNTED`, naming its template. The shape is a route with a non-nil handler and a `*Router` among its matchers, in any router a walk visits, at any depth. `Route.Match` sets `match.Route` to the innermost route and takes `r.handler` only when `match.Handler` is nil (route.go:95-100). So that route's handler can serve while `match.Route` is a handler-less sub-route. Declaring nothing and reporting nothing is not allowed, since the handler can serve, and the wire has no report smaller than the module. The cost is accepted: server ADR 0090 keeps the switch-off until the environment is deleted. The shape is rare and close to dead configuration. A failed sub-router matcher fails the route (route.go:49-68, 494-499), so the parent's handler is no fallback for an inner 404. It serves only when an inner route with no handler matches, or on an inner 405 in the releases whose override takes it. The docs name the shape and the fix: move the handler to a route of its own.
- **A route with a matcher after its sub-router matcher switches the module off** with `ROUTES_NOT_COUNTED`, naming its template. `Route.Match` never clears `match.Route` or `match.Handler` when it fails. Such a parent can fail after an inner route set both. A later route then matches with a stale `match.Route`, and on a method mismatch the override (v1.7.0 route.go:86-91, v1.8.1 route.go:88-93) serves the later route's handler while the inner route counts. The later route would read never called. The walk can see the shape; the hit cannot. This was read, not run.
- **A StrictSlash 301 counts nothing,** as in ADR 0020 and ADR 0030. The walk marks a StrictSlash route, and the match block repeats `setMatch`'s test for a marked route only. If the hit oracle shows that the test needs a call on a route without `UseEncodedPath`, the 301 counts instead and the docs say so. That can only hide a never-called route.
- **`CORSMethodMiddleware` and other callers of `Match` count nothing,** since only `ServeHTTP` counts.
- **The cost** is a nil check, a flag load, a slot load and an increment. That is more than gin's.

## Considered options

- **Declare at a root's first request only,** a root being a router serving a request with no mux route in its context. Rejected: a nested router behind a wrapper is never a root, so its routes would hit slot 0.
- **Declare when `Handler` is set.** Rejected: `HandleFunc("/x", h).Methods("GET")` would publish `* /x` and then `GET /x`, and the first never serves.
- **Let a changed route's old identity stop counting.** Rejected: it would read never called while the route serves.
- **Mark the router stale.** Rejected: a route has no link to its router.
- **The host as a prefix of the template.** Rejected for ADR 0020's reason.
- **A verb of methods joined by commas, such as `GET,POST`.** Rejected: the wire's verb is one uppercase method or `*` (otherlode.proto:1014-1017).
- **Count only when the handler about to serve is the route's own.** Rejected: the comparison fails behind middleware. Counting in the root's `ServeHTTP` alone also misses a nested router's routes.
- **A field on `RouteMatch`.** Rejected: it has four exported fields and no other (mux.go:413-421), so a new field breaks an adopter's positional literal.
- **Count in `Route.Match`.** Rejected: it sees every caller of `Match`, `CORSMethodMiddleware` included.
- **Count a route with a handler and a sub-router.** The walk would declare the parent and give each inner route with no handler the parent's slot. Rejected: it over-counts on an inner custom 404 and on each release's 405 variant, and it adds a second slot rule to every read set for a shape almost nobody writes.

## Consequences

- A route with a handler and a sub-router switches the module off, and server ADR 0090 keeps that until the environment is deleted.
- A woven mux's `Route` gains unexported fields, and the package gains a generation count and the channel lock of ADR 0031.
- The hit oracle covers every read set: a nil handler, StrictSlash, a custom 404, each 405 variant, a nested router, a wrapped nested router, a handler with a sub-router, a parent with a matcher after its sub-router, middleware and `CORSMethodMiddleware`.

## Open for Luke

None of these blocks the build or this record. Each gates the first release that holds the module. A record Luke changes before that release is amended, as ADR 0029 was. The switch-offs gate the release too: a `ROUTES_NOT_COUNTED` report stays until the environment is deleted, so the first release is the point of no return for it.

- **The verb for a route with several methods.** `*` merges `Methods("GET", "OPTIONS")` and `Methods("POST", "OPTIONS")` on one path into one endpoint. The other course ignores `OPTIONS` beside one other method, which counts a preflight as a call.
- **A mux router that never serves declares nothing,** where `net/http` claims its routes.
- **A matcher after a sub-router, and a route with a handler and a sub-router, switch mux off,** as chi's double mount switches chi off (ADR 0032). Server ADR 0090 keeps that until the environment is deleted. The other course for all three is a wire change: a report for one uncounted route that leaves the module on.
