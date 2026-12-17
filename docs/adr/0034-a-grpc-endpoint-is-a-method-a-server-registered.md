---
status: accepted, follows ADR 0029 and ADR 0031
---

# A gRPC endpoint is a method a server registered

Decided on 2026-12-17 in the chunk 13 grilling. A Fable agent approved it in Luke's place, and three spikes checked it. *Revisit* marks a decision that shapes a dead-code claim.

The Java agent counts no gRPC endpoint. It sends a `grpc-server` marker only, so this record breaks new ground. grpc-go registers a service with `Server.RegisterService`, which `register` turns into a `serviceInfo` in `s.services`. Up to v1.83 it maps each method and stream name to a pointer into the caller's `ServiceDesc` arrays. From v1.84 a unary method gets a fresh `StreamDesc` that grpc allocates for each server. `handleStream` splits the method name and finds the desc in those maps. `RegisterService` after `Serve` is fatal, so every service is registered before the first call. ADR 0029's rule carries over: a body set, not a version, a stamp on any mismatch, the completeness check and a CI canary.

## Module

- **The module is `grpc-go`**, with endpoint ids from 57344, the next free block of 8192, and a `tableFormat` bump. It is the only module for its framework, so the server's framework join needs no entry for it. The server covers the `go-grpc` marker from the first release that holds the module.
- **It reads grpc-go v1.63.0 to v1.86.0.** Hashed over the declarations of `server.go` that the weave reads, the range falls into six body sets, and the golden generator fixes the final count. `handleStream` changes about every fifth release.
- **The edits are chosen by the matched set.** Up to v1.83 the hit reads the `methods` and `streams` maps; from v1.84 only `streams`, with grpc's unary descs. One module and one id base carry both edit lists. The canary builds against the newest release on a schedule. A new release parks the module only when it needs new weave code, as for chi.
- **The glue is ADR 0029's, as gin's is, with a `sync.Mutex`.** The `server.go` of all sixty releases in the range imports `sync`, `strings`, `reflect`, `runtime` and `net/http`, so the glue adds no import beyond `unsafe`. Every package-level variable it adds is static, so it adds no init work. Spike 3 compared `google.golang.org/grpc..inittask` built plain and woven on v1.63.0 and v1.86.0: the same size and the same `R_INITORDER` edges. The build's canary pins it.
- **Under `-race` the hit goes through a `//go:norace` function** (ADR 0009), since concurrent calls on one method would race on the plain increment.

## Declared *(revisit)*

- **At registration,** on the line before the store into `s.services`, after both of `register`'s `Fatalf` checks. Every method and stream of the desc is declared, whether or not the server ever serves.
- **The slots are set before the store.** `handleStream` reads `s.services` without `s.mu`, so a service stored first could be served with no slots, and the hit would panic. The review found this window for a registration after `Serve`.
- **A registration that `Fatalf` stops declares nothing.** Under a logger whose `Fatalf` returns, grpc stores the service anyway, a duplicate or one after `Serve`, and the line before the store declares it, since it serves.
- **grpc's own services,** such as health and reflection, are declared like any other. The application chose to register them.

## Identity *(revisit)*

- **Verb `POST`, both templates `/pkg.Service/Method`, kind `PATH`.** No wire change. Every gRPC call is an HTTP/2 `POST` to that path, so the identity is true, and the framework field tells a gRPC method from an HTTP route.
- **A unary method and a stream look the same.** The wire has no field for the stream kind.
- **The identity merges with an HTTP route `POST /pkg.Service/Method`,** since identity carries no module. The docs say so.
- **The name is sent as registered,** with no normalising. A name that holds `*` or `{`, or an empty name, is a template like any other.

## The slot lives off the exported types *(revisit)*

- **Each registration keeps its own slots.** `serviceInfo` gains unexported fields: the base address of each desc array and a slot for each desc.
- **The hit indexes the slots by the desc pointer's offset.** It costs a load, a subtract, a shift or multiply, a bounds check and an increment, with no map, call, allocation or atomic. Spike 1 read the assembly on v1.63.0 and v1.86.0: the only calls on the hit's line are grpc's own map lookup and the cold bounds-check panic.
- **From v1.84, grpc's unary descs move into a slice the service keeps.** `register` copies each one into that slice and maps the name to the copy. Only grpc holds these descs, so nothing outside sees the move. One unsigned compare tells the caller's stream array from that slice.
- **An alias desc gets its own slots.** A copy of a `ServiceDesc` under a new name shares the arrays, and each registration still counts under its own name. One desc registered on two servers counts under one identity.
- **Spike 1 passed** on go1.26.12 and go1.27.5, plain and `-race`, where checkptr stays silent. The test covered an alias desc, a shared desc, unary and stream calls, and a GC between calls.

