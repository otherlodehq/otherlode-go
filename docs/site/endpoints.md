---
title: Endpoints
description: How the Go agent finds and counts the routes of net/http's ServeMux, of gin, of echo v4, of echo v5, of chi and of gorilla/mux and the methods of grpc-go, how it names a route and its handler, and when it switches a module off.
order: 40
---

The agent lists the routes that every `http.ServeMux` in your binary accepts and counts the requests each one receives, so a route that no request reached reads as never called. It counts `net/http`, [gin](#gin), [echo v4](#echo-v4), [echo v5](#echo-v5), [chi](#chi) and [gorilla/mux](#gorillamux), and it counts the methods of a [grpc-go](#grpc-go) server. It is separate from the [method and branch counters](methods-and-branches). It reports a route wherever the code that registered it lives, including the ones `net/http/pprof` and `expvar` register.

The agent records endpoints in the builds it makes with Go 1.26 and Go 1.27. You change nothing in your code. A build that also covers `net/http`, such as `go test -coverpkg=all`, records none. [When the agent switches the module off](#when-the-agent-switches-the-module-off) says why.

## What the agent reports

A route is declared when a `ServeMux` accepts its pattern. That covers `http.DefaultServeMux`, a mux you build and a mux a library builds. A pattern that conflicts with an earlier one makes `ServeMux` panic and is not declared. A `ServeMux` that `net/http` builds for itself, such as the one `CrossOriginProtection` keeps for its bypass patterns, declares nothing and counts nothing. The package-level `http.Handle` and `http.HandleFunc` declare onto `http.DefaultServeMux` as usual. A `Server.Handler` that isn't a `ServeMux` declares nothing.

A request counts for a route when the `ServeMux` matched its pattern. These count nothing:

- A redirect that `ServeMux` answers for a missing trailing slash or an unclean path.
- A request no pattern matched, which `ServeMux` answers with `404`.
- A request for a path that has a pattern with another method, which `ServeMux` answers with `405`.

`ServeMux.Handler` counts a match too, because code that looks a handler up and calls it itself never passes through `ServeMux.ServeHTTP`. Code that calls `Handler` and then `ServeHTTP` for one request counts it twice.

A route on a mux that is built and never served has no requests, so it reads as never called. A request counts once for the route and is never split by the `Host` header or by the `HEAD` method.

Each count is a cumulative total since the process started.

## How a route is named

A route is a verb and a template, and nothing else is part of its identity. The agent rewrites the pattern as follows.

| Pattern | Verb | Template |
|---|---|---|
| `/orders` | `*` | `/orders` |
| `/orders/` | `*` | `/orders/*` |
| `/` | `*` | `/*` |
| `/orders/{$}` | `*` | `/orders` |
| `/{$}` | `*` | `/` |
| `/orders/{id}` | `*` | `/orders/{id}` |
| `/files/{path...}` | `*` | `/files/*` |
| `GET /orders/{id}` | `GET` | `/orders/{id}` |
| `example.com/orders` | `*` | `/orders` |
| `POST api.example.com/orders/` | `POST` | `/orders/*` |

A pattern without a method has the verb `*`. A pattern with `GET` has the verb `GET`, and the `HEAD` requests that `ServeMux` serves with it count into it. The host isn't part of the identity, so `example.com/orders` and `/orders` are one route. A trailing slash makes a subtree, which the template writes as a tail `*`, so `/orders/` never merges with `/orders`.

Two patterns with the same verb and template are one route with one count, whatever the mux. Muxes that a test suite builds over and over use no extra routes. `/orders` and `/orders/{$}` merge too, and the route counts the requests of both.

The agent sends the pattern exactly as you wrote it, host and method included, as the route's verbatim template. The template kind is always path.

A route is declared, never discovered by a request, so every route is a candidate for never called.

## What the agent records about the handler

For each route the agent records the handler, when it knows it, and the package whose code registered the route.

- **Handler class.** For an `http.HandlerFunc`, the agent names the function the way it names a [method or closure](methods-and-branches#which-class-a-function-belongs-to): a method value such as `svc.Get` belongs to its receiver type, and a plain function or a function literal belongs to its source file. For any other handler, the class is its type without the pointer, such as `example.com/shop/api.Handler`. The agent sends the class for handlers inside and outside your include rules, such as `net/http/pprof/pprof.go`.
- **Handler method and descriptor.** The agent sends these only when the class and the method name a function it counts, so a route joins its handler's method counters. A handler outside your include rules has a class and no method. Go 1.26 renames a function literal that the compiler inlined from another function after the function it was inlined into. The agent then names the literal's class after the file that holds its code, such as `net/http/server.go` for the one `http.StripPrefix` returns, and sends no method. Go 1.27 keeps the literal's own name, so the class is the same and the method is sent when the agent counts it.
- **Registrant package.** The import path of the package that called into `net/http` to register the route, such as `net/http/pprof` for the `init` function in `net/http/pprof`, or `example.com/shop` for your own `main` package. A route that your code registers through a library's middleware, such as `otelhttp.NewHandler(h)`, names the library's type as its handler class and your package as its registrant.

A route whose registrations name two handler classes or two registrant packages carries no handler and no registrant. Registering one route twice with the same handler and registrant is one answer.

The agent sends the include rules the binary was built with in every manifest. Together with the registrant, they let Otherlode tell a route your code registers from one a library registers, such as `/debug/pprof/`.

## Framework markers

The agent counts the routes of `net/http`'s `ServeMux`, of gin, of echo v4, of echo v5, of chi and of gorilla/mux, the methods of grpc-go, and no other router. When the binary links one of these packages, the agent reports a framework marker:

| Marker | Package |
|---|---|
| `go-gin` | `github.com/gin-gonic/gin` |
| `go-chi` | `github.com/go-chi/chi`, `github.com/go-chi/chi/v5` |
| `go-echo` | `github.com/labstack/echo`, `github.com/labstack/echo/v4`, `github.com/labstack/echo/v5` |
| `go-gorilla-mux` | `github.com/gorilla/mux` |
| `go-grpc` | `google.golang.org/grpc` |

A marker says the binary links that package. It doesn't say the service serves routes with it: a service that uses gRPC only as a client reports `go-grpc`. A binary that links a subpackage alone, such as `google.golang.org/grpc/codes`, reports no marker. The agent reports a marker whatever the `net/http` module does. A binary that links echo before v4 reports `go-echo`, and the agent counts none of its routes.

## gin

The agent declares and counts the routes of `github.com/gin-gonic/gin` in its own module, `gin`. It reads gin 1.9.0 to 1.12.0. It has no setting and needs no change in your code. Keep gin outside your include rules: a build that places gin inside them leaves the module off.

A route is declared once gin's router has stored it. A duplicate route makes gin panic and is not declared. `NoRoute` and `NoMethod` handlers are not routes and are not declared. A request counts for a route when gin's router matched it, before any middleware runs. A trailing-slash redirect, a fixed-path redirect, a `404` and a `405` count nothing. A static route whose file is missing still matched, so it counts. `Engine.HandleContext` counts the route it dispatches to again.

A route is named by its verb and a template:

| Registered path | Template |
|---|---|
| `/orders` | `/orders` |
| `/orders/` | `/orders` |
| `/orders/:id` | `/orders/{id}` |
| `/files/*path` | `/files/*` |
| `/a/\:verb` in gin 1.11.0 and later | `/a/:verb` |
| `/a/\:verb` in gin 1.10.1 and earlier | `/a/\{verb}` |
| `/` | `/` |

The path includes the prefix of its router group. The agent sends the path as registered, with its method, as the verbatim template: `GET /orders/:id`.

- **`Any`.** The nine routes that `Any` registers are one route with the verb `*`, and one count.
- **`Match`.** Each method you name is its own route.
- **Static files.** `StaticFile`, `StaticFileFS`, `Static` and `StaticFS` register `GET` and `HEAD` routes. The `HEAD` route counts into the `GET` route. A `HEAD` route you register yourself is its own route.
- **Handler.** The last handler in the chain, named the way [a `net/http` handler function is](#what-the-agent-records-about-the-handler). A `gin.WrapH` handler names gin's own function.
- **Registrant.** The package of the first caller outside gin, such as `example.com/shop` for your `main` package or the package that holds your `init` function.

Two registrations of one verb and template, such as two engines that register `GET /health`, are one route. When they name two handler classes or two registrant packages, the route carries neither.

The agent compares the functions of gin that it reads with the ones it holds for gin 1.9.0 to 1.9.1, 1.10.0 to 1.10.1, 1.11.0 and 1.12.0. A release or copy of gin with a change to a function it reads, a build that covers gin and a build that places gin inside your include rules leave the module off with `HOOK_UNMATCHED`. The reason says what kept gin from being woven, such as the first function that differed, a cover build or the include rules. The binary links and serves as it does without the agent.

The module holds up to 8,190 distinct routes. A registration that panics inside gin's tree can use one up without declaring a route. Past that, it switches off with `TOO_MANY_ROUTES`. A request that matches a route with no slot switches it off with `ADVICE_FAILED`.

## echo v4

The agent declares and counts the routes of `github.com/labstack/echo/v4` in its own module, `echo-4`. It reads echo 4.11.0 to 4.16.6. It has no setting and needs no change in your code. Keep echo outside your include rules: a build that places echo inside them leaves the module off.

A route is declared once echo's router has stored it. That covers `Echo`, `Group` and `Host` routes, and a route added with `e.Router().Add`. A route added with `e.Router().Add` and a nil handler stores nothing and is not declared. A registration that panics is not declared. `RouteNotFound` routes are not declared, nor are the two `RouteNotFound` routes that `Group.Use` adds. A request counts for a route when echo's router matched it, before the middleware of the route or its group runs. Middleware you add with `Pre` runs first, and a request it answers counts nothing. A `404`, a `405` and echo's own answer to `OPTIONS` count nothing. A request that a `RouteNotFound` route answers counts for no route. A call to `Router.Find` from your own code counts too.

A route is named by its verb and a template:

| Registered path | Template |
|---|---|
| `/orders` | `/orders` |
| `/orders/` | `/orders` |
| `/orders/:id` | `/orders/{id}` |
| `/files/*` | `/files/*` |
| `/a/\:verb` | `/a/:verb` |
| `/a/:name\:verb` in echo 4.16.1 and later | `/a/{name}:verb` |
| `/a/:name\:verb` in echo 4.16.0 and earlier | `/a/{name\:verb}` |
| `/` | `/` |

The path includes the prefix of its group. The agent sends the path as registered, with its method, as the verbatim template: `GET /orders/:id`. The host of a `Host` router is not part of the template, so a route that two host routers register under the same verb and template is one route.

- **`Any`.** The eleven routes that `Any` registers, on `Echo` or on a `Group`, are one route with the verb `*`, and one count.
- **`Match`.** Each method you name is its own route.
- **Static files.** `Static`, `StaticFS`, `File` and `FileFS`, on `Echo` or on a `Group`, register `GET` routes and no `HEAD` route. echo 4.16.6 registers `<prefix>/*` for `Static` and `StaticFS`, and also `<prefix>` when `Routes()` lists no `GET` route there yet. A prefix that is empty or ends in `/` gets `<prefix>*` and no `<prefix>` route. Earlier releases register `<prefix>*`. Each is its own route.
- **Handler.** The handler you passed, before echo wraps it, named the way [a `net/http` handler function is](#what-the-agent-records-about-the-handler). A route registered with a nil handler is declared with no handler. An `echo.WrapHandler` handler names echo's own function.
- **Registrant.** The package of the first caller outside echo, such as `example.com/shop` for your `main` package or the package that holds your `init` function.

echo keeps the parameters of a route by position, so `/u/:id` registered after `/u/:name` replaces it, and registering a route twice replaces the first. echo does this without an error. The agent counts the requests that reach the replacing handler into the route that was replaced, and declares no second route. That route carries no handler and no registrant when the two registrations name two handler classes or two registrant packages.

Two registrations of one verb and template, such as two routers that register `GET /health`, are one route, with the same rule for the handler and registrant.

The agent compares the functions of echo that it reads with the ones it holds for echo 4.11.0 to 4.11.4, 4.12.0, 4.13.0 to 4.13.4, 4.14.0 to 4.16.0 and 4.16.1 to 4.16.6. A release or copy of echo with a change to a function it reads, a build that covers echo and a build that places echo inside your include rules leave the module off with `HOOK_UNMATCHED`. The reason says what kept echo from being woven, such as the first function that differed, a cover build or the include rules. The binary links and serves as it does without the agent.

The module holds up to 8,190 distinct routes. A registration that replaces a route under another verb or template can use one up without declaring a route, and so can a registration that panics. Past that, it switches off with `TOO_MANY_ROUTES`. A request that matches a route with no slot switches it off with `ADVICE_FAILED`.

## echo v5

The agent declares and counts the routes of `github.com/labstack/echo/v5` in its own module, `echo-5`. It reads echo 5.0.0 to 5.5.0. It has no setting and needs no change in your code. Keep echo outside your include rules: a build that places echo inside them leaves the module off.

A route is declared once echo's default router has stored it. That covers `Echo` and `Group` routes, a route added with `e.Router().Add`, and the routes of each `Echo` behind a virtual host handler. A registration that panics or returns an error stores nothing and is not declared. A nil handler is an error, except for `OPTIONS` and `RouteNotFound` in echo 5.3.0 and later, which echo stores with the router's not-found or options handler. The agent declares such an `OPTIONS` route with no handler. `RouteNotFound` routes are not declared, nor are the two `RouteNotFound` routes that `Group.Use` adds in echo 5.3.0 and later. A request counts for a route when echo's router matched it, before the middleware of the route or its group runs. Middleware you add with `Pre` runs first, and a request it answers counts nothing. A `404`, a `405` and echo's own answer to `OPTIONS` count nothing. A request that a `RouteNotFound` route answers counts for no route. A `HEAD` request that echo serves with a `GET` route, which a router with `AutoHandleHEAD` does in echo 5.3.0 and later, counts for that `GET` route.

A route is named by its verb and a template:

| Registered path | Template |
|---|---|
| `/orders` | `/orders` |
| `/orders/` | `/orders` |
| `/orders/:id` | `/orders/{id}` |
| `/files/*` | `/files/*` |
| `/a/\:verb` | `/a/:verb` |
| `/a/:name\:verb` in echo 5.4.1 and later | `/a/{name}:verb` |
| `/a/:name\:verb` in echo 5.4.0 and earlier | `/a/{name\:verb}` |
| `/` | `/` |

The path includes the prefix of its group. The agent sends the path as registered, with its method, as the verbatim template: `GET /orders/:id`. A virtual host isn't part of the template, so a route that two `Echo` values register under the same verb and template is one route.

- **`Any`.** `Any` registers one route for every method. It has the verb `*`.
- **`Match`.** Each method you name is its own route.
- **Static files.** `Static` and `StaticFS`, on `Echo` or on a `Group`, register `GET` routes and no `HEAD` route. echo 5.4.7 and later register `<prefix>/*`, and also `<prefix>` when `Routes()` lists no `GET` or `Any` route there yet. A prefix that is empty or ends in `/` gets `<prefix>*` and no `<prefix>` route. Earlier releases register `<prefix>*`. `File` and `FileFS` register one `GET` route. Each is its own route.
- **Handler.** The handler you passed, before echo wraps it in middleware, named the way [a `net/http` handler function is](#what-the-agent-records-about-the-handler). An `echo.WrapHandler` handler names echo's own function.
- **Registrant.** The package of the first caller outside echo, such as `example.com/shop` for your `main` package or the package that holds your `init` function.

echo keeps the parameters of a route by position, so `/u/:id` registered after `/u/:name` replaces it. A router with `AllowOverwritingRoute` also replaces a route registered twice, and other routers return an error for it. `echo.New`, and `echo.NewWithConfig` without a `Router`, set it in echo 5.3.0 and later. The agent counts the requests that reach the replacing handler into the route that was replaced, and declares no second route. That route carries no handler and no registrant when the two registrations name two handler classes or two registrant packages.

`Router.Remove` removes a route from echo. The agent keeps the route declared and stops counting it. A route you add again under the same verb and template is the same route, with the same rule for the handler and registrant.

Two registrations of one verb and template, such as two `Echo` values that register `GET /health`, are one route, with the same rule for the handler and registrant.

An `Echo` counts only when its router is echo's default router, or one or more concurrent routers from `NewConcurrentRouter` over it. A router of another type, such as your own router that wraps the default one, switches the module off with `ROUTES_NOT_COUNTED` when you create that `Echo`. The reason names the router's type. From then on the module declares no route and counts none, on any `Echo`.

The agent compares the functions of echo that it reads with the ones it holds for echo 5.0.0 to 5.0.2, 5.0.3 to 5.0.4, 5.1.0, 5.1.1, 5.2.0, 5.2.1, 5.3.0, 5.3.1, 5.4.0, 5.4.1 to 5.4.2, 5.4.3 to 5.4.7 and 5.5.0. A release or copy of echo with a change to a function it reads, a build that covers echo and a build that places echo inside your include rules leave the module off with `HOOK_UNMATCHED`. The reason says what kept echo from being woven, such as the first function that differed, a cover build or the include rules. The binary links and serves as it does without the agent.

The module holds up to 8,190 distinct routes. A registration that replaces a route under another template can use one up without declaring a route, and so can a registration that panics. Past that, it switches off with `TOO_MANY_ROUTES`. A request that matches a route with no slot switches it off with `ADVICE_FAILED`.

## chi

The agent declares and counts the routes of chi in two modules, one for each import path:

| Module | Package | Releases it reads |
|---|---|---|
| `chi-5` | `github.com/go-chi/chi/v5` | chi 5.0.0 to 5.5.0 |
| `chi-1` | `github.com/go-chi/chi`, the module path of chi before v5 | chi 1.5.2 to 1.5.5 |

Any other release of `github.com/go-chi/chi`, such as 1.5.0, 1.5.1 or any v2 to v4 release, leaves `chi-1` off with `HOOK_UNMATCHED`. A binary that links both paths counts the routes of each path in its own module, and one module that is off doesn't stop the other counting. Neither has a setting or needs a change in your code. Keep chi outside your include rules: a build that places chi inside them leaves its module off, and a rule for `github.com/go-chi/chi` also places `github.com/go-chi/chi/v5` inside them.

Otherlode reads the two modules as one framework. When either module reports `HOOK_UNMATCHED`, Otherlode reads no chi route as never called or stale, in either module. The environment keeps that record, so a read that names no version and no seen-within window keeps withholding the claims after the build is fixed, as [Data kept](/docs/server/data-kept) describes. So a dependency that links `github.com/go-chi/chi` 1.5.0, 1.5.1 or a v2 to v4 release withholds the never-called claims of your `chi-5` routes too. Move every requirement of `github.com/go-chi/chi` in your build to chi 1.5.2 to 1.5.5, or to v5.

Otherlode names a route by its verb and template, whichever module declared it. If a service moves from chi v5 back to `github.com/go-chi/chi` 1.5.2 to 1.5.5, a route that `chi-1` declares after the move is the same route as the one `chi-5` declared before it.

The rest of this section holds for both modules.

A router is declared when it serves its first request, never when you register a route, so a `chi.Mux` that never serves declares nothing. The agent walks the router's routes at that moment, including the routes of `With`, `Group`, `Route` and `Mount`. A route you add to a router after that is declared when you add it. A sub-router that the walk can't reach, such as `Mount("/api", wrap(sub))` or `Handle("/x/*", sub)`, is declared when its first request arrives, under the prefix that request came through. The agent checks such a sub-router for a second prefix only when the router is later served on its own or mounted directly. Otherwise the requests of every prefix count into the routes it was first declared under. A router that a `net/http` `ServeMux` or another framework serves is a router of its own, so its templates lack the prefix of the outer route and any prefix that `http.StripPrefix` removed.

A request counts for a route when the chi router that holds the route matched it. By then the `Use` middleware of that router has run, and so has all the middleware on the way to the point where you mounted that router. The middleware that `With` or `Group` adds to the route itself, including `Use` inside `Group`, runs after the count, so a request it answers still counts. A request that middleware answers before the match counts nothing. A `404`, a `405` and a request that `NotFound` or `MethodNotAllowed` answers count nothing. A lookup from `Match`, `Find` or `middleware.GetHead` counts nothing, and a `HEAD` request that `middleware.GetHead` serves with a `GET` route counts for that `GET` route. A request that reaches a mounted `*chi.Mux` and matches nothing inside it counts nothing, unless the mount replaced a declared route, as described below.

A route is named by its verb and a template:

| Registered pattern | Template |
|---|---|
| `/orders` | `/orders` |
| `/orders/` | `/orders` |
| `/orders/{id}` | `/orders/{id}` |
| `/orders/{id:[0-9]+}` | `/orders/{id}` |
| `/files/*` | `/files/*` |
| `/` | `/` |

The template drops a regular expression and a trailing slash, so `{id:[0-9]+}`, `{id:[a-z]+}` and `{id}` in one place are one route, and so are `/orders` and `/orders/`. The counts of the merged routes add. The path includes the patterns of the routers above it: a route `/` in a router that you mount at `/api` is the template `/api`. The agent sends the patterns as registered, joined, with the verb, as the verbatim template: `GET /orders/{id:[0-9]+}`.

- **Verb routes.** `Get`, `Post` and the other verb helpers, `Method` and `MethodFunc` are routes with that verb.
- **`Handle` and `HandleFunc`.** These register every method. They are one route with the verb `*`.
- **`Mount` of a `*chi.Mux`.** The mount is no route. The routes of the mounted router are the routes. A router that you mount under two different prefixes, in one router or in two, switches the module off with `ROUTES_NOT_COUNTED`. So does a router that you mount and also serve on its own. The reason names one of its mount patterns, such as `/two/*`. Mounting a router under the same prefix twice is one route.
- **`Mount` of another handler.** A handler that isn't a `*chi.Mux`, or a `Routes` value of another type, is one route `* <prefix>/*` that counts every request that reaches it. The agent declares nothing inside it.
- **Handler.** The handler you passed, before chi wraps it in middleware, named the way [a `net/http` handler function is](#what-the-agent-records-about-the-handler). A route registered with a nil handler is declared with no handler. For a mount of another handler, it is the handler you mounted.
- **Registrant.** The agent sends none.

chi stores one handler for a verb and template, so registering a route again replaces the handler. After the route is declared, the agent declares no second route and counts the requests that reach the replacing handler into the first. That also holds for a renamed parameter. When the replacing handler is a `*chi.Mux` that you mount there, the first route counts every request of its methods to its own pattern, such as `GET /a`, including one the mounted router answers with a `404` or `405`. The routes inside the mounted router count the same request too, so a request to a route of the same verb and template inside it counts twice. The route names a handler only as far as its registrations agree: one class and no method for two functions of one class, and no handler for two classes. Two registrations of one verb and template in two routers are one route, with the same rule.

When one template has a `*` route and a verb route, they are two routes. `* /x` counts the methods that no verb route of that template holds, so it can read never called while `GET /x` is served. If you call `Get` and then `Handle` for one template before the router serves, the agent declares `* /x` alone. If a request comes between the two calls, it declares `GET /x` and `* /x`. Both are true of the requests they counted.

`Handle("/x/*", sub)`, `Handle("/x", sub)` and `Handle("/x/", sub)` don't shift the path that `sub` matches, so the templates of `sub` repeat the prefix, as `RoutePattern()` does in chi. A route `/x/y` in `sub` is declared as `/x/x/y`.

The agent compares the functions of chi that it reads with the ones it holds. For `chi-5` it holds chi 5.0.0, 5.0.1, 5.0.2 to 5.0.7, 5.0.8, 5.0.9 to 5.0.10, 5.0.11, 5.0.12, 5.0.13 to 5.1.0, 5.2.0 to 5.2.1, 5.2.2, 5.2.3, 5.2.4 to 5.2.5, 5.3.0, 5.3.1, 5.3.2 and 5.4.0 to 5.5.0. For `chi-1` it holds chi 1.5.2 to 1.5.5, whose functions are the ones in chi 5.0.0. A release or copy of chi with a change to a function it reads, a build that covers chi and a build that places chi inside your include rules leave the module off with `HOOK_UNMATCHED`. The reason says what kept chi from being woven, such as the first function that differed, a cover build or the include rules. The binary links and serves as it does without the agent.

Each module holds up to 8,190 distinct routes. Past that, it switches off with `TOO_MANY_ROUTES`. A request that matches a route with no slot, or a failure while the agent declares a route, switches it off with `ADVICE_FAILED`.

## gorilla/mux

The agent declares and counts the routes of gorilla/mux in the `gorilla-mux` module, for `github.com/gorilla/mux` 1.7.0 to 1.8.1. A release whose code differs from these leaves the module off with `HOOK_UNMATCHED`. It has no setting and needs no change in your code. Keep gorilla/mux outside your include rules: a build that places it inside them leaves the module off. When the module is off, Otherlode reads none of its routes as never called.

A router is declared when it serves its first request, never when you register a route, so a `mux.Router` that never serves declares nothing. The agent walks the router's routes at that moment, including the routes of every sub-router that `Subrouter` made. A route you add to a router after that is declared when that router serves its next request. A router that a route holds as its handler, such as `r.PathPrefix("/nest/").Handler(nested)`, declares its routes when it serves its first request, the same way. A router that a `net/http` `ServeMux` or another framework serves is a router of its own. gorilla/mux matches a route against the whole request path, so its templates are the paths you registered and lack only a prefix that `http.StripPrefix` removed.

A request counts for a route when a `mux.Router` that serves the request matched that route. The count comes before the `Use` middleware of the router runs, so a request that middleware answers still counts. The one exception is a request that mux would redirect: one to a `StrictSlash` route without `UseEncodedPath`, whose trailing slash differs from the route's template. These count nothing:

- A request that no route matched, including one that `NotFoundHandler` answers.
- A request that a route's method matcher refused, which gets a `405`, including one that `MethodNotAllowedHandler` answers.
- A request that `StrictSlash` redirects with a `301`. The request that follows the redirect counts. A route that also uses `UseEncodedPath` counts the `301` too, and so does a route in a sub-router of a `Path` route, such as `r.Path("/a").Subrouter()`, when the parent's `StrictSlash` sends the `301`.
- A call to `Match`, `Walk` or `Get`.

A route that has no handler, a route that holds a `*mux.Router` as its handler, and a route that `BuildOnly` or an error from its matchers made unmatchable are not declared, and a request they match counts nothing. A route with a sub-router, such as `PathPrefix("/api").Subrouter()`, is no route either. The routes of the sub-router are the routes. A route whose handler is a function, a wrapper or any other `http.Handler` counts every request it matches, even when that handler serves a router of its own. The routes inside that router count the request too.

A route is named by its verb and a template:

| Registered | Template |
|---|---|
| `Path("/orders")` | `/orders` |
| `Path("/orders/")` | `/orders` |
| `Path("/orders/{id}")` | `/orders/{id}` |
| `Path("/orders/{id:[0-9]+}")` | `/orders/{id}` |
| `PathPrefix("/files/")` or `PathPrefix("/files")` | `/files/*` |
| `Path("/")` | `/` |
| `Host("example.com")` alone, or `Methods("PATCH")` alone | `/*` |

A `Path` that ends in a literal `/*`, such as `Path("/files/*")`, has the template of `PathPrefix("/files")`, so the two are one route. The template drops a regular expression, a trailing slash and the host, so `{id:[0-9]+}`, `{id:[a-z]+}` and `{id}` in one place are one route, `/orders` and `/orders/` are one route, and so are the same path on two hosts. The counts of the merged routes add. The path includes the paths of the sub-routers above it: a route `/items` in a sub-router of `PathPrefix("/api")` is the template `/api/items`. `Queries`, `Headers`, `HeadersRegexp`, `Schemes` and `MatcherFunc` add no part to the template, so routes that differ only in them are one route. The agent sends the host and the path as registered, with the verb, as the verbatim template: `GET {sub}.example.com/hs`.

- **Verb.** A route with one method is that verb. `Methods("GET", "HEAD")` is `GET`. A route with other methods, or with none, is `*`. A route with several `Methods` calls holds the methods that all calls share. When none is left, the route matches nothing and is not declared.
- **Handler.** The handler you passed, before mux wraps it in middleware, named the way [a `net/http` handler function is](#what-the-agent-records-about-the-handler).
- **Registrant.** The agent sends none.

A route keeps the verb and the template it had when the agent declared it. Changing its methods or path later doesn't change the route or move its count. Two routes with the same verb and template are one route, in one router or in two, and the route names a handler only as far as its registrations agree: one class and no method for two functions of one class, and no handler for two classes. When one template has a `*` route and a verb route, they are two routes, and `* /x` counts the requests that match it, so it can read never called while `GET /x` is served.

A route without a handler is declared when it gets one.

The agent compares the functions of gorilla/mux that it reads with the ones it holds for gorilla/mux 1.7.0, 1.7.1, 1.7.2, 1.7.3, 1.7.4, 1.8.0 and 1.8.1. A release or copy of gorilla/mux with a change to a function it reads, a build that covers gorilla/mux and a build that places gorilla/mux inside your include rules leave the module off with `HOOK_UNMATCHED`. The reason says what kept gorilla/mux from being woven. The binary links and serves as it does without the agent.

Two shapes of route switch the module off with `ROUTES_NOT_COUNTED`, because a request then has no one route to count into. The module declares no route from then on, and the reason names the route's template:

- **A route with a handler and a sub-router.** `r.PathPrefix("/api").Handler(h)` followed by `Subrouter()` on that route. Give the handler a route of its own, and keep the route of the sub-router without a handler.
- **A route with a matcher after its sub-router.** `Subrouter()` followed by `Methods("GET")` or another matcher on the same route. Add every matcher before you call `Subrouter`.

Otherlode finds either shape when the router serves its first request, and when a router serves after you added the shape.

A router that a request reaches only through another router's `Match`, such as `r.MatcherFunc(api.Match).Handler(api)`, never serves, so its routes are never declared. A request that one of its routes matches switches the module off with `ADVICE_FAILED`, and the reason reads `a request matched a gorilla/mux route that has no counter`. Make `api` a sub-router with `Subrouter`, or give it a route of its own, such as `r.PathPrefix("/api/").Handler(api)`.

A router that serves on its own can also be reached through another router's `Match`. Then a route of `r` can serve a request that a route of `api` matched, in two ways:

- The outer route fails on its method, as `r.MatcherFunc(api.Match).Methods("GET")` does for a `POST`, and a later route of `r` with a handler serves the request. gorilla/mux 1.7.0 to 1.8.0 let any such later route that matches do this, and 1.8.1 lets only a later route with no matcher do it.
- The route of `api` that matched has no handler, so the outer route's handler serves the request.

The module then switches off with `ROUTES_NOT_COUNTED`, and the reason names the template of the route that served, such as `/*`. The same fix applies. When a `404` or a `405` answers such a request instead, from either router's `NotFoundHandler` or `MethodNotAllowedHandler` or from gorilla/mux itself, the request counts for the route that matched it.

The module holds up to 8,190 distinct routes. Past that, it switches off with `TOO_MANY_ROUTES`. A request that matches a route with no slot, or a failure while the agent declares a route, switches it off with `ADVICE_FAILED`.

## grpc-go

The agent declares and counts the methods of grpc-go servers in the `grpc-go` module, for `google.golang.org/grpc` 1.63.0 to 1.86.0. A release whose code differs from these leaves the module off with `HOOK_UNMATCHED`. It has no setting and needs no change in your code. Keep grpc-go outside your include rules: a build that places it inside them leaves the module off. When the module is off, Otherlode reads none of its methods as never called.

A method is declared when you register its service, with `Server.RegisterService` or a generated `RegisterXServer` function. The agent declares every method and every stream of the service, whether or not the server ever serves. A `grpc.Server` that you build and never serve declares its methods, and they read never called. grpc's own services are declared like yours: registering the health service declares `POST /grpc.health.v1.Health/Check`, and `reflection.Register` declares the reflection methods.

A call counts for a method when a server found the method in a service you registered. The count comes before the server's interceptors run, so a call that an interceptor rejects still counts. These count nothing and declare nothing:

- A call to a service or method the server doesn't hold, including one that an `UnknownServiceHandler` serves. A proxy built on `UnknownServiceHandler` shows no gRPC endpoints.
- A call with a malformed method name.

A method is named by the verb `POST` and the template `/pkg.Service/Method`, which is the service name and the method name as you registered them. The verbatim template is the same string, and the template kind is path. The agent doesn't change a name: a service name with `*` or `{` in it, or an empty one, is a template like any other. A unary method and a streaming method look the same, and so do the three kinds of stream.

Otherlode names an endpoint by its verb and template alone, so a gRPC method and an HTTP route with the same verb and template, such as `POST /pkg.Service/Method`, are one endpoint. A call through `Server.ServeHTTP` counts twice: in `net-http` for the `ServeMux` pattern that routed it, and in `grpc-go` for the method.

One service name registered on two servers is one method with one count, and the counts of both servers add. A copy of a `ServiceDesc` under another name declares its own methods under its own name, and each name counts apart, whether the copy is on the same server or on another.

- **Handler.** The handler class is the type of the implementation you passed to `RegisterService`, without the pointer, such as `example.com/shop/orders.Server`. A generic type names the generic type, not the instance. The agent sends no handler method. A nil implementation, or one whose type has no name, sends no handler.
- **Registrant.** The import path of the package of the first function on the stack that isn't in the root package `google.golang.org/grpc`. For a service that `protoc` generated, that is the generated package, such as `example.com/shop/orderspb`. For the health service it is `google.golang.org/grpc/health/grpc_health_v1`. For a service you register by calling `RegisterService` yourself, it is the package that made the call.

A method whose registrations name two handler classes or two registrant packages carries neither, as a [route](#what-the-agent-records-about-the-handler) does.

The agent compares the functions of grpc-go that it reads with the ones it holds for grpc-go 1.63.0 to 1.86.0. A release or copy of grpc-go with a change to a function it reads, a build that covers grpc-go and a build that places grpc-go inside your include rules leave the module off with `HOOK_UNMATCHED`. The reason says what kept grpc-go from being woven. The binary links and serves as it does without the agent.

The module holds up to 8,190 distinct methods, and each service name counts its methods apart. Past that, it switches off with `TOO_MANY_ROUTES`. A failure while the agent declares a service switches it off with `ADVICE_FAILED`.

## When the agent switches a module off

The `net/http`, `gin`, `echo-4`, `echo-5`, `chi-5`, `chi-1`, `gorilla-mux` and `grpc-go` modules can each switch themselves off, and one switching off doesn't stop the others. A module that is off counts no route and logs this warning once, with the reason:

```text
otherlode: warning: endpoint module net-http disabled itself: <reason>
```

The module name is `net-http`, `gin`, `echo-4`, `echo-5`, `chi-5`, `chi-1`, `gorilla-mux` or `grpc-go`.

Routes the module declared before it switched off stay in Otherlode's list, and their counts stop. Otherlode lists the module as disabled with its kind and reason, and doesn't read a route that module declared as never called. A `HOOK_UNMATCHED` from `echo-4` or `echo-5` does this for the routes of both echo modules, and one from `chi-5` or `chi-1` does it for the routes of both chi modules. One from `gorilla-mux` or `grpc-go` does it for the routes or methods of that module alone.

| Kind | What happened | What to do |
|---|---|---|
| `HOOK_UNMATCHED` | The build didn't weave `net/http`, gin, echo, chi, gorilla/mux or grpc-go. For `net/http`, its source isn't the one this release of otherlode-go read: a new Go release line, a patch release that changed the `net/http` code the agent reads, such as `ServeMux` or `http.Handle`, or a build that covers `net/http` does this. `go test -coverpkg=all` covers it and renames its files. For gin, a release or copy of gin with a change to a function the agent reads, a build that covers gin or a build that places gin inside your include rules does it. echo v4, echo v5, chi, gorilla/mux and grpc-go have the same causes. The binary links and serves as it does without the agent. | Build with a release of otherlode-go that reads your Go release and your gin, echo, chi, gorilla/mux and grpc-go releases. For `github.com/go-chi/chi`, move to chi 1.5.2 to 1.5.5 or to chi v5. For `github.com/gorilla/mux`, move to gorilla/mux 1.7.0 to 1.8.1. For `google.golang.org/grpc`, move to grpc-go 1.63.0 to 1.86.0. Name your own packages in `-coverpkg` instead of `all`. Keep gin, echo, chi, gorilla/mux and grpc-go outside your include rules. |
| `ROUTES_NOT_COUNTED` | `GODEBUG=httpmuxgo121=1` is set, in the environment, in a `//go:debug` line or in `go.mod`. `ServeMux` then matches routes by the rules of Go 1.21, which keep no pattern to count. The module declares nothing. For echo v5, an `Echo` uses a router that is neither echo's default router nor concurrent routers over it, and the reason names the router's type. The module declares no route from then on. For chi, one `*chi.Mux` is mounted under two different prefixes, or is mounted and also served on its own, and the reason names one of its mount patterns. For gorilla/mux, a route has a handler and a sub-router, or a matcher after its sub-router, or a route served a request that a router reached through `Match` had matched. The reason names the route's template, such as `/api/*`. | Remove the setting to count routes. Use echo's default router, or concurrent routers over it, to count echo v5 routes. Mount each chi router under one prefix, and serve a mounted router only through its mount. For gorilla/mux, give the handler a route of its own, add every matcher of a route before you call `Subrouter`, and reach a router through `Subrouter` or a route of its own rather than through `Match`. |
| `TOO_MANY_ROUTES` | The binary registered more distinct routes than the module holds: 8,191 in `net/http`, 8,190 in `gin`, `echo-4`, `echo-5`, `chi-5`, `chi-1`, `gorilla-mux` or `grpc-go`. The module can't count the last one, so it switches off whole and counts none. The route that found no slot, and every new route registered after it, is not declared. | Register fewer distinct verb and template pairs, or fewer services and methods for grpc-go. |
| `ADVICE_FAILED` | Recording or reading the routes failed. The module switches off, and `net/http`, gin, echo, chi, gorilla/mux or grpc-go goes on as it does without the agent. | Report it to Otherlode with the logged reason. |

To see the second case, run a binary the agent built with the setting:

```sh
GODEBUG=httpmuxgo121=1 OTHERLODE_EXPORT_URL=http://localhost:4319 ./shop
```

The agent logs `otherlode: warning: endpoint module net-http disabled itself: GODEBUG httpmuxgo121=1 makes net/http match routes by its Go 1.21 rules, which have no pattern to count`, and Otherlode lists `net-http` as disabled.

## What the agent changes in net/http

Every build through the agent compiles `net/http` with a few edits, since the agent declares a route where `ServeMux` accepts it, and counts it where `ServeMux` matches it. The edits keep each line where it was, so a stack trace through `net/http` reads the same, and they add no exported identifier and no method. The build compares each function it edits with the copy of that function it holds for your Go release, and edits nothing when one differs. A race build counts in a function that the race detector skips, so the counter hides no race in your code.

A request pays for a field load, a bounds check and an increment. It takes no lock and allocates nothing. Registering a route takes a lock.
