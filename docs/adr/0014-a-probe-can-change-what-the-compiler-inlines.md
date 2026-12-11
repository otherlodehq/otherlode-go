---
status: accepted
---

# A probe can change what the compiler inlines

Decided on 2026-12-11 with Luke, in the chunk 3 grilling.

The Go compiler inlines a function when its cost is under a budget of 80, or 20 for a call inside a large function. Each probe adds to its function's cost: about 5 for a counter, and about 10 for an `if` with an added `else`. A function just under the budget stops being inlined once it is woven. In the spike, weaving branch sites stopped 1 of 32 inlinable functions in one test program from inlining.

That changes how a stack trace names a closure on go1.26. Unwoven, a closure inside an inlined function printed as `main.main.outer.func1`. Woven, the same closure printed as `main.outer.func1`. go1.27 printed the same name both ways. Line numbers are unchanged in both releases.

This is accepted as the cost of counting. The weave names every probe from the source and the compiler's release (ADR 0004), not from a stack frame, so counting does not depend on what was inlined. The compatibility page names the effect.

## Considered options

- **Keeping the compiler's inlining decisions unchanged.** Rejected: there is no compiler option that sets a function's cost, and forcing inlining with a directive is not available to user code.
- **Marking every woven function `//go:noinline`.** Rejected: it would change far more stack traces and cost far more time than the probes do.

## Consequences

- A program that parses closure names out of its own stack traces can see a different name on go1.26.
- A function that stops inlining costs a call where it cost none. The overhead page counts that as part of a probe's cost.
