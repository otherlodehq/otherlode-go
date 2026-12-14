---
title: Endpoints
description: How the Go agent finds and counts the routes of net/http's ServeMux, how it names a route and its handler, and when it switches the module off.
order: 40
---

The agent lists the routes that every `http.ServeMux` in your binary accepts and counts the requests each one receives, so a route that no request reached reads as never called. It counts `net/http` only. It is separate from the [method and branch counters](methods-and-branches). It reports a route wherever the code that registered it lives, including the ones `net/http/pprof` and `expvar` register.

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

The agent sends the include rules the binary was built with on every report. Together with the registrant, they let Otherlode tell a route your code registers from one a library registers, such as `/debug/pprof/`.

## Frameworks the agent doesn't count

The agent counts the routes of `net/http`'s `ServeMux` and no other router. When the binary links one of these packages, the agent reports a framework marker, so that Otherlode doesn't read the service as one that serves no routes:

| Marker | Package |
|---|---|
| `go-gin` | `github.com/gin-gonic/gin` |
| `go-chi` | `github.com/go-chi/chi`, `github.com/go-chi/chi/v5` |
| `go-echo` | `github.com/labstack/echo`, `github.com/labstack/echo/v4`, `github.com/labstack/echo/v5` |
| `go-gorilla-mux` | `github.com/gorilla/mux` |
| `go-grpc` | `google.golang.org/grpc` |

A marker says the binary links that package. It doesn't say the service serves routes with it: a service that uses gRPC only as a client reports `go-grpc`. A binary that links a subpackage alone, such as `google.golang.org/grpc/codes`, reports no marker. The agent reports a marker whatever the `net/http` module does.

## When the agent switches the module off

The `net/http` module can switch itself off. It then counts no route and logs this warning once, with the reason:

```text
otherlode: warning: endpoint module net-http disabled itself: <reason>
```

Routes the module declared before it switched off stay in Otherlode's list, and their counts stop. Otherlode lists the module as disabled with its kind and reason, and doesn't read a route that module declared as never called.

| Kind | What happened | What to do |
|---|---|---|
| `HOOK_UNMATCHED` | The build left `net/http` as it was, because its source isn't the one this release of otherlode-go read. A new Go release line, a patch release that changed the `net/http` code the agent reads, such as `ServeMux` or `http.Handle`, or a build that covers `net/http` does this. `go test -coverpkg=all` covers it and renames its files. The binary links and serves as it does without the agent. | Build with a release of otherlode-go that reads your Go release. Name your own packages in `-coverpkg` instead of `all`. |
| `ROUTES_NOT_COUNTED` | `GODEBUG=httpmuxgo121=1` is set, in the environment, in a `//go:debug` line or in `go.mod`. `ServeMux` then matches routes by the rules of Go 1.21, which keep no pattern to count. The module declares nothing. | Remove the setting to count routes. |
| `TOO_MANY_ROUTES` | The binary registered more than 8,191 distinct routes. The module can't count the last one, so it switches off whole and counts none. The route that found no slot may be absent from the declared routes. | Register fewer distinct verb and template pairs. |
| `ADVICE_FAILED` | Recording a registration failed. The module switches off, and the registration itself goes on as it does without the agent. | Report it to Otherlode with the logged reason. |

To see the second case, run a binary the agent built with the setting:

```sh
GODEBUG=httpmuxgo121=1 OTHERLODE_EXPORT_URL=http://localhost:4319 ./shop
```

The agent logs `otherlode: warning: endpoint module net-http disabled itself: GODEBUG httpmuxgo121=1 makes net/http match routes by its Go 1.21 rules, which have no pattern to count`, and Otherlode lists `net-http` as disabled.

## What the agent changes in net/http

Every build through the agent compiles `net/http` with a few edits, since the agent declares a route where `ServeMux` accepts it, and counts it where `ServeMux` matches it. The edits keep each line where it was, so a stack trace through `net/http` reads the same, and they add no exported identifier and no method. The build compares each function it edits with the copy of that function it holds for your Go release, and edits nothing when one differs. A race build counts in a function that the race detector skips, so the counter hides no race in your code.

A request pays for a field load, a bounds check and an increment. It takes no lock and allocates nothing. Registering a route takes a lock.
