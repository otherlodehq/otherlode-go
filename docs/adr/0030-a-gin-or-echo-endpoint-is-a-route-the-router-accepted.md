---
status: accepted, follows ADR 0020
---

# A gin or echo endpoint is a route the router accepted

Decided on 2026-12-16 in the chunk 11 grilling, with ADR 0029. A Fable agent approved it in Luke's place.

ADR 0020's rules for a `ServeMux` carry over: declared at registration, counted at dispatch, one slot per identity, the handler and registrant from the registration. This record settles where gin and echo differ: their route syntax, their helpers that register several routes at once, the routes echo replaces without a word, and their not-found routes.

## Declared and counted

- **Declared.** A route is declared once the router has stored it.
  - gin declares after its tree's `addRoute` returns, since that call panics on a duplicate.
  - echo declares where the route enters the tree: `Router.insert`, or `Router.Add` in v4.11.x, and `DefaultRouter.Add` in v5. A route added through `e.Router().Add` is declared too.
  - The slot is decided before echo copies its `routeMethod`. The store point marks the record stored, and the record is published only once stored. A panic or a nil handler publishes nothing.
- **Not declared.** echo's `RouteNotFound` routes are not declared, nor are the two that v4's `Group.Use` adds, nor gin's `NoRoute` and `NoMethod`. Each is a fallback. Declared, it would read never called on a service that never 404s.
- **A hit is a match, before any middleware.**
  - gin counts in `handleHTTPRequest` when the tree returned handlers.
  - echo counts wherever `Find` (v4) or `Route` (v5) takes a matched `routeMethod`'s handler.
  - Redirects for a trailing slash or a fixed path, 404, 405 and OPTIONS answers are no hit. A static route whose file is missing still matched, so it counts.
  - A `RouteNotFound` entry counts into slot 1, which is no route and is never reported. It counts at both points where echo serves one.
  - echo's `Find` is exported, so another caller counts too. That can only hide a never-called route, as with `ServeMux.Handler`.
  - gin's `HandleContext` counts the route it dispatches to again.
- **A removed echo v5 route stays declared,** since the wire has no retraction, and stops counting.
- **An echo v5 router other than `DefaultRouter`,** or the concurrent router over one, disables the module with `ROUTES_NOT_COUNTED`.

## Replaced routes

echo stores parameters by position, so `/u/:id` and `/u/:name` land on one tree node, and the second registration replaces the first. echo v5.3.0 and later also overwrite an exact duplicate by default, as v4 does. Every read release does this without an error.

- **The replacing registration takes the replaced route's slot** and declares no new identity. The served path counts into one endpoint, which never reads never called while it serves.
- Its handler and registrant are a second answer on that slot. Under ADR 0020, an endpoint whose registrations disagree sends neither.
- **A limit.** With two routers, a replacing identity that another router also declares counts into the replaced slot on this router only.

## Identity

- **The agent's route template rules,** as for Vert.x. `:name` becomes `{name}`. gin's `*name` and echo's `*` become `*`. A literal `\:` stays a colon. A trailing slash is dropped, and `/` stays `/`. `net/http`'s subtree rule does not apply.
- **The template is the path at registration,** group prefixes joined. gin 1.11 and later rewrite escaped colons in their tree afterwards; identity keeps the registered form.
- **The host is not part of identity,** for echo v4's per-host routers and v5's virtual hosts alike.
- **Verb.**
  - gin's `Any` and echo v4's `Any` register one route per method. They are one endpoint with verb `*`, recognised by the `Any` frame at registration. echo v5's `RouteAny` is one route, with verb `*`.
  - `Match` keeps one endpoint per method, since the adopter named each one.
  - The HEAD route gin's static helpers add counts into the GET endpoint, as `ServeMux` serves HEAD with GET. An adopter's own HEAD route is its own endpoint.
  - echo v5 serves HEAD through the GET route.
- **Recognised frames.** gin's helpers appear only as `RouterGroup` frames, inlined or not. Only frames below the first frame outside the framework are read. A helper that is not recognised leaves one true endpoint per method, never a false one.

## Handlers and slots

- **The handler class.** gin uses the last handler in the chain. echo uses the handler the adopter passed, before echo wraps it:
  - echo v4 sets an unexported per-`Router` field in `Echo.add` and reads and clears it on the parser's first line;
  - echo v5 reads it in `Add`.
  - A wrapped `net/http` handler names the framework's own closure. A nil handler sends no handler class, never echo's wrapper.
- **The registrant package** is the first caller frame outside the framework's package.
- **Slots.** One array of 8192 slots per module, by identity. Slot 0 is never assigned and slot 1 is no route. A hit on slot 0 without `TOO_MANY_ROUTES` means a declared route lost its slot, so the module reports `ADVICE_FAILED`.

## Considered options

- **Declare every registration of a replaced route.** Rejected: it is true of each registration, but it shows a served path as never called.
- **Count `RouteNotFound` as a route.** Rejected: it would read never called wherever nothing 404s.
- **Nine or eleven endpoints for `Any`.** Rejected: a route meant for any method would read as never-called TRACE and CONNECT endpoints.
- **Pass echo v4's handler through a package variable under a lock.** Rejected: a spike found a race on `Router().Add`'s path, and a panic left the lock held.
- **Read the handler off echo's closure.** Rejected: it rests on the compiler's closure layout.

## Consequences

- A request that matches a replaced route counts, and the endpoint carries no handler.
- gin's 9-method `Any` and echo v4's 11-method `Any` are one row each.
- Each read body set has a hit oracle. It registers every route shape, serves one request to each, and checks every declared route counted and slot 0 stayed empty. The shapes include a replaced route, a duplicate, a removed and re-added route, both `RouteNotFound` branches, a panic in registration, a nil handler and `Router().Add`.

## Amended on 2026-12-18: the revisit items, ruled

A Fable agent ruled on the items this record marked *revisit*, at Luke's delegation, after a check of each against the code.

- **Identity and verb stand:** the template rules, the trailing slash and the host kept out of identity, `Any` as one endpoint with verb `*`, and `Match` as one endpoint per method.
- **The other *revisit* items stand:** a hit as a match before middleware, what is declared, replaced routes, handler and registrant, and slots.
