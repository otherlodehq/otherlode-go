---
title: Call edges
description: Which references between your functions the Go agent records as call edges, which it leaves out, how to mark a run's edges as recorded, and the warnings it prints.
order: 50
---

A function with zero hits may have zero hits only because its one caller has zero hits too. So the agent also records which functions in your code each function refers to. Otherlode joins those references into a call graph. A run that [marks its call edges as recorded](#marking-call-edges-as-recorded) also lets Otherlode call a never-hit function uncalled and group never-hit functions into [unreached clusters](/docs/server/unreached-clusters).

## What a call edge is

A call edge is one function's reference to another function, method or closure. `otherlode-go` reads it from the type-checked source when it compiles the caller's package, and the agent sends it with the caller's entry counter. The agent counts nothing per call, so edges add no cost to a request. An edge says that the caller's code can reach the callee, not that it did. The hit counts say what ran.

Only your code is in the graph. The agent records an edge only when the callee's package is inside your include rules, or is the caller's own package. A call to a function or a concrete method in the standard library or a dependency leaves no edge. A call through such a package's interface is covered under [Calls through interfaces](#calls-through-interfaces).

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

## Edges from test files

A test run also records edges from the functions of your `_test.go` files, under the same rules. Otherlode shows them as test callers of a function in the same service. [Test runs](test-runs#test-files) says how a test run reaches a production service and what the edges leave out.

## Calls through interfaces

The agent sends, for each type in your code, the interfaces declared in your include rules that the type implements. A call through such an interface reaches the method of each of those types with the same name and the same signature. A type implements an interface when its method set covers it, including the pointer receiver's methods and the methods it promotes from embedded types. The edge names the type that declares the method body.

The agent lists every interface the type checker finds for a type. It can list more, since a signature with a type parameter matches loosely, as the next paragraphs say. When a method is promoted from an embedded interface field, the agent cannot tell which type the field holds, so every method of that name and signature counts.

A call through an interface that has no name in your include rules sends an edge to every method in your code with the same name and a matching signature. That covers an anonymous interface, a function-local interface, a generic interface, an interface from outside your include rules such as `io.Writer`, and a named interface that no type in your code implements. A promoted call, such as `w.Name()` where `w` embeds an interface that gets `Name` from an outside interface, goes through the embedded interface. It reaches that interface's implementers when your code declares it, and otherwise matches by name and signature.

A signature matches when its parameter types and result types are equal. When either signature holds a type parameter, it matches when the parameter count, the result count and the variadic form are equal. An unexported method name matches only within its own package. These edges can name more methods than the call can reach.

A method called on a value of a type-parameter type sends an edge in the same way. It reaches the implementers of a named interface in your code that declares or embeds the method. It matches by name and signature for a constraint written inline, a constraint with a type term such as `~int`, and a constraint from outside your include rules such as `fmt.Stringer` or `error`.

A call through an interface can miss one case. When code outside your include rules builds a value from your types that satisfies an interface in your code, such as a struct that embeds two of them, the call reaches your types that implement the interface, and the methods the struct takes from its embedded types get no caller.

## Values converted to an interface

Code can call a method of a value without naming it, after the value has been converted to an interface and passed on. Reflection, `encoding/json`, `fmt` and a handler registry do this. To keep those methods from reading as unused, a conversion of a value to an interface gives the converting function a creation edge to every exported method of the value's type, and of the types of its fields and elements, and so on through your types. These conversions count:

- an assignment, including a `for ... = range` assignment, a `var` declaration, a return value or a call argument
- a composite literal's field, element, map key or map value
- a conversion written out, a channel send, a comparison with an interface, a `switch` case or a map index
- a value used as a type argument of a generic function or type. The generic can sit outside your include rules, or inside them when a function of its package converts a value whose type holds a type parameter, selects a method on a type-parameter value, or uses a type parameter as a type argument of another generic.

Each method is reached once per function. A conversion in a package-level initialiser has no function to carry the edge, so the agent labels the methods it reaches instead. [Outside callers](#outside-callers) says how.

A value whose type holds an instance of a generic type from outside your include rules, such as `atomic.Pointer[Config]`, gives the same edges even when the function does not write the instantiation. A function that selects a field or method on such a value, or converts it, gets a creation edge to every exported method of each type argument and of the types it holds, as if it had written the instantiation itself. A type holds an instance through a pointer, slice, array, map, channel or struct field, an embedded field included, or as a type argument of another instance. An instance of a generic type inside your include rules passes its type arguments on in the same way, under the rule above for a generic inside them. So a package-level `var cache atomic.Pointer[Config]` with `cache.Load()` in a function gives that function an edge to the exported methods of `Config`.

## Outside callers

Code the agent records no edge from can still call some of your functions and methods. The agent marks each one with a reason, whether or not it also has recorded callers, and Otherlode shows the reason for one that has none. Each carries at most one reason. When more than one applies, the first in this list wins.

| Reason | When the agent sends it |
|---|---|
| Overrides a method of an interface | A method of your code implements a method of a named interface from a package not built with the agent, such as `fmt.Stringer` or `io.Writer`, or of the built-in `error`. The code of some package built with the agent must name the interface, and the method must match by name and signature. The reason names the interface. When a method implements several, the first by name wins. |
| Set in a package variable | A function or method is named in a package-level variable's initialiser, such as `var handlers = map[string]func(){"a": handleA}`, or is reached by a conversion there, such as `var _ io.Writer = (*T)(nil)`. A call, method value or method expression in the initialiser through an interface your code declares, or through an anonymous interface, gives the reason to every method the same reference would reach in a function. The reason names the first variable in initialisation order that refers to it, and names none when that variable is `_`. When variables in several packages refer to it, the package whose import path sorts first wins. A closure in an initialiser makes edges from its own body. A reference to the closure itself from the initialiser labels the closure. |
| Named by `//go:linkname` | A function is the local name in a `//go:linkname` or `//go:linknamestd` directive in its own package, or the target of a directive in another package built with the agent. The agent finds the target by its package path and function name. |
| In a package with assembly | The package was compiled with assembly files. Every function and method of the package gets the reason, and it names the package. A closure does not. |

A function or method named in a package-level variable's initialiser and also in a `//go:linkname` directive carries the variable reason. The reasons are for functions and methods. A branch carries none.

A cgo package is not built with the agent, so a function it exports to C sends no counter and no reason.

These cases get no reason:

- A method that implements an interface from a package not built with the agent, when the code of no package built with the agent names the interface.
- A `//go:linkname` target written as a method, such as `pkg.(*T).M`, as a variable, or in the `main` package.
- A method that only reflection reaches.

## What makes no edge

- **A reference in a package-level variable's initialiser**, such as `var _ = register(handler)`. The reference sits in no function, so it has no caller. The function it names carries the [package variable reason](#outside-callers).
- **A reference in code the compiler drops**, such as the body of `if false` or a statement after `return`. That code is not part of your binary.
- **A call through a variable that holds a function.** The callee is whatever the variable holds when the call runs, so the edge is the one that created the value.
- **A method that only reflection reaches**, when no conversion of its type to an interface sits in your code.
- **A reference to a package the agent skipped**, such as a cgo package, or a type or file whose manifest entries exceed the ingest limits. The agent leaves the edge out, except a call through an interface of a package skipped because its counters are missing. It reports the skip itself, not each edge.

Because of these gaps, an empty list of callers does not mean nothing calls a Go function. The [unreached clusters](/docs/server/unreached-clusters) page says how Otherlode reads a Go function with no callers.

## Marking call edges as recorded

A function with no recorded caller reads as uncalled only if no edge is missing. A run states that it lost none by marking its call edges as recorded. The agent does not mark them unless you ask. With the default, a never-hit Go function with no callers reads "callers not recorded", and Go clusters stay one function each.

You ask with a setting, read when the program starts:

| Setting | Values | Default |
|---|---|---|
| `OTHERLODE_CALL_EDGES_RECORDED` | `true` or `false`, in any case, with spaces around them ignored. An empty value counts as `false`. Any other value prints a warning and leaves the setting `false`. | `false` |

`true` asks for the mark. The agent sets it only when its build lost no edge it knows of, and prints one warning at start-up when the build lost one, as [Warnings](#warnings) shows. `false` does not stop the agent from sending its edges and reasons. It only leaves the mark off.

Set it on every instance of the service. A single run in scope without the mark holds back every Go function of that scope.

### What the build must have

- The binary comes from `otherlode-go build`, without `-overlay`. A binary built with plain `go build -toolexec` never gets the mark.
- Every package that imports one inside your include rules is inside them too. That includes `main`.
- The agent wove and reported every package and type inside the rules, each with all its edges. A function with no Go body is the one exception.
- Every `//go:linkname` directive in a woven package names a function with a probe.

[Warnings](#warnings) lists the reason the agent prints for each of these.

A test binary never marks its edges and prints nothing about the setting, whatever its value.

### What stays missing

With the mark on, a function that runs can still read as uncalled in these cases:

- A method that only reflection reaches.
- A value that code outside your include rules builds from your types, when it satisfies an interface of yours.
- A `//go:linkname` pull from a package outside your include rules.
- Assembly that calls into another package.

Turn the setting on only if you accept these.

### Check it

Run the binary with the setting on:

```
OTHERLODE_CALL_EDGES_RECORDED=true ./app
```

When the agent prints no warning about `OTHERLODE_CALL_EDGES_RECORDED` at start-up, the run marks its call edges as recorded. Once every Go run in scope marks them, a never-hit Go function with no callers reads uncalled, not callers not recorded. The [unreached clusters](/docs/server/unreached-clusters) page says what else holds that back.

## Warnings

When a call edge names a function that no package in the binary declares, the agent leaves the edge out and prints this once when it starts:

```
otherlode: warning: 3 call edges name a function the manifests do not declare, so they are not reported
```

When a type or a file's functions fit the ingest limits only without their call edges, the agent reports their counters without the edges and prints:

```
otherlode: warning: example.com/shop/internal/store.Store is reported without its call edges: with them its manifest entries exceed the ingest limits on encoded bytes or elements
```

The first warning means the agent named a function differently from its own counter, which is a bug in the agent. The second needs a type or file whose manifest entries exceed 16 MiB or 100,000 elements. In Go 1.27's standard library outside `internal/runtime`, the largest type, `go/types.Checker`, takes 7% of the byte limit, and no type or file takes more than 27% of the element limit.

When `OTHERLODE_CALL_EDGES_RECORDED` is `true` and the build lost an edge, the agent leaves the mark off and prints one warning with each reason, in this order, separated by semicolons:

```
otherlode: warning: OTHERLODE_CALL_EDGES_RECORDED is true, but this run does not report its call edges as recorded: a package outside the include rules imports one inside them: example.com/shop/cmd/app
```

| Reason | What to do |
|---|---|
| `a package or class is skipped` | A package such as a cgo package was not woven, or a type or file over the ingest limits was not reported. Leave a package you cannot weave out of the include rules with `OTHERLODE_EXCLUDE_PACKAGES`, or leave the setting off. A package you leave out must not import one inside the rules. |
| `a class is reported without its call edges` | A type or file is over the ingest limits with its edges. The second warning above names it. One too large even without its edges is skipped as well. |
| `a call edge names a function the manifests do not declare` | The first warning above. It is a bug in the agent, so report it. |
| `an initialiser reference names a function the manifests do not declare` | A bug in the agent, so report it. |
| `a //go:linkname target names no function with a probe` | The target is a method, a variable, a function in `main`, or a function that has no probe. Point the directive at a function with a probe outside `main`, or leave the setting off. |
| `a package outside the include rules imports one inside them` | The reason lists the packages. Add them to `OTHERLODE_INCLUDE_PACKAGES`. A list that names your `main` package means the rules leave `main` out. |
| `the build used -overlay` | Build without `-overlay`. |
| `the build did not run through the otherlode-go command` | Build with `otherlode-go build`. |

A value other than `true` or `false` prints this and leaves the setting `false`:

```
otherlode: warning: OTHERLODE_CALL_EDGES_RECORDED must be true or false, not 'yes', so it stays false
```
