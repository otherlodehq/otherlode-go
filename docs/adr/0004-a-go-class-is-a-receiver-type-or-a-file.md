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

## Amendment: names follow the release that builds the binary

Added on 2026-12-09, while building chunk 1, and confirmed with Luke on 2026-12-10.

The first test of compiler names had no closure inside a range-over-func loop. With one, go1.26.11 and go1.27.5 disagree. Go 1.26 numbers such a closure in its function's own sequence (`outer.func2`). Go 1.27 makes the loop body a scope of its own (`outer-range1.1`), and numbers the function's later closures without it. So the tool names closures as the compiler that builds the binary does, and asks that compiler its release. Upgrading Go from 1.26 to 1.27 resets the history of closures inside range-over-func loops, and of the closures after them in the same function.

Inlining also renames closures. When the compiler inlines a function that holds closures, the copies get names such as `outer.outer.func1.func8`, and a stack trace shows that name. The manifest keeps the name the closure has when not inlined, and the copy's counts go to it, since its probe is the same increment. The canary test compares names with inlining off.
