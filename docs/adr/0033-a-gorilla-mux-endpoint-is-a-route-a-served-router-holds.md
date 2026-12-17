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

## Amended on 2026-12-17: the review of the build

The independent review of the build found the cost below and four gaps. A Fable agent decided each one in Luke's place.

- **Stale is raised only by a change a walk has seen.** The package count starts at 1, and a router's count of 0 means no walk reached it. `NewRoute` raises the count only when its router's count is not 0. `Route.Handler` and `addMatcher` raise it only when the route's slot is not 0, since a walk gives every route it visits slot 1 or more. The choice is made under the lock, after the store, and the count never takes the value 0. A new sub-router hangs off a route through `addMatcher`, so a sub-router added under a walked route still raises the count. The review measured the first design, where every registration raised the count. A handler that built a small router per request made a 3000-route root re-walk on every request, at 6 times the cost of unwoven mux, and 3 times at 500 routes. Now the root is never re-walked, and one CPU costs what unwoven mux costs.
- **The check still costs two loads and a branch on each request.** A registration on a router or route a walk has seen makes every walked router re-walk once, under the lock. A registration on a router no walk reached costs other routers nothing. A router built per request walks its own routes once, under the lock. A re-walk skips the identity work for a route with a slot of 2 or more. It still looks for the two switch-off shapes, still declares a route that got its handler late, and still sets the StrictSlash flag.
- **StrictSlash is tested inline.** The walk stores in the route's flag whether the template ends in a slash. The match block compares that with the last byte of `req.URL.Path`, with no call. An empty path has no slash. A StrictSlash route with `UseEncodedPath` counts its 301, since the encoded path needs a call that can allocate. So does a route in a sub-router of a `Path` route, when the parent's StrictSlash sends the 301 (`Path("/a").Subrouter()` with an inner `/`, on `/a/`). Both can only hide a never-called route. The hit costs a nil check, a flag load, a slot load and an increment, and on a StrictSlash route a byte load and a compare.
- **A router reached only through another router's `Match` switches mux off.** In `r.MatcherFunc(api.Match).Handler(api)`, `api` never serves and no walk reaches it. Its route has slot 0, and a request it matches switches the module off with `ADVICE_FAILED`. The hit cannot tell this shape from a lost slot, so the kind stays `ADVICE_FAILED`. The docs name the shape and the fix. "Slot 1 makes that safe" holds for the routes of walked routers that a request reaches through `Router.Match` alone. A route matched through `MatcherFunc` can lose its request to a later route, as the next amendment says. When `api` has its own `NotFoundHandler` or `MethodNotAllowedHandler`, `api.Match` matches with no route, and `r.MatcherFunc(api.Match).HandlerFunc(h)` counts the outer route while `api`'s handler serves. That can only hide a never-called route.
- **A literal `*` shares a prefix route's template.** An exact route and a prefix route share an identity only when the exact route's template ends in a literal `/*` segment. `Path("/a/*")` and `PathPrefix("/a")` are one endpoint, and their counts add. `Path("/*")`, `PathPrefix("/")` and a route with no path matcher all share `/*`. The merged endpoint's verbatim template is the first one declared. ADR 0020 merges the same way, and the wire's templates have no escape for a literal `*`.
- **The glue scenarios run on every read set.** They run plain and with `-race` on all seven sets, one per release. Each asserts that no declared route counts where none served and that slot 0 stays empty: a nil handler, a custom 404, each 405 variant, StrictSlash with and without `UseEncodedPath`, the walk rule, `MatcherFunc` and the literal `*`. The end-to-end hit oracle runs v1.7.0 and v1.8.1. The match code differs four ways across the sets: `Route.Match` changes at v1.7.4 and v1.8.1, `setMatch` at v1.8.0 and `ServeHTTP` at v1.7.4. So every set runs.
- **Seven sets, one per release.** Each release from v1.7.0 to v1.8.1 differs from the next in at least one read body, so no two group.
- **Docs.** gorilla/mux matches the whole request path. A mux router served by a `ServeMux` or another framework keeps the full paths you registered, and lacks only a prefix that `http.StripPrefix` removed.

### Considered options

- **A per-router dirty flag with a link up to the parent, set by the walk.** Rejected for the reason "mark the router stale" was rejected, and it adds fields to `Router` and `Route`.
- **Count a 301 on no StrictSlash route, `UseEncodedPath` included.** Rejected: it needs `URL.EscapedPath` on the hit, a call that can allocate.
- **`ROUTES_NOT_COUNTED` for a hit into slot 0.** Rejected: it would name a lost slot as a shape the adopter can fix.

