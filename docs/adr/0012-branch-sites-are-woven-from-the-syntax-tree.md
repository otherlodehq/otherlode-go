---
status: accepted
---

# Branch sites are woven from the syntax tree

Decided on 2026-12-11 with Luke, in the chunk 3 grilling, with agent ADR 0097.

The Java agent counts each outcome of a conditional jump or switch in bytecode. The weave reads Go source, so it finds sites in the syntax tree instead, puts one counter on each outcome, and reports the sites on the same wire messages. Each counter is a plain increment, or the `-race` helper of ADR 0009.

## The sites

- **`if`.** The then block is `FALL_THROUGH` and the else side is `TAKEN`, and the condition reads as written, since the server reads `FALL_THROUGH` as the condition being true. An `if` with no `else` gets `else {` and its counter `}` appended. An `else if` becomes `else {` with the counter, then the inner `if`, then `}`, so the else side counts even when the next condition or its init statement panics.
- **`switch` and type switch.** One `CASE` per clause, labelled with the clause's values or types, and `DEFAULT` for the default clause. A switch with no default gets one that holds only its counter. `case 1, 2:` is one outcome: telling the values apart would mean testing the tag again. `case_key` stays unset.
- **`select`.** One `CASE` per communication clause, labelled with its send or receive, and `DEFAULT` when the source has one. The weave never adds a default, since a default makes a `select` non-blocking. The counter runs after the communication completes.
- **Loops.** A `for` loop with a condition and a `range` loop each have one outcome, `LOOP_BODY`, counted at the top of every iteration. The condition is the loop's header (`i < n`, `range items`). The exit side is not counted. A loop with no condition and no range clause has no site, since its body runs whenever the loop is reached.

A clause that a `fallthrough` enters counts at its top, so its count includes the entries by fallthrough. No outcome is ever computed by subtracting one counter from another: the counters are read without synchronisation, and a difference could read as a false zero.

`&&` and `||` are not split. An `if` counts its whole condition, so "the right operand was never false" is not reported. Code the compiler drops gets no site, by the rules of ADR 0010, including an `if` on a constant and a switch clause a constant tag never reaches.

## What each site carries

- **Condition and labels** come from the source between the node's start and end. Comments are removed, each run of whitespace becomes one space, each string literal is its own part with its unquoted value, and a function literal is a placeholder. A rune literal stays code. A condition that would be only placeholders is left empty.
- **Keys** follow agent ADR 0031 over the syntax tree. A site key is a digest of the class, the method, the descriptor and a fingerprint of the site. The fingerprint holds the condition's syntax tree with its identifiers and literals, and no positions. It also holds the site's init statement and the statement before the site in its block, when there is one. A branch key adds the outcome: its role, and its label for a case. Sites in one method with the same fingerprint get no key.
- **An outcome's region** is its block. When every other outcome of the site ends by leaving (a `return`, a `panic`, a `goto`, a `continue`, or a `break` out of the enclosing statement), the region also takes the statements after the site in its block, up to the next label. So the side of `if err != nil { return err }` that stays guards the rest of the block.
- **Guard** is the innermost counted outcome of the same function whose region holds the site. A closure's sites look no further than the closure.
- **Guarded lines** are the lines that lie wholly inside the outcome's region. A line the region shares with other code is partly guarded. The skip side of an `if` whose then block does not leave guards nothing.
- **Outcome order** follows the wire: an `if` lists `TAKEN` then `FALL_THROUGH`, and a `switch` or `select` lists its clauses in source order and then `DEFAULT`, wherever the default sits.
- **Order.** `site_index` and `branch_index` count every site and outcome of a class, in the order the manifest lists its methods and then in source order within each.
- **Under `go test -cover`** the compiler receives cover's rewrite, which adds a counter statement to every block and turns `else if` into `else { counter; if }`. The weave splices into cover's output, and reads every site's metadata from the original file that cover's `//line` names. The two must agree on each function, site, line, condition, case label, role and counter, or the build fails.

## Considered options

- **Operand sites for `&&` and `||`, as the Java agent has.** Rejected for this chunk. A helper per operand stays one increment only while the compiler inlines it, and it costs 19 against the limit of 20 for a call inside a large function. Each wrapped operand also adds 22 to 25 to its function's own inline cost, and it cannot wrap an operand of a named bool type. A later chunk measures them on a real service.
- **One outcome per value in `case 1, 2:`.** Rejected: the weave would have to evaluate the tag again or keep it in a variable and compare it.
- **Splitting a fallthrough target into "matched" and "fell through" by subtraction.** Rejected because of the false zero above.
- **Counting a loop's exit.** Rejected: it costs a wrapped condition on every test, and a loop that never ended by its condition is rarely something to act on.
- **Regions as blocks only, with no early exit.** Rejected: the UI says an outcome that guards nothing leaves "the code after it" running the other way, which is false for the side of an early return that stays.
- **Under `-cover`, metadata read from cover's output, skipping its counter statements.** Rejected: it means recognising cover's statements by their form and variable names, which can change with any Go release. Read from cover's output as it is, an error check holds two statements and is not routine, and each key takes in a counter, so a test run with coverage would name its sites apart from a production build.
- **A fingerprint of the condition alone, as in Java.** Rejected: `if err != nil` repeats many times in one Go function, so most error checks would get no key. With the statement before them, each check that follows a different call gets one.

## Consequences

- A loop's counter runs on every iteration. In the spike, a 100-iteration loop with a tiny body went from about 35 ns to about 210 ns. The Java agent pays a probe per iteration too.
- The added `else` and `default` change neither compiling, `go vet` nor behaviour. The spike checked each site kind on go1.26 and go1.27, plain, under `-race` and with inlining off.
- Moving a statement in front of an `if` changes that site's key, so its history starts again.
