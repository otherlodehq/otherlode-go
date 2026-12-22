---
title: Test your code against the agent
description: Use the otherlodetest package to assert in a Go test how often a function, a branch or an endpoint ran.
order: 80
---

The testkit lets a Go test ask the agent what ran: how often a function was entered, which way a condition went, or how many requests a route got. It is the package `go.otherlode.dev/go/otherlodetest`, in the module that you already [require for the agent](build), and it works inside the test process with no port and no collector.

## Set it up

Attach in a `TestMain`:

```go
package shop_test

import (
	"testing"

	"go.otherlode.dev/go/otherlodetest"
)

func TestMain(m *testing.M) { otherlodetest.Main(m) }
```

`Main` attaches, runs the tests and exits with their result. If the agent is off, it says why and exits with status 1 without running a test. To handle that yourself, call `otherlodetest.Attach()`, which returns the `*Kit` and an error. Calling it again returns the same result.

Importing `otherlodetest` also brings in the runtime, so you don't need the blank import.

**Once you attach, the binary sends nothing to `OTHERLODE_EXPORT_URL`.** To report a test run to Otherlode, use a [test binary](test-runs) that doesn't attach. A report that went before you attached has already arrived, and that run then never sends a final one.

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

Run it with `otherlode-go` and your include rules:

```sh
OTHERLODE_INCLUDE_PACKAGES=example.com/shop go tool otherlode-go test -count=1 -v ./...
```

```text
=== RUN   TestPlace
--- PASS: TestPlace (0.00s)
PASS
ok  	example.com/shop	0.004s
```

`Current` returns the attached `*Kit`, or fails the test. `Settle` makes the agent report at once, and returns when the testkit has every count made before the call. A goroutine that is still running can add to a count after that, so wait for yours first.

Counts are for the whole process, from its start. They include what ran before you attached, and what other tests in the package did.

## Queries

These are methods of `*Kit`, which you can use from several goroutines at once.