### Open for Luke

- **A router reached only through `Match` switches mux off**, and server ADR 0090 keeps that until the environment is deleted. It gates the first release, as the other switch-offs do.

## Amended on 2026-12-17: a route that takes another route's request

The verifier of the review fixes found a served route that read zero. A Fable agent decided it in Luke's place.

- **The case.** `api` serves once, so its route `/x` has a slot. `r.MatcherFunc(api.Match).Methods("GET")` runs `api.Match`, which sets `match.Route` to `/x`, and then fails on the method. A later route of `r` that matches takes the request through `Route.Match`'s method-mismatch fallback, which replaces `match.Handler` but leaves `match.Route`. The later route serves and `/x` counts, so a served route reads zero. In v1.7.0 to v1.8.0 any later route with a handler that matches takes the request. In v1.8.1 a later route whose matcher matched clears the mismatch first, so `api`'s handler serves and `/x` counts, which is right. A later route with no matcher still takes the request in v1.8.1. The second verifier found a second way in, on all seven releases. When the route that `api.Match` set has no handler, `Route.Match`'s `if match.Handler == nil` gives the request to the outer route's handler, and the count goes to that route's slot 1, which no record names.
- **Both assignments switch mux off.** The weave adds one check after each place in `Route.Match` that gives the request to the route's handler: the method-mismatch fallback and `if match.Handler == nil`. When the route has a handler and `match.Route` is set to another route, mux switches off with `ROUTES_NOT_COUNTED`, seam state 8. The reason names the template of the route that took the request. A route with no handler takes nothing: in v1.7.0 to v1.7.3 the fallback sets a nil handler and a 404 serves. The checks are on the match path, off the hit. After the switch-off, each request that reaches a check with a stale `match.Route` still takes the lock once, a cost only.
- **Accepted limits.** Before the switch-off is read, the request that caused it counts into the stale route. The module is off by then, so nothing is claimed from that count. A caller that runs `Route.Match` or `Router.Match` itself, outside `ServeHTTP`, can switch mux off where no request was miscounted. When a 404 or 405 answers a request after `api.Match` set `match.Route`, the request counts for the route that matched it. The answer can come from either router's `NotFoundHandler` or `MethodNotAllowedHandler`, or from mux itself, as in v1.7.0 to v1.7.3 when a later route has no handler. That can only hide a never-called route, and the docs name it. A route that `StrictSlash` redirects, behind a route of `api` with no handler, switches mux off although a 301 answers. That case is rare, and the switch-off is visible.
- **Tested on every set.** The glue scenarios run the case with a later route that has no matcher (state 8 on all seven sets), the case with a `PathPrefix("/")` route (state 8 on v1.7.0 to v1.8.0, and `api`'s route counted on v1.8.1), a `MatcherFunc` with a method that a later route recovers with no `match.Route` (mux stays on), a route of `api` with no handler (state 8 on all seven sets), and a later route with no handler (mux stays on).
- **Known limits that the verifier found and that stay.** After 2^32 raises the package count wraps and skips 0, so a router whose count equals the new value skips one re-walk. A route added then has slot 0, and its first request switches mux off with `ADVICE_FAILED`. The completeness check finds writes to the watched fields through assignment, `copy` and `clear`. A write by another construct would go unseen only in a mux release whose read bodies differ, and such a release is `HOOK_UNMATCHED`. The arm64 store order is ADR 0031's known limit.

### Considered options

- **Leave it and document it.** Rejected: a served route that reads zero is a silent absence.
- **Count into the route that serves, from the fallback.** Rejected: it adds a slot store to `Route.Match` and a second place where a request counts, and `api`'s route would still need the same check.

### Open for Luke

- **A third permanent switch-off.** Server ADR 0090 keeps state 8 until the environment is deleted, as it keeps states 6 and 7.
- **Whether state 7 could give way to this check.** A matcher after a sub-router breaks counting only when the matcher fails after the sub-router matched. A check at the request, like this one, could replace the walk's refusal.

## Amended on 2026-12-17: Luke accepted the open items

Luke accepted every item this record leaves open for him, as written. The record stands unchanged, and nothing open for Luke here gates the first release any longer.
