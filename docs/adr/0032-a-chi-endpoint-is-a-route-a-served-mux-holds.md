---
status: accepted, follows ADR 0030
---

# A chi endpoint is a route a served mux holds

Decided on 2026-12-16 in the chunk 12 grilling, with ADR 0031. A Fable agent approved it in Luke's place. *Revisit* marks a decision that shapes a dead-code claim.

A chi endpoint holds only the pattern passed to its own mux. A sub-mux has no link to its parent, `Route()` fills a sub-mux before it is mounted, routes can be added after `Mount`, and one sub-mux can be mounted at two prefixes. So the full template exists only per request, and no registration knows it. This record says when chi routes are declared, what identifies them and where they count. The rules apply to `chi-5`, and to `chi-1` when it is built, which reads v1.5.2 to v1.5.5 through `chi-5`'s v5.0.0 set.

## Declared *(revisit)*

- **At a root's first request.** A root's `pool.New`, which `NewMux` sets in a closure over the mux (v5.5.0 mux.go:54-57), runs on a pool miss, so the first request runs it. The check runs there under the glue's lock. The glue walks the root's tree and its mounted sub-muxes over `node`, `endpoint` and `subroutes`, builds each full template, assigns slots and publishes. `Put` then `Get` orders a later request after the walk, so the slots need no lock of their own. A pool miss after a GC runs the check again.
- **Late declaration.** A mux served with a routing context while undeclared is declared then, under the pattern chain the request carries, built as `RoutePattern()` builds it. The check is one field load and a branch in the `rctx != nil` branch of `ServeHTTP`. This covers a sub-mux the walk never reaches, such as `Mount("/api", wrap(sub))` or `Handle("/x/*", sub)`. The source is `REGISTRATION`, since the tree comes from registrations. Two limits, neither of which can make a claim about a served route:
  - A wrapped sub-mux mounted at two prefixes is not detected. The first request's chain names it, and both prefixes count into it.
  - `Handle("/x/*", sub)` does not shift `RoutePath`, so the sub-mux's patterns are already full paths and the chain doubles the prefix. chi's own `RoutePattern()` reports the same text.
- **After declaration.** A route added to a declared mux is declared at registration. A route added to an undeclared mux waits for the walk.
- **A root that never serves declares nothing.** `net/http` claims such routes; chi does not.
- **A chi mux inside another framework,** such as a gin route or a `ServeMux` pattern, is a root. Its templates lack the outer prefix.
- **A double mount switches the module off.** A sub-mux under two different normalised prefixes, across roots too, reports `ROUTES_NOT_COUNTED`, naming the first such pattern. The same prefix twice is one identity. One endpoint value cannot hold two counts, and one count under both templates would call a route no request reached. `ROUTES_NOT_COUNTED` withholds only this module's claims. That was read, not run.

## Identity *(revisit)*

- **The verb and the route template:** regexp dropped, trailing slash dropped, `/` kept, `*` kept. `{id:[0-9]+}`, `{id:[a-z]+}` and `{id}` in one place are one endpoint. So are `/items` and `/items/`, and a sub-mux's `/` under `/api` is `/api`. Merged endpoints share a slot and their counts add. Identity merges and never splits.
- **The verbatim template** is the concatenation of the chain's patterns with `/*/` collapsed.
- **A declared endpoint keeps its slot for life.** An overwrite after declaration declares no new identity and adds its handler as a second answer, as ADR 0030 has it. That covers a renamed parameter and an exact duplicate.
- **Three kinds of overwrite declare a route of their own,** since the endpoint they replace held no route of its own:
  - a verb registered over a declared `Handle` route leaves the shared `*` slot, and `* /x` keeps counting the other methods;
  - a verb registered over a mount's slot-1 endpoint, such as `Get("/a/*")` over a mount, leaves slot 1;
  - `Handle` over a declared `GET` gives `* /x` to the endpoints that held slot 0 or slot 1.
- **`Handle` over a declared `GET`** keeps `GET /x` and its slot, and the new handler is a second answer there. A `* /x` route is declared at that registration when the `mALL` write touches at least one endpoint that holds slot 0 or slot 1. Those endpoints and the `mALL` endpoint take the `* /x` slot. If `* /x` is already declared, they take its slot, and the handler is a second answer there. In one line: in an `mALL` write to a declared mux, an endpoint that holds a route's slot keeps it, and every other endpoint takes the `*` slot of the template.
- **`* /x` beside `GET /x`** counts the methods no verb route of that template holds, as a `ServeMux` `/x` beside `GET /x` does (ADR 0020). It can read never called while `GET /x` is served, and that is true of it. A verb over a declared `Handle` makes the same pair in the other order.
- **The result depends on order, and that is accepted.** `Get` then `Handle` before the first request gives `* /x` alone. The same two calls with a request between them give `GET /x` and `* /x`. Both are true, and neither can call a served route never called. It follows from "a declared endpoint keeps its slot for life."
- **`Handle` and `Mount` are `*`.** They write `mALL` plus one endpoint per method. `setEndpoint` marks an endpoint written by an `mALL` registration, and a single-method write clears the mark. There is no handler comparison.
- **A walk never gives a slot to an endpoint that holds one.** An endpoint can carry the `mALL` mark and a verb's slot, as the GET endpoint does after `Handle` over a declared `GET`. The slot wins. The mark only names an endpoint that has no slot yet.
- **A mount of a `*Mux`** declares nothing for its own patterns. Its three patterns take slot 1, and the sub-mux's routes are the endpoints. A request that reaches the mount and 404s inside counts nothing. `Mount` discards two of its nodes (mux.go:338-339) and gives only the third its `subroutes` (mux.go:351), so it hands its pending mount to `setEndpoint` through a field on the mux, as echo v4's `Echo.add` does.
- **A mount of a plain handler** declares one route, `* <prefix>/*`. The three patterns chi writes count into it.
- **A `Routes` that is not a `*Mux`** is a plain handler mount. Nothing inside it is declared, and the mount route counts every request that reaches it.
- **`With` and `Group`** routes live in the parent tree and are walked with it.
- **HEAD through `GetHead`** counts into the GET route, as chi routes it as GET.

