---
status: accepted, amends the invariant "no atomic on a probe hit" for race builds
---

# A `-race` build uses atomic increments

Decided on 2026-12-09 with Luke, in the chunk 1 grilling.

The race detector reports the plain increment as a data race, which would fail an adopter's race-checked tests. When the compile carries `-race`, the tool emits `atomic.AddUint64` instead. A race build is a test build that already runs several times slower, so the extra few nanoseconds per hit do not matter there. Every other build keeps the plain increment.

## Considered options

- **Refuse to weave under `-race`.** Rejected: race-checked test runs would count nothing.
- **Keep the plain increment.** Rejected: adopters' race-checked CI would fail.
