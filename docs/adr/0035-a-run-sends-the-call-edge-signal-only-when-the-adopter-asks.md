---
status: accepted, amends ADR 0026
---

# A run sends the call-edge signal only when the adopter asks

Decided on 2026-12-17. Luke chose opt-in for v0.1.0; a Fable agent decided the name, the warnings and the rest in his place.

ADR 0026 defines the gate that decides whether a run sets `call_edges_recorded`. The flip that sends it was parked: every review round found a new shape that lost an edge, all in generics and interfaces, each fixed and pinned. A run that sets the signal and has lost an edge lets the server call live code uncalled. The hit oracle and the fixtures show no such method, but they do not cover every program.

## The rule

- **`OTHERLODE_CALL_EDGES_RECORDED`** is read at start-up. It takes `true` or `false`, ignores case and surrounding spaces, and an empty value counts as `false`. Any other value warns in the form the other boolean settings use and leaves it `false`.
- **`false`, the default:** no manifest sets `call_edges_recorded`, and nothing is printed.
- **`true`:** the gate of ADR 0026 decides. A passing gate sets the signal on every manifest of the run, including those with no classes and every chunk, and prints nothing. A failing gate leaves it unset and prints one start-up warning. The warning names the setting and every failing reason, with the importing packages.
- **A test binary** never sets the signal and prints nothing about it, whatever the setting. A test run is in no scope, so no root depends on it. This amends ADR 0026's warning for a test binary.
- **The gate is computed whatever the setting.** The setting decides only whether the signal is sent and whether a failing gate warns.
- The setting changes nothing the run sends besides the signal: the edges and labels go out either way.

## Consequences

- With the default, every Go root that would be uncalled reads "callers not recorded", and Go clusters stay one method each (server ADR 0113).
- An adopter who sets it must set it on every instance of the service. One run in scope without the signal holds back every Go root of that scope.
- Most gate reasons are fixed when the binary is built, so the setting needs a binary built with `otherlode-go build`, with `main` inside the include rules and no `-overlay`.
- The accepted gaps of ADR 0026 are the adopter's risk once the setting is on, and the docs list them.
- The wire, the collector and the server are unchanged.

## Considered options

- **Send the signal by default.** Rejected for v0.1.0: each review round found a new shape, and a lost edge invents dead code.
- **No setting; never send the signal.** Rejected: adopters who accept the listed gaps get no uncalled roots and no clusters.
- **A build-time flag.** Rejected: the other settings are read at start-up, and the gate already reads what the build recorded.
- **Name it for the server's verdict, such as `OTHERLODE_UNCALLED`.** Rejected: the agent reports observations; the name says what the run states about its own edges.

## Amended on 2026-12-18: the revisit items, ruled

A Fable agent ruled on the items this record marked *revisit*, at Luke's delegation, after a check of each against the code.

- **The setting name `OTHERLODE_CALL_EDGES_RECORDED` stands.** It states a fact, as `OTHERLODE_TEST_RUN` does, and mirrors its wire field. The edges go out either way, so a name ending in `_ENABLED` would mislead.