## The hit *(revisit)*

- **The hit sits in `handleStream`'s found branches,** before interceptors. A call that an interceptor rejects still counts.
- **`UnknownServiceHandler`, an unknown method and a malformed name** declare and count nothing. A proxy built on `UnknownServiceHandler` shows no gRPC endpoints.
- **A call through `Server.ServeHTTP` counts twice:** in `net-http` at the `ServeMux` pattern, and in `grpc-go` at the method. Both are true.

## Handler join *(revisit)*

- **`handler_class` names the type of the registered implementation,** always. A nil implementation sends no class.
- **No `handler_method`.** In spike 2, one grpc v1.86.0 binary on go1.27.5 already kept every exported method of the implementation, and a `MethodByName` lookup added no symbol but its own. But a method promoted from an embedded `UnimplementedXServer`, or a value method reached through a pointer, resolves to an `<autogenerated>` wrapper. So the join is by class only.
- **The registrant is the first frame whose function is not in grpc's root package,** read through `runtime.CallersFrames` so inlined frames count, and matched by the function prefix `google.golang.org/grpc.`, as gin's glue does. That is usually the generated `pb` package. `grpc_health_v1` and the reflection packages are not the root package, so they are the registrant for grpc's own services. Under server ADR 0111 a route is outside only when the rules cover neither the class nor the registrant, so an implementation inside the rules behind a `pb` package outside them stays the adopter's own.

## Considered options

- **An unexported slot field on `MethodDesc` and `StreamDesc`.** Rejected: an alias desc shares the arrays, so two identities would share one slot and one could read never called. A positional literal of either struct would also stop compiling. ADR 0029 and ADR 0033 reject a change that breaks an adopter's build.
- **A map from name to slot read on the hit.** Rejected: the hot path has no map.
- **Wrap each handler to count.** Rejected: it adds a call to every hit and changes the handler pc that stack traces show.
- **A copy of every desc into a container that holds the slot.** Kept as the fallback had spike 1 failed. A `Handler` changed in the desc after registration would not be seen.
- **A new template kind for gRPC methods.** Rejected: it is a wire change through the agent schema, the collector bindings and the server, and `POST` with a path is already true.
- **Declare when the server serves,** as chi and mux do. Rejected: chi and mux wait because they cannot know the template earlier, and gRPC can.
- **A catch-all endpoint for `UnknownServiceHandler`.** Rejected: it is a 404 handler, not a method.
- **The method from `MethodByName`, unwrapped through embedded fields.** Not tried. It could name the declared method behind a wrapper. *Revisit* if a class-only join proves too coarse.

## Consequences

- A woven grpc's `serviceInfo` gains unexported fields, and from v1.84 its unary descs live in a slice. No exported type changes.
- A test server that registers and never serves declares its methods, and they read never called.
- An unimplemented method served by an embedded `UnimplementedXServer` is declared and counts when called.
- The completeness check lists the stores into `methods` and `streams`, the plain aliases and returns of either map, and the `serviceInfo` values made by a literal, `new` or `var`. A list that differs from the set's leaves the module unwoven. Other forms are not caught, such as a pointer to a map, a map held in another literal or a `make` of `serviceInfo` values, and nor is a new function that reads a map and dispatches a call without the four dispatch functions. No release in the range has one; such a function would serve its calls uncounted.
- On a zero-value `grpc.Server`, whose `services` map is nil, the methods are declared before the store panics. An application that recovers that panic shows methods it never serves.
- An implementation type declared inside a function sends a class name that no compiled symbol carries, so its join misses, as gin's does.
- The tests weave one release of each body set. The golden generator reads every release's root package from the module proxy's zips, since the module cache has no room for all sixty releases.

## Open for Luke

None of these blocks the build. Each gates the first release that holds the module.

- **The identity `POST` with a path, kind `PATH`.** A later gRPC kind would orphan every stored endpoint.
- **The module name `grpc-go`.**
- **Declared at registration,** so a server that never serves publishes endpoints.
- **The slot mechanism.**
- **The join by class only, and the `pb` package as registrant.** Both shape the outside judgement.

## Amended on 2026-12-17: Luke accepted the open items

Luke accepted every item this record leaves open for him, as written. The record stands unchanged, and nothing open for Luke here gates the first release any longer.
