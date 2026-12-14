---
status: accepted
---

# A test binary that links woven code but not the runtime warns at link

Decided on 2026-12-10 with Luke, in the chunk 2 grilling.

`otherlode-go test ./shop` weaves `shop` and links its counters into `shop.test`. Nothing in that binary imports `go.otherlode.dev/go/otherlode`, so the counters count and nothing ever reports them. The tool warns when it links such a test binary, naming the binary and the import it lacks. It does not refuse, since refusing would fail `otherlode-go test ./...` on every library package. How a test binary should report is the testkit chunk's decision.

## Consequences

- A cached test result skips the link, so a cached run prints no warning.

## Amended on 2026-12-14: the warning stays

Linking the runtime into a test binary that does not import it was spiked and rejected (ADR 0021). The warning stays, and the docs show the fix: a blank import of `go.otherlode.dev/go/otherlode` in one of the package's `_test.go` files. A test that imports the testkit links the runtime already.