## The hit *(revisit)*

- **The slot is set at `findRoute`'s leaf sites,** where the endpoint is in hand (v5.5.0 tree.go:472, 520). `FindRoute` itself has only `rn.endpoints[method]` look-ups (tree.go:400-405). The glue stores the slot in an unexported field on chi's `Context`.
- **The completeness check** fails the match if `findRoute` has a non-nil return that is neither a leaf site with an edit nor the recursive return.
- **`routeHTTP` counts before `h.ServeHTTP`,** so a mounted mux's inner match cannot overwrite the slot first. Only `routeHTTP` counts, so look-ups from `Match`, `Find`, `GetHead` and `SupressNotFound` count nothing. A mount of a `*Mux` has slot 1, so the outer match counts nothing and the inner match counts the route.
- **No edit to `Context.Reset`.** `routeHTTP` counts only after a `findRoute` leaf set the slot.
- **The cost** is a field store in `findRoute`, then a load, a bounds check and an increment. That is one store more than gin. No lock, map, allocation, call or atomic.

## Considered options

- **Declare at registration with the mux-relative pattern.** Rejected: a mount later changes the template, and the wire has no retraction.
- **Declare a route at its first request, from `RoutePattern()`.** Rejected: a route found at dispatch is never named never called.
- **Check a flag on every root request in `ServeHTTP`.** Rejected in favour of the pool hook, which keeps the root request path free of agent code.
- **Walk through `chi.Walk` or `Routes()`.** Rejected: `routes` has four bodies and hides endpoints.
- **Keep the regexp and the trailing slash in identity.** Rejected: the glossary's route template and the wire drop both (agent `CONTEXT.md:190`, otherlode.proto:1014-1017).
- **Declare an overwrite's new identity and let the old one stop counting.** Rejected: `GET /u/{id}` would read never called while `/u/5` is served. ADR 0030 settled this for echo.
- **On `Handle` over a declared `GET`, give the other methods slot 1.** Rejected: POST `/x` would then serve uncounted and unreported.
- **On `Handle` over a declared `GET`, count the other methods into the GET slot.** Rejected: a POST would count as `GET /x`, a false observation.
- **On `Handle` over a declared `GET`, move the GET endpoint to `* /x`.** Rejected: `GET /x` would read never called while `/x` serves.
- **Switch the module off for a `Routes` that is not a `*Mux`.** Rejected: nothing declared goes uncounted, unlike echo v5's custom router.
- **Read `eps[method]` in `routeHTTP`,** or set the slot in `FindRoute`. Rejected: either is a map look-up on the hit.

## Consequences

- A woven chi's `Context`, `endpoint` and `Mux` gain unexported fields.
- The hit oracle has a fixture for each shape a walk never reaches, for a double mount, and for each overwrite above, on the oldest and newest read sets, with slot 0 empty. `Handle` over a declared `GET` runs in both orders, and `Handle` over a mount's slot-1 endpoint runs too.

## Open for Luke

None of these blocks the build or this record. Each gates the first release that holds the module. A record Luke changes before that release is amended, as ADR 0029 was. The switch-off gates the release too: a `ROUTES_NOT_COUNTED` report stays until the environment is deleted, so the first release is the point of no return for it.

- **A chi router that never serves declares nothing,** where `net/http` claims its routes.
- **A double-mounted chi sub-router switches chi off,** and server ADR 0090 keeps that until the environment is deleted. The shape is legitimate. Two mux shapes switch mux off in the same way (ADR 0033). The other course for all three is a wire change: a report for one uncounted route that leaves the module on.
- **`Handle` over a declared `GET` declares `* /x` beside `GET /x`.** It is on the wire once sent. The other course counts the other methods into `GET /x`.

## Amended on 2026-12-16: a mount over a declared route, late chains, and a mount served on its own

Decided in the review of `chi-5`, under the rules above.

- **A mount of a `*Mux` over an endpoint that holds a declared slot keeps that slot,** whether a verb's or a `*` route's, as any declared endpoint does, and adds the mount as a second answer. The route then counts every request of its methods to its own pattern, including one the sub-mux answers with a 404 or 405. The other patterns `Mount` writes take slot 1 as usual. A route of the sub-mux counts the same request too, so a request can count twice. Counts can exceed calls, and no claim changes. Giving the endpoint slot 1 was rejected: under `Handle("/")` in the sub-mux, `GET /a` would read never called while `/a` is served.
- **A late declaration builds its chain from mount points.** Each pattern the request carries is read as a mount point, so `/api` and `/api/` read as `/api/*`, and the chain collapses `/*/` as a walk does. The first request then does not change a template, and a late and a walked declaration of one mount agree. This replaces "built as `RoutePattern()` builds it" above.
- **A sub-mux served as a root is a mount under the empty prefix.** A sub-mux mounted directly that also serves on its own, in either order, is a double mount and switches the module off. A wrapped sub-mux declared late is checked when it is later served on its own or mounted directly, and not otherwise.

## Amended on 2026-12-17: Luke accepted the open items

Luke accepted every item this record leaves open for him, as written. The record stands unchanged, and nothing open for Luke here gates the first release any longer.