| Call | Returns |
|---|---|
| `Settle()` | When the testkit has every count made before the call |
| `HitCount(class, method)` | How often the function was entered |
| `WasHit(class, method)` | Whether that is more than zero |
| `BranchCount(class, method, line, role, label)` | How often one outcome ran |
| `Branches(class, method)` | The outcomes of the function: `Line`, `Role`, `Label`, `Condition`, `Key` and `Routine`. No counts |
| `CallCount(verb, route)` | How many requests the endpoint got |
| `WasCalled(verb, route)` | Whether that is more than zero |
| `Endpoints()` | The endpoints declared so far: `Verb`, `Route`, `Pattern`, `HandlerClass`, `HandlerMethod` and `Registrant`. No counts |
| `AwaitProbe(class, method, timeout)` | When the function is known |
| `AwaitEndpoint(verb, route, timeout)` | When the endpoint is declared. For most frameworks that is when your code registers it, and for chi and gorilla/mux [when the router gets its first request](endpoints#when-a-route-is-declared) |
| `DisabledEndpointModules()` | Endpoint modules that are switched off: `Module` and `Reason` |
| `SkippedClasses()` | Code in your include rules that isn't counted: `Class` and `Reason` |

A count of `0` always means that the agent counts the code and it didn't run. If the agent can't know, you get an [error](#errors). Generated code and routine outcomes are counted like everything else.

## Names

Name code the way the agent does. [Methods and branches](methods-and-branches#which-class-a-function-belongs-to) has the rules.

| Source | Class | Method |
|---|---|---|
| Method `Place` of `Service` in package `example.com/shop` | `example.com/shop.Service` | `Place` |
| Function `New` in `shop.go` of that package | `example.com/shop/shop.go` | `New` |
| A closure inside `Place` | `example.com/shop.Service` | `Place.func1` |
| Generic function `Map` in `shop.go` | `example.com/shop/shop.go` | `Map[...]` |

For `BranchCount`, name an outcome by the line of its `if`, `switch`, `select` or `for`, its role and its label:

| Role | Outcome | Label |
|---|---|---|
| `RoleThen` | The condition of an `if` was true | Empty |
| `RoleElse` | It was false, whether or not you wrote an `else` | Empty |
| `RoleCase` | One `case` of a `switch` or `select` | Its values, such as `n < 10` or `1, 2` |
| `RoleDefault` | The default, whether or not you wrote one | Empty |
| `RoleLoop` | One iteration of a `for` or `range` loop | Empty |

A label shows a string in double quotes and a function literal as `func(){...}`. To see what a function has, print its `Branches`:

```text
{Line:10 Role:else Label: Condition:n <= 0 Key:5b4c5202f4f794589dfbe9da4a3b7cc0 Routine:}
{Line:10 Role:then Label: Condition:n <= 0 Key:7a819177c4fc2bda1a2dad5dfb4e33a0 Routine:}
```

An endpoint is named by its verb and [template](endpoints#how-an-endpoint-is-named), in any framework: `/orders/{id}`, and `/orders/*` for everything below `/orders/`. The verb can be in any case. Use `*` or an empty string for a route that takes any method.

## Errors

A query returns an error when it can't give a true count. Use `errors.As` to tell them apart.

| Error | Meaning |
|---|---|
| `*NotAttachedError` | The agent is off, or nothing called `Attach`. `Reason` says which |
| `*UnknownProbeError` | There is no such class, function or outcome. The message lists what the class has |
| `*UnknownEndpointError` | No such endpoint has been declared. The message lists some that have |
| `*NotCountedError` | The code exists but isn't counted. `Kind` is `NotCountedSkipped` for skipped code, such as a function with no Go body, or `NotCountedEndpointModuleOff` for an endpoint |
| `*AmbiguousProbeError` | Several outcomes have the same line, role and label |
| `*TimeoutError` | An `Await` call ran out of time |
| `*UnsettledError` | `Settle` couldn't get all the counts |
| `*RejectedPayloadError` | The testkit couldn't read a report. Every later call returns the same error, and it unwraps to the cause |

When two endpoint modules declare the same verb and route, `CallCount` and `WasCalled` add their counts, and `Endpoints()` lists the route once for each.

**If any endpoint module is off, `CallCount` and `WasCalled` always return `NotCountedEndpointModuleOff`**, even for a route in another framework. `DisabledEndpointModules` tells you which one and why.

An unknown function gives, for example:

```text
otherlodetest: unknown probe "Cancel" in "example.com/shop.Service": the class has no method probe with that name; it has Place
```

With plain `go test` the agent isn't in the binary, and `Main` prints:

```text
otherlodetest: not attached: this binary was not built with otherlode-go, so nothing is counted and the agent is off
FAIL	example.com/shop	0.004s
```

## Fuzz tests

Put queries in tests and keep them out of fuzz targets. The agent is off in the worker processes of `go test -fuzz`, so a target that calls `Current` fails there on its first input, and go records that input as a crasher.

## Types and constants

- `Branch`, `Endpoint`, `DisabledModule` and `SkippedClass` are what the queries above return, with the fields listed there.
- `Role` has the values in the table above, and `RoleUnknown` for one that this release of the testkit doesn't know.
- `Routine` says why an outcome is [routine](methods-and-branches#routine-outcomes): `RoutineErrorReturn`, `RoutineThrowOnly`, or `RoutineUnknown` for one that this release doesn't know. It is empty for an ordinary outcome.
- `NotCountedKind` is the type of `NotCountedError`'s `Kind`.

New releases add to this API, and never remove or change what is there.

## What isn't there

- **A list of code that never ran.** You ask about code that you name. Finding dead code takes production runs, and that is Otherlode's job.
- **Dependencies, classes and the call graph.**
- **Other processes.** A helper process that your test starts is a run of its own.
