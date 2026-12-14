---
title: Call edges
description: Which references between your functions the Go agent records as call edges, which it leaves out, and the warnings it prints when it can't send them.
order: 50
---

A function with zero hits may have zero hits only because its one caller has zero hits too. So the agent also records which functions in your code each function refers to. Otherlode joins those references into a call graph and groups never-hit functions into [unreached clusters](/docs/server/unreached-clusters).

## What a call edge is

A call edge is one function's reference to another function, method or closure. `otherlode-go` reads it from the type-checked source when it compiles the caller's package, and the agent sends it with the caller's entry counter. The agent counts nothing per call, so edges add no cost to a request. An edge says that the caller's code can reach the callee, not that it did. The hit counts say what ran.

Only your code is in the graph. The agent records an edge only when the callee's package is inside your include rules, or is the caller's own package. A call into the standard library or a dependency leaves no edge.

## Which code shapes make an edge

Each of these records an edge from the function that contains it.

| Code shape | Edge |
|---|---|
| A call to a function or method, including one through `go` or `defer` | A call edge to the callee. |
| A method promoted from an embedded type | An edge to the method of the type that declares it. |
| A function value, method value or method expression | A creation edge to the function or method. |
| A closure | A creation edge to the closure. |
| A call to a generic function, or to a method of a generic type | An edge to the generic function or method, whatever the type arguments. |

A creation edge reaches its target the way a call does. A closure's own references are edges from the closure, not from the function that contains it. A function that refers to one callee twice, once by a call and once as a value, sends both edges.

## What makes no edge

- **A call through an interface.** The agent sends the call, but no type says which interfaces it implements, so the edge reaches no method.
- **A call through an anonymous interface or a type constraint.** The agent sends no edge.
- **A reference in a package-level variable's initialiser**, such as `var _ = register(handler)`. The reference sits in no function, so it has no caller.
- **A reference in code the compiler drops**, such as the body of `if false` or a statement after `return`. That code is not part of your binary.
- **A call through a variable that holds a function.** The callee is whatever the variable holds when the call runs, so the edge is the one that created the value.

Because of these gaps, an empty list of callers does not mean nothing calls a Go function. The [unreached clusters](/docs/server/unreached-clusters) page says how Otherlode reads a Go function with no callers.

## Warnings

When a call edge names a function that no package in the binary declares, the agent leaves the edge out and prints this once when it starts:

```
otherlode: warning: 3 call edges name a function the manifests do not declare, so they are not reported
```

When a type or a file's functions fit the ingest limits only without their call edges, the agent reports their counters without the edges and prints:

```
otherlode: warning: example.com/shop/internal/store.Store is reported without its call edges: with them its manifest entries exceed the ingest limits on encoded bytes or elements
```

The first warning means the agent named a function differently from its own counter, which is a bug in the agent. The second needs a type or file far larger than any in the Go standard library, whose largest type uses under 5% of the limits.
