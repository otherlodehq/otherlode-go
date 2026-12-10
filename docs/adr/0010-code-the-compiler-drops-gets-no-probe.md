---
status: accepted
---

# Code the compiler drops gets no probe and no report

Decided on 2026-12-10 with Luke, in the chunk 2 grilling.

The Go compiler never builds some source. Examples are the body of an `if` whose condition is a false constant, the `else` of a true one, the clauses of a `switch` on a constant that the constant never reaches, statements after a `return`, `goto` or `panic` with no label after them, and closures inside a constant expression such as `unsafe.Sizeof(func() {})`. That code has no compiled form, can never run, and its closures get no compiler name. The weave follows the compiler's own rules for what it drops, so that dropped code shifts no closure's name, and it gives that code no probe and reports nothing for it.

This matches the Java agent, which reads class files: javac leaves such code out of the class file, so the Java agent never sees it either. It is not a silent absence, because the code is not part of the program.

## Considered options

- **Report each dropped closure as not compiled.** Rejected: it needs a new wire state, and the closure has no name the compiler gave it, so the report would rest on a name we invented.
