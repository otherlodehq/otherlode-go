---
title: Test your code against the agent
description: Attach the testkit in TestMain, run your code, and assert how often a function, a branch or a net/http route ran.
order: 80
---

The testkit is the package `go.otherlode.dev/go/otherlodetest`. It lets a Go test ask the agent's runtime what it counted. The testkit runs inside your test process, so it needs no port and no collector, and the packages of one `go test ./...` can use it at the same time.

## Set it up

The testkit is part of the module you already require, `go.otherlode.dev/go`, so it has the runtime's version. It adds no dependency.

Run the tests with `otherlode-go test` and your include rules. Importing `otherlodetest` links the runtime into the test binary, so you need no blank import of `go.otherlode.dev/go/otherlode`.

Attach in a `TestMain`:

```go
package shop_test

import (
	"testing"

	"go.otherlode.dev/go/otherlodetest"
)

func TestMain(m *testing.M) { otherlodetest.Main(m) }
```

`Main` attaches, runs the tests and exits with their result. If the runtime is off, it prints why and exits with status 1 without running a test. In a fuzz worker the runtime stays off, so `Main` only runs the tests and every query returns `*NotAttachedError`. `Current(t)` fails with a message that says the process is a fuzz worker. Put queries in tests, not in fuzz targets: a target that queries fails on its first input in a worker, and `go test -fuzz` records that input as a crasher. To decide for yourself, call `otherlodetest.Attach()`. It returns the `*Kit` and an error, and a second call returns the first call's result. `otherlodetest.Current(t)` returns the attached `*Kit` or fails the test.

From the attach on, the testkit is the runtime's only destination. The agent sends nothing more to `OTHERLODE_EXPORT_URL`. A flush before the attach can already have reached it, and that run then never sends its final report. Before the attach, a flush goes to `OTHERLODE_EXPORT_URL`, or to `http://localhost:4319` when it is unset. When you attach, the runtime gives the testkit its whole manifest and every count so far, so a function that ran before the attach reads the same as one that ran after.

## Assert on a count

Run your code, call `Settle`, then ask:

```go
func TestPlace(t *testing.T) {
	s := shop.New()
	s.Place("apple", 1)
	s.Place("apple", 0)

	k := otherlodetest.Current(t)
	if err := k.Settle(); err != nil {
		t.Fatal(err)
	}
	const class = "example.com/shop.Service"
	if n, err := k.HitCount(class, "Place"); err != nil || n != 2 {
		t.Errorf("Place was entered %d times, %v", n, err)
	}
	if n, err := k.BranchCount(class, "Place", 10, otherlodetest.RoleThen, ""); err != nil || n != 1 {
		t.Errorf("the quantity check failed %d times, %v", n, err)
	}
}
```

Run it:

```sh
OTHERLODE_INCLUDE_PACKAGES=example.com/shop otherlode-go test -count=1 -v ./...
```

```text
=== RUN   TestPlace
--- PASS: TestPlace (0.00s)
PASS
ok  	example.com/shop	0.004s
```

`Settle` asks the runtime to flush at once instead of waiting for the flush interval, and returns when the testkit holds every count made before the call. It reads each counter once, so a goroutine that is still running can add a hit after `Settle` returns. Wait for your goroutines first.

## Queries

| Call | Returns |
|---|---|
| `Settle()` | Flushes and returns once the testkit holds the counts. |
| `AwaitProbe(class, method, timeout)` | Returns when the manifest names the function. It flushes while it waits. |
| `AwaitEndpoint(verb, route, timeout)` | Returns when the manifest names the route. `net/http` declares a route when your code registers it, so wait for it after you build a mux. |
| `HitCount(class, method)` | How many times the function was entered. |
| `WasHit(class, method)` | `true` when that count is above zero. |
| `Branches(class, method)` | The counted outcomes of the function, each with its `Line`, `Role`, `Label`, `Condition`, `Key` and `Routine`. It carries no counts. |
| `BranchCount(class, method, line, role, label)` | How many times one outcome ran. |
| `CallCount(verb, route)` | How many requests matched the route. |
| `WasCalled(verb, route)` | `true` when that count is above zero. |
| `Endpoints()` | The routes the run declared, with their handler and registrant, and no counts. |
| `DisabledEndpointModules()` | The endpoint modules that count nothing, with the reason. |
| `SkippedClasses()` | Code inside the include rules that has no probe, with the reason. |

A count of `0` means the run declared the function and counts it, and the function didn't run. A function in a generated file and a routine outcome have counters like any other, so they return their counts.

## Names

