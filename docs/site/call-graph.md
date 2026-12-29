---
title: Call edges
description: How to get Go clusters and "uncalled" findings, which references between your functions the agent records, which callers it can't see, and the warnings it prints.
order: 50
---

If nothing calls `ExportLegacy`, the six helpers that only it calls never run either. Otherlode groups them into one [unreached cluster](/docs/server/unreached-clusters), so you have one decision to make in place of seven. To do that it needs to know which of your functions refer to which, and the agent records those references as **call edges**.

Go clusters are off until you turn them on. By default a Go run doesn't promise that it recorded every edge, so a never-hit function with no known caller reads "callers not recorded" and gets a cluster of its own. To have such functions read "uncalled" and be grouped, mark your runs' call edges as recorded.

## Marking call edges as recorded

Set this when you start the program, on every instance of the service:

| Setting | Values | Default |
|---|---|---|
| `OTHERLODE_CALL_EDGES_RECORDED` | `true` or `false`, in any case | `false` |

One Go run in scope without the mark holds back every Go function in that scope. That includes the runs from before you turned the setting on, which stay in scope until they [expire](/docs/server/data-kept#what-otherlode-deletes-on-a-schedule), 30 days after they were last seen by default. To see the new clusters sooner, set a [version](configuration) that is new to this build, and [filter by it](/docs/server/scope#in-the-web-app). With `false`, the agent still sends its edges and outside callers, only without the mark.

### What the build must have

The agent sets the mark only when it knows of no edge that the build lost:

- You built the binary with `otherlode-go build`, without `-overlay`. `go build -toolexec` doesn't qualify.
- Every package that imports one of your included packages is included too, `main` among them.
- Every package and type inside your include rules is reported with all its edges. A cgo package isn't, so exclude it. A function with no Go body is fine.
- Every `//go:linkname` directive in your packages names a function that the agent counts.

### Check it

```sh
OTHERLODE_CALL_EDGES_RECORDED=true ./app
```

If the agent prints no warning about `OTHERLODE_CALL_EDGES_RECORDED` at start-up, the run is marked. If a condition isn't met, it says which:

```text
otherlode: warning: OTHERLODE_CALL_EDGES_RECORDED is true, but this run does not report its call edges as recorded: a package outside the include rules imports one inside them: example.com/shop/cmd/app
```

Several reasons are separated by semicolons. [Warnings](#warnings) says what to do about each.

Once every Go run in scope is marked, never-hit functions with no callers read "uncalled". [Unreached clusters](/docs/server/unreached-clusters#go-methods-with-callers-not-recorded) says what else can hold that back. A test binary never marks its edges and prints nothing about the setting.

### What can still be missing

Even with the mark, a function that something calls can have no recorded caller, and so read "uncalled" until it runs, when it is called in one of these ways:

- By reflection alone, with no [conversion to an interface](#values-converted-to-an-interface) in your code.
- Through a value that code outside your include rules builds from your types, such as a struct that embeds two of them.
- By a `//go:linkname` in a package outside your include rules.
- By assembly in another package.

Check for these before you delete an uncalled function, and turn the setting on only if you accept them.

## Outside callers

Some functions are called by code that isn't yours, such as a `String` method that `fmt` calls. The agent can't see the call, but it can often see the sign of one, and it labels the function with a reason. Otherlode then shows a root with that label as "called from outside scope" in place of "uncalled".

| Reason | When a function gets it |
|---|---|
| Overrides a method of an interface | The method implements `error`, or a named interface from a package outside your include rules, such as `fmt.Stringer`. The label names the interface. Some package of yours has to mention that interface by name. If none does, there is no label. |
| Set in a package variable | A package-level variable's initialiser refers to the function, as in `var handlers = map[string]func(){"a": handleA}`, or converts its type to an interface, as in `var _ io.Writer = (*T)(nil)`. The label names the variable, unless it is `_`. |
| Named by `//go:linkname` | A `//go:linkname` or `//go:linknamestd` directive in one of your packages names the function. A method gets no label this way, and neither does a function in `main` that another package's directive targets. |
| In a package with assembly | The package has assembly files. All its functions and methods get this label, and its closures don't. |

A function gets at most one label, the first in the table that applies. If several interfaces or variables could be named, the label names one of them.

The label changes only the kind of root. The function is still never hit, so find out whether anything still calls it before you keep it.

A function that a cgo package exports to C has neither a count nor a label, because the agent [skips cgo packages](compatibility#packages-the-agent-cannot-weave).

## What makes an edge

An edge says that one function's source refers to another function, method or closure. `otherlode-go` reads edges when it compiles your code, so they cost nothing at run time. An edge means that the caller can reach the callee. Whether it did is what the hit counts say.

| Code | Edge to |
|---|---|
| A call, including one through `go` or `defer` | The function or method called |
| A call to a method promoted from an embedded type | The method of the type that declares it |
| A function value, method value or method expression | The function or method |
| A closure | The closure. What the closure refers to are edges from the closure itself |
| A call to a generic function or a method of a generic type | The generic function or method, whatever the type arguments |
| A call through an interface | Every method it [could reach](#calls-through-interfaces) |
| A value converted to an interface | The [exported methods](#values-converted-to-an-interface) of its type |

Edges exist only between functions inside your include rules. A call to a function in the standard library or in a dependency makes none.

Edges from the functions of your `_test.go` files work the same way, and show up in Otherlode as test callers. See [test runs](test-runs#test-files).

### Calls through interfaces

A call through an interface that your code declares reaches the matching method of every type of yours that implements it.

For any other interface, the agent matches by method name and signature. A call to `w.Write(b)` on an `io.Writer` reaches every method of yours with that name and signature. The same goes for an anonymous or generic interface, one declared inside a function, and one that none of your types implements. A call on a value of a type-parameter type works like a call through its constraint.

So these edges can name more methods than a call really reaches, above all where a signature has type parameters. That can keep a dead method from reading "uncalled".

### Values converted to an interface

`encoding/json`, `fmt` and handler registries call methods of the values you hand them, and your source never names those methods. So a function that converts a value to an interface gets an edge to every exported method of the value's type, and of the types that it holds in its fields and elements.

Passing a value to an interface parameter is the usual case, but assigning, returning, comparing or sending it as an interface counts too, and so does storing it in a composite literal. Using a type as the type argument of a generic counts as well, when the generic is from outside your code or converts its values itself. For example, a function that calls `cache.Load()` on an `atomic.Pointer[Config]` gets an edge to every exported method of `Config`.

### What makes no edge

- **A reference in a package-level variable's initialiser**, which is in no function. The function it names gets the [package variable](#outside-callers) label. A closure in an initialiser does have edges of its own.
- **A call through a variable that holds a function.** The edge comes from the function that put the value there.
- **Code that the compiler drops**, such as the body of `if false` or a statement after `return`.
- **A reference to a package, type or file that the agent skipped**, such as a cgo package. The agent reports the skip.

So an empty list of callers doesn't prove that nothing calls a function.

## Warnings

### The run isn't marked

With `OTHERLODE_CALL_EDGES_RECORDED=true`, these are the reasons the agent can give for leaving the mark off:

| Reason | What to do |
|---|---|
| `a package or class is skipped` | The agent couldn't weave a package, such as a cgo one, or a type or file was over the limits below. Take the package out of the include rules with `OTHERLODE_EXCLUDE_PACKAGES`. That works only if it imports none of your included packages. |
| `a class is reported without its call edges` | A type or file is over the limits below once its edges are added. |
| `a call edge names a function the manifests do not declare` | Report it to Otherlode. It is a bug in the agent. |
| `an initialiser reference names a function the manifests do not declare` | Report it to Otherlode. It is a bug in the agent. |
| `a //go:linkname target names no function with a probe` | The target is a method, a variable, a function in `main`, or a function the agent doesn't count. Point the directive at a function that it counts. |
| `a package outside the include rules imports one inside them` | Add the packages that the reason lists to `OTHERLODE_INCLUDE_PACKAGES`. If your `main` package is in the list, your rules leave it out. |
| `the build used -overlay` | Build without `-overlay`, including in `GOFLAGS`. |
| `the build did not run through the otherlode-go command` | Build with `otherlode-go build`. |

If you can't fix the cause, leave the setting off.

A value other than `true` or `false` counts as `false`, and the agent prints:

```text
otherlode: warning: OTHERLODE_CALL_EDGES_RECORDED must be true or false, not 'yes', so it stays false
```

### Edges that were left out

These two can appear whatever the setting is:

```text
otherlode: warning: 3 call edges name a function the manifests do not declare, so they are not reported
otherlode: warning: example.com/shop/internal/store.Store is reported without its call edges: with them its manifest entries exceed the ingest limits on encoded bytes or elements
```

The first is a bug in the agent, so report it. The second means that one type or file has more than 16 MiB or 100,000 elements of description. Its functions still count, and only its edges are missing. The largest type in Go's own standard library takes 7% of the byte limit, so you are unlikely to see this outside generated code.
