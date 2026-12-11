---
status: accepted
---

# An error check that only passes the error up is routine

Decided on 2026-12-11 with Luke, in the chunk 3 grilling, with agent ADR 0097.

`if err != nil` is the most common branch in Go: 8% to 31% of all `if` statements in the standard library, `cmd`, buf and its dependencies, and `otherlode-server`. Between 49% and 85% of those bodies only pass the error up. When such a side never runs, it means no error was seen, not that the code is dead. Reported as never hit, it would bury every other finding. The Java agent marks the same kind of outcome routine (agent ADR 0046), so the weave marks this one `ERROR_RETURN`.

## The rule

An outcome is `ERROR_RETURN` when all of these hold:

- It is the then block of an `if` whose condition is `X != nil` or `nil != X`, and X is an identifier whose static type is identical to the predeclared `error`. The `if` may have an init statement, as in `if err := f(); err != nil`.
- The block holds exactly one statement, a `return`.
- The return's last result is X, or a call with X among its arguments, such as `fmt.Errorf("load: %w", err)` or `errors.Wrap(err, "load")`.
- Every other result is `nil`, a constant, a composite literal with no elements, or an identifier.

X is matched by the object it refers to, not by its name, so a shadowed `err` does not match. The `if` may have an `else`, and the else side is never routine.

A then block that holds only `panic(X)`, or `panic` of a call with X among its arguments, is `THROW_ONLY`, as a Java path that only throws is.

Everything else is ordinary: a body that logs, retries, cleans up, counts or calls `log.Fatal` first, a return that computes another result, and a check on a concrete type that implements `error`.

## Considered options

- **Every `err != nil` side.** Rejected: a body that logs or cleans up is a choice a person made, and they may want to know it never ran.
- **Only `return ..., err` with no wrapping.** Rejected: wrapping is common. In `otherlode-server`, a return of `fmt.Errorf` is 36% of these checks against 48% for the bare return.
- **Concrete error types too.** Rejected: a nil pointer of a concrete type stored in an `error` is not nil, so the check means something else. They are 0.1% to 0.9% of these checks.
- **Reusing `THROW_ONLY` for error returns.** Rejected: returning a value is not throwing, and the server and the UI would name it wrong.

## Consequences

- A server must not judge a routine kind it does not know before a Go agent sends `ERROR_RETURN`. Server ADR 0106 makes that true for every kind.
- `return nil, err` after a call that needs no cleanup is routine. `return nil, err` after `f.Close()` in the same block is not, since the block holds two statements.