The testkit uses the names the agent reports. [Methods and branches](methods-and-branches#which-class-a-function-belongs-to) describes them.

| Source | Class | Method |
|---|---|---|
| A method of `Service` in package `example.com/shop` | `example.com/shop.Service` | `Place` |
| A function in `shop.go` of that package | `example.com/shop/shop.go` | `New` |
| A closure inside `Place` | `example.com/shop.Service` | `Place.func1` |
| A generic function `Map` | its file | `Map[...]` |

A `BranchCount` names an outcome by the line of its `if`, `switch`, `select` or `for` keyword, its role and its label:

| Role | Outcome | Label |
|---|---|---|
| `RoleThen` | The then block of an `if` | empty |
| `RoleElse` | The else side of an `if`, written or added | empty |
| `RoleCase` | One `case` clause of a `switch` or `select` | The clause's values, such as `n < 10` or `1, 2` |
| `RoleDefault` | The `default` clause, written or added | empty |
| `RoleLoop` | The body of a `for` or `range` loop, counted on every iteration | empty |

A label shows each string literal in double quotes and each function literal as `func(){...}`. Call `Branches` to list the lines, roles and labels of a function:

```text
{Line:10 Role:else Label: Condition:n <= 0 Key:5b4c5202f4f794589dfbe9da4a3b7cc0 Routine:}
{Line:10 Role:then Label: Condition:n <= 0 Key:7a819177c4fc2bda1a2dad5dfb4e33a0 Routine:}
```

If two outcomes share a line, role and label, `BranchCount` returns an `*AmbiguousProbeError`.

A route is named by its verb and template, as [endpoints](endpoints#how-a-route-is-named) describes. The verb is case-insensitive, and `*` or an empty verb names a pattern with no method. The template keeps its trailing `*` for a subtree, so write `/orders/*` for the pattern `/orders/`.

## Errors

A query that can't give a true count returns an error. It never returns `0`. Check them with `errors.As`.

| Error | Meaning |
|---|---|
| `*NotAttachedError` | The runtime is off or absent, or `Attach` never ran. Its `Reason` says which. |
| `*UnknownProbeError` | The run never declared that class, method or outcome. The message lists what the class declares. |
| `*UnknownEndpointError` | The run never declared that route. |
| `*NotCountedError` | The run declares it and has no counter for it. `Kind` is `NotCountedSkipped` for code the agent left without a probe, such as a function with no Go body or a package it did not weave, and `NotCountedEndpointModuleOff` for any route while the `net/http` module is off. |
| `*AmbiguousProbeError` | More than one outcome matches a `BranchCount`. |
| `*TimeoutError` | An `Await` call ran out of time. |
| `*UnsettledError` | A flush didn't end with a complete batch. |
| `*RejectedPayloadError` | The testkit couldn't read a payload. Every later call returns it, since the counts are no longer complete. |

A test binary built with plain `go test` has no runtime. `Main` prints this and exits:

```text
otherlodetest: not attached: this binary was not built with otherlode-go, so nothing is counted and the agent is off
FAIL	example.com/shop	0.004s
```

An undeclared function returns, for example:

```text
otherlodetest: unknown probe "Cancel" in "example.com/shop.Service": the class has no method probe with that name; it has Place
```

## Other exported names

| Name | What it is |
|---|---|
| `Kit` | What `Attach` and `Current` return. Its methods are the queries above, and they are safe for concurrent use. |
| `Branch` | One counted outcome that `Branches` returns, with the fields `Line`, `Role`, `Label`, `Condition`, `Key` and `Routine`. |
| `Endpoint` | One route that `Endpoints` returns, with the fields `Verb`, `Route`, `Pattern`, `HandlerClass`, `HandlerMethod` and `Registrant`. `Verb` is `*` for a pattern with no method. |
| `DisabledModule` | One endpoint module that counts nothing, with its `Module` and `Reason`. `DisabledEndpointModules` returns it. |
| `SkippedClass` | One piece of code inside the include rules that has no probe, with its `Class` and `Reason`. `SkippedClasses` returns it. |
| `Role` | The side of a branch site an outcome counts. Its values are `RoleThen`, `RoleElse`, `RoleCase`, `RoleDefault` and `RoleLoop`, and `RoleUnknown` for a role the testkit doesn't know. |
| `Routine` | Why an outcome is expected and never worth reporting alone. Its values are `RoutineErrorReturn` and `RoutineThrowOnly`, and `RoutineUnknown` for a kind the testkit doesn't know. An outcome with no kind has an empty `Routine`. |
| `NotCountedKind` | The type of `NotCountedError`'s `Kind`. Its values are `NotCountedSkipped` and `NotCountedEndpointModuleOff`. |
| `(*RejectedPayloadError).Unwrap()` | Returns the error that made the payload unreadable, so `errors.Is` and `errors.As` see it. |

## What isn't there

- **No query for code that never ran.** The testkit answers for the probe you name and has no list of functions with a count of zero. Otherlode's server judges that, with rules the testkit doesn't copy.
- **No dependency, class or call-graph queries.** The testkit covers functions, branches and `net/http` routes.
- **Counts, not verdicts.** A count says how often something ran in this test process, and nothing says it should have.
- **One process.** The testkit sees the process that attaches. A helper process your test starts is a run of its own.
- **No reporting to the server.** An attached binary sends nothing to `OTHERLODE_EXPORT_URL`. To report a test run, use a binary that doesn't attach, as [test runs](test-runs) describes.

The exported API only grows. A release adds declarations and never removes or changes one.
