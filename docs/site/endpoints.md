---
title: Endpoints
description: Which Go routers and frameworks the agent counts endpoints for, when a request counts, how an endpoint is named, and why one can be missing or read as never called.
order: 40
---

The agent lists the routes your service registers and counts the requests that each one receives, so you can see which ones nobody calls. For a gRPC server it does the same with methods. There is nothing to set up beyond [building with the agent](build), and routes count wherever your code registers them, because the include rules don't apply to them.

Before you delete an endpoint that reads as never called, check [when a request counts](#when-a-request-counts). If something answers the request before it reaches the route, such as a cache or a login check, the route shows zero although clients use it.

## Supported frameworks

Each framework has a module. The module's name is what you see in the logs and in Otherlode.

| Framework | Module | Releases |
|---|---|---|
| [`net/http`](#nethttp)'s `ServeMux` | `net-http` | Go 1.26 and 1.27 |
| [gin](#gin), `github.com/gin-gonic/gin` | `gin` | 1.9.0 to 1.12.0 |
| [echo](#echo) v4, `github.com/labstack/echo/v4` | `echo-4` | 4.11.0 to 4.16.6 |
| echo v5, `github.com/labstack/echo/v5` | `echo-5` | 5.0.0 to 5.5.0 |
| [chi](#chi) v5, `github.com/go-chi/chi/v5` | `chi-5` | 5.0.0 to 5.5.0 |
| chi before v5, `github.com/go-chi/chi` | `chi-1` | 1.5.2 to 1.5.5 |
| [gorilla/mux](#gorillamux), `github.com/gorilla/mux` | `gorilla-mux` | 1.7.0 to 1.8.1 |
| [grpc-go](#grpc-go), `google.golang.org/grpc` | `grpc-go` | 1.63.0 to 1.86.0 |

The build adds the counting to the framework's own source, so the agent has to know that source. A module [switches itself off](#when-the-agent-switches-a-module-off) when the build uses a release it doesn't know or a patched copy, when a cover build includes the framework, as `go test -coverpkg=all` does, or when your include rules cover the framework.

If you use another router, see [framework markers](#framework-markers).

## When a request counts

A request counts once the router has matched it to a route, so a request whose handler fails still counts. These count nothing:

- A request that no route matches, or that matches a path but not its method. The router answers those with `404` or `405`, or with your own not-found handler.
- A redirect that the router sends by itself, for example to add a trailing slash.
- A request that something in front of the router answers.

Middleware that you add to the router itself can run before or after the count. When it runs before and answers the request, as a login check does, the route doesn't count:

| Framework | Runs before the count | Runs after it |
|---|---|---|
| gin | | All middleware |
| echo | Middleware added with `Pre` | All other middleware |
| chi | `Use` middleware of the router that holds the route, and all middleware on the way to that router | Middleware that `With` or `Group` adds to the route itself |
| gorilla/mux | | All middleware |
| grpc-go | | Interceptors |

A request that passes through two routers counts on a route of each. An example is a gin engine that you register on a `ServeMux`.

## How an endpoint is named

An endpoint is a verb and a route template, such as `GET /orders/{id}`. Nothing else is part of its identity, so routes that differ only in something else are one endpoint, and their counts add up. That includes routes that differ by host, query or header, the same route on two routers or servers, and the same route in two frameworks.

A route that takes any method has the verb `*`, which Otherlode shows as `ANY`. If a path has both a `*` route and a `GET` route, the `*` route counts only the requests that `GET` didn't take, so it can read as never called while the path is busy.

Frameworks spell the same path in different ways, so the agent rewrites each into one form:

| You register | Template |
|---|---|
| `/orders/{id}` in `net/http`, `/orders/:id` in gin and echo, `/orders/{id:[0-9]+}` in chi and gorilla/mux | `/orders/{id}` |
| `/files/{path...}` in `net/http`, `/files/*path` in gin, `/files/*` in echo and chi, `PathPrefix("/files")` in gorilla/mux | `/files/*` |
| `/orders/` in `net/http`, which matches every path below it | `/orders/*` |
| `/` in `net/http`, which matches everything | `/*` |
| `/orders/{$}` and `/{$}` in `net/http` | `/orders` and `/` |
| `/orders/` in the other frameworks | `/orders` |
| `example.com/orders` in `net/http` | `/orders` |
| `/orders/\:cancel` in echo, and in gin 1.11.0 and later | `/orders/:cancel` |

The template includes the prefixes of the groups, sub-routers and mounts that hold the route. It doesn't include a prefix that `http.StripPrefix` removes before the router sees the request.

The pattern as you registered it is kept beside the template, for display.

## When a route is declared

A route that the agent has seen registered is **declared**, and a declared route with no requests is never called. When that happens depends on the framework:

- **`net/http`, gin, echo and grpc-go**: as soon as you register the route. A router that you build and never serve still declares its routes, and they read as never called.
- **chi and gorilla/mux**: when the router gets its first request. A router that never gets one declares nothing, so its routes are missing from the list. A route that you add after that is declared too, at once in chi and at the router's next request in gorilla/mux.

Routes that a library registers are declared as well, such as `/debug/pprof/` from `net/http/pprof`. Otherlode lists them apart as [outside routes](/docs/server/findings#outside-routes).

## net/http

Every `http.ServeMux` counts, including `http.DefaultServeMux` and the ones that libraries build. A server whose handler isn't a `ServeMux` declares no `net/http` routes.

- A `HEAD` request that a `GET` pattern serves counts on the `GET` endpoint.
- A call to `ServeMux.Handler` counts as a request, since code can look a handler up and call it directly. Code that calls `Handler` and then `ServeHTTP` for the same request counts it twice.
- With `GODEBUG=httpmuxgo121=1`, whether in the environment, a `//go:debug` line or `go.mod`, `ServeMux` uses its Go 1.21 rules and the agent can't count. The module switches itself off.

## gin

- `Any` is one endpoint with the verb `*`. `Match` is one endpoint for each method you name.
- `Static`, `StaticFS`, `StaticFile` and `StaticFileFS` are `GET` endpoints, and `HEAD` requests to them count there. A request counts even when the file doesn't exist. A `HEAD` route that you register yourself is an endpoint of its own.
- A request that you pass on again with `Engine.HandleContext` counts again, on the route it reaches.
- `NoRoute` and `NoMethod` handlers aren't endpoints.

## echo

This covers echo v4 and v5. Routes that you add on `Echo`, on a `Group`, with `Router().Add` or for a virtual host all count.

- `Any` is one endpoint with the verb `*`. `Match` is one endpoint for each method you name.
- `Static` and `StaticFS` are `GET` endpoints for the files below the prefix, such as `/assets/*`. From echo 4.16.6 and 5.4.7, echo also registers the prefix itself, `/assets`, as a second endpoint. Older releases register `/assets*`.
- On echo 5.3.0 and later with `AutoHandleHEAD`, a `HEAD` request that a `GET` route serves counts on the `GET` endpoint.
- `RouteNotFound` routes aren't endpoints. Neither they nor echo's own answers to `OPTIONS` count anything.
- On echo v4, a call to `Router.Find` from your own code counts as a request.
- A route that you take out with `Router.Remove` in echo v5 stays in the list, and its count stops.

**Replacing a route.** echo matches parameters by position, so registering `/users/:id` after `/users/:name` replaces the first handler without an error. Registering the same path twice does the same, unless an echo v5 router refuses it with an error. The requests then count on the endpoint that was registered first, and there is no second endpoint. [The handler](#the-handler) says what the endpoint then names.

**Custom routers in echo v5.** The agent counts only echo's default router, on its own or inside `NewConcurrentRouter`. If you create an `Echo` with a router of your own type, the module switches itself off for every `Echo` in the process.

## chi

**Mounted routers.** The routes of a `*chi.Mux` that you mount are endpoints, with the mount's prefix. The mount itself isn't one. Keep each router in one place: a router that is mounted under two prefixes, or that is mounted and also served on its own, switches the module off.

**Other handlers on a prefix.** A mount of any other handler is one endpoint, `* <prefix>/*`, that counts everything that reaches it. That includes a chi router inside a wrapper, as in `Mount("/api", wrap(sub))`, or behind `Handle("/api/*", sub)`. The routes of `sub` are then endpoints as well, declared when its first request arrives, and the request counts on both. If several prefixes lead to such a `sub`, all of its requests count under the first one that was used.

`Handle` doesn't remove the prefix from the path that `sub` matches. So with `Handle("/api/*", sub)`, a route `/api/orders` in `sub` is listed as `/api/api/orders`, just as chi's own `RoutePattern()` returns it.

- `Handle` and `HandleFunc` are one endpoint with the verb `*`.
- A `HEAD` request that `middleware.GetHead` serves from a `GET` route counts on the `GET` endpoint.
- Lookups with `Match` and `Find` count nothing.
- If you register a route again after the router's first request, the new handler's requests count on the same endpoint.

### chi before v5

Otherlode treats `chi-5` and `chi-1` as one framework, so a module that the build couldn't add stops never-called claims for the routes of both. That can catch you out through a dependency: if one of your libraries still links `github.com/go-chi/chi` 1.5.0, 1.5.1 or a v2 to v4 release, the routes of your own chi v5 router get no never-called claims either. Move every requirement of `github.com/go-chi/chi` in your build to 1.5.2, 1.5.3, 1.5.4 or 1.5.5, or move to v5.

A route keeps its history when you move between the two modules, because its name stays the same.

## gorilla/mux

**The verb.** A route with one method has that verb, and `Methods("GET", "HEAD")` is `GET`. A route with any other combination of methods, or with none, has the verb `*`.

**The template.** `Host`, `Queries`, `Headers`, `Schemes` and `MatcherFunc` aren't part of it. A route that has only those is `/*`.

- The routes of a `Subrouter` are endpoints, and the route you called it on isn't. The same goes for a `*mux.Router` that you pass to `Handler`. If you wrap that router first, the outer route is an endpoint too, and the request counts on both.
- A route with no handler isn't declared until it gets one. A `BuildOnly` route, or one whose matchers have an error, is never declared.
- A `301` that `StrictSlash` sends counts nothing, and the request that follows it does. The `301` counts too when the route uses `UseEncodedPath`, or when it is in a sub-router of a `Path` route and the parent's `StrictSlash` sends it.
- An endpoint keeps the verb and template that it was declared with, even if you change the route's methods or path later.

Three ways of building routes leave the agent unable to tell which route a request used, and [switch the module off](#when-the-agent-switches-a-module-off):

| What you wrote | What to write instead |
|---|---|
| A route with both a handler and a sub-router: `r.PathPrefix("/api").Handler(h)`, then `Subrouter()` on the same route | Give the handler a route of its own |
| A matcher after `Subrouter()` on the same route, such as `Methods("GET")` | Add every matcher before you call `Subrouter` |
| A router that is reached through another router's `Match`, such as `r.MatcherFunc(api.Match).Handler(api)` | Make `api` a sub-router, or give it a route: `r.PathPrefix("/api/").Handler(api)` |

The first two are found when a router serves. The third is found when a request takes that path. If a `404` or `405` answers such a request, it counts on the route that `Match` found.

## grpc-go

A method is an endpoint with the verb `POST` and the template `/pkg.Service/Method`. Unary and streaming methods look the same.

Every method of a service is declared when you register the service, whether by a generated `RegisterXServer` function or by `RegisterService`. That includes grpc's own health and reflection services. A service that you register on two servers has one count per method.

- A call that an interceptor rejects still counts, because interceptors run after the count.
- A call to a method that no registered service has counts nothing, even if an `UnknownServiceHandler` serves it. So a proxy built on that handler shows no gRPC endpoints.
- A call through `Server.ServeHTTP` counts twice: on the gRPC method, and on the `net/http` pattern that led to it.

## The handler

The agent names the function or type that serves each endpoint, and Otherlode links the endpoint to that function's own count. An endpoint with no handler still counts requests.

| Framework | Handler |
|---|---|
| `net/http`, chi, gorilla/mux | The function you registered, or the type whose `ServeHTTP` runs |
| gin | The last function in the chain |
| echo | The function you registered |
| grpc-go | The type that implements the service, with no method |

- Functions are named as [methods and branches](methods-and-branches#which-class-a-function-belongs-to) describes: a plain function by its file, a method by its type.
- A handler that you wrap in middleware yourself, as in `otelhttp.NewHandler(h, "orders")`, names the wrapper. One adapted with `gin.WrapH` or `echo.WrapHandler` names gin's or echo's own function.
- A handler outside your include rules has a class and no method, since the agent doesn't count it. A function literal written inside a generic function, or inside a method of a generic type, has no method either. On Go 1.26 the same can happen to any function literal of yours, when the compiler inlined the function that returns it.
- If one endpoint is registered several times with different functions of one class, it has the class and no method. If the classes differ, or the packages that registered it do, it has no handler.

The agent also reports which package registered the route, except for chi and gorilla/mux. Otherlode uses it to tell your routes from a library's. See [outside routes](/docs/server/findings#outside-routes). A gRPC service counts as registered by the package that holds its generated `RegisterXServer` function.

## When the agent switches a module off

When a module can't count correctly, it switches itself off for the rest of the process. Your application and the other modules carry on. The agent logs:

```text
otherlode: warning: endpoint module <name> disabled itself: <reason>
```

**Treat that module's endpoints as unknown.** The ones it had declared stay in the list, but their counts have stopped, so a zero says nothing. Otherlode doesn't claim them as never called, and one affected run is enough. [When an endpoint module switched itself off](/docs/server/findings#when-an-endpoint-module-switched-itself-off) says how long that lasts and how to see findings again after you fix the build.

| Kind | Cause | What to do |
|---|---|---|
| `HOOK_UNMATCHED` | The build couldn't add the counting. The framework or Go release isn't a [supported](#supported-frameworks) one, its source was changed, a cover build included it, or your include rules cover it. `echo-4` and `echo-5` affect each other here, and so do `chi-5` and `chi-1`. | Use a supported release, or a release of `otherlode-go` that supports yours. Name your own packages in `-coverpkg` instead of `all`. Take the framework out of your include rules. |
| `ROUTES_NOT_COUNTED` | The routes are built in a way the agent can't follow: `GODEBUG=httpmuxgo121=1` for [`net/http`](#nethttp), a [custom echo v5 router](#echo), a [chi router in two places](#chi), or one of the [gorilla/mux cases](#gorillamux). The reason names the router, mount or route. | Change the routes as the framework's section says. |
| `TOO_MANY_ROUTES` | The process registered more endpoints than the module can hold, which is 8,191 for `net-http` and 8,190 for each of the others. | Register fewer distinct routes. |
| `ADVICE_FAILED` | The module failed while it was working. | If the reason is `a request matched a gorilla/mux route that has no counter`, see the [gorilla/mux cases](#gorillamux). Otherwise report it to Otherlode with the reason. |

These reasons are the ones you are most likely to see with `HOOK_UNMATCHED`:

```text
otherlode-go has read no net/http source for go1.28
net/http server.go, pattern.go and csrf.go are not among the files the compiler received
gin was compiled in a cover build, which rewrites its files
gin is inside the include rules, which weave its source, so its routes are not counted
the body of Mux.ServeHTTP in chi does not match the one otherlode-go read for chi 1.5.2 to 1.5.5
```

## Framework markers

A service on a router with no module reports no endpoints, or only a catch-all such as `* /*` when a `ServeMux` sits in front of it. To help you tell that apart from a service with no routes, the agent reports a marker when your binary links one of these packages. Otherlode [shows it](/docs/server/inventory#framework-markers) with the service's endpoints.

| Marker | Package |
|---|---|
| `go-gin` | `github.com/gin-gonic/gin` |
| `go-chi` | `github.com/go-chi/chi`, `github.com/go-chi/chi/v5` |
| `go-echo` | `github.com/labstack/echo`, `github.com/labstack/echo/v4`, `github.com/labstack/echo/v5` |
| `go-gorilla-mux` | `github.com/gorilla/mux` |
| `go-grpc` | `google.golang.org/grpc` |

A marker says only that the binary links the package. A service that uses gRPC as a client reports `go-grpc`. A binary on echo before v4 reports `go-echo`, and none of its routes are counted. For any router that isn't in the table there is no marker.
