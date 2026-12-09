---
status: accepted
---

# A Go class is a receiver type or a file, and names follow the compiler

Decided on 2026-12-09 with Luke, in the chunk 1 grilling.

The wire and the server key a method's history on its class, name and descriptor. Go has no classes, so the agent reports a Go class: a method's receiver type (`example.com/shop/orders.Service`), or, for a function with no receiver, its source file (`example.com/shop/orders/place.go`). A closure belongs to the Go class of its function, and a package-level variable's closure to its file.

The descriptor is the signature with types only, such as `func(context.Context, string) error`. Parameter names go in `parameter_names`, so renaming a parameter keeps history and changing a type does not, as in Java.

Closures and `init` functions carry the compiler's own names: `outer.func1`, `outer.func2.1`, `init.0`, `init.func1`, `outer-range1` and `Map[...].func1`. They were the same on go1.26.11 and go1.27.5. A canary test compares them with `runtime.FuncForPC` on each supported Go release.

## Considered options

- **The package as the class.** Rejected. A class is never split across manifest chunks, and a chunk holds at most 5,000 entries. `otherlode-server`'s `internal/store` would hold about 8,000 probes once branches are probed.
- **The receiver type, and the package for free functions.** Rejected: that package's 465 free functions come close to the limit.
- **The file for everything.** Rejected: moving a method between files, common in Go, would reset its history.
- **An empty descriptor,** since Go has no overloads. Rejected: the server renders signatures from the descriptor, and a type change in Go usually is a change of meaning.

## Consequences

- Moving a free function to another file resets its history, as moving a Kotlin top-level function does.
- Editing a function to add a closure renumbers the closures after it, so their history resets, as Java's lambda numbering does.
