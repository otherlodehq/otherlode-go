---
status: proposed, supersedes ADR 0006 once confirmed
---

# A `-race` build counts in a `//go:norace` function

Proposed on 2026-12-09, after a test showed that ADR 0006's atomic increments hide real data races.

The race detector reports the plain increment as a data race, so a race build cannot inline it. ADR 0006 chose `atomic.AddUint64` instead. The race detector treats an atomic operation as synchronisation, though. Two goroutines that both hit a probe gain an ordering between them, and a real race between them goes unreported. On Go 1.26.11 and 1.27.5, a write and a read of a shared variable gave one race report with no probe and one with a `//go:norace` probe. With an atomic probe they gave none. Under ADR 0006, the app's race-checked tests would find fewer races with the agent than without it, which breaks the rule that an app with the agent runs as it does without it.

When the compile carries `-race`, each woven package gets one unexported function marked `//go:norace` that does the plain increment, and every probe calls it. The race detector neither checks that access nor orders anything by it, and `//go:norace` is honoured outside the runtime on both releases. Concurrent hits can lose an increment, as in every other build. A race build is a test build that already runs several times slower, so the call costs nothing that matters. Every other build keeps the inlined plain increment.

## Considered options

- **Atomic increments (ADR 0006).** Rejected: they hide races in the adopter's code.
- **Refuse to weave under `-race`.** Rejected: race-checked test runs would count nothing.
- **Keep the inlined plain increment.** Rejected: adopters' race-checked CI would fail on the agent's own counters.
