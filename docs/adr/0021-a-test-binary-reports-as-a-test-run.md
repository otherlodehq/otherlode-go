---
status: accepted, amends ADR 0003, ADR 0008 and ADR 0011
---

# A test binary reports as a test run, one instance per package

Decided on 2026-12-14 in the chunk 8 grilling. The advisor approved it in Luke's place; the choices that shape a dead-code claim wait for his look in `GO-STATUS.md`.

A test binary that reports as a production run makes its package a production service, and if it takes production's service name its hits hide dead code. So the tool marks a test binary at build time, and the runtime sends it as a test run whatever the environment says.

## The rule

- **A test binary is known by its main.** The build table flags a binary whose main package is the go command's generated test main. An output name ending in `.test` decides nothing, so `go build -o x.test` stays production and `go test -c -o x` is a test run.
- **A flagged binary always sends `test_run`.** `OTHERLODE_TEST_RUN=false` is ignored there. A binary the table does not flag reads `OTHERLODE_TEST_RUN` as ADR 0008 says.
- **Instance ID.** A test binary's default instance ID is its package's import path. A pinned `OTHERLODE_SERVICE_INSTANCE_ID` gets `/` and the package path appended, so the packages of one `go test ./...` never share an instance. A scheduled test run uses `-count=1`, since a cached package sends nothing and its last run expires.
- **Service name.** It stays as ADR 0008 detects it, `<package>.test`, unless one is set. The runtime prints nothing about it. Test callers reach a production service only when its name is set (ADR 0027).
- **No added output.** Under the default settings, nothing this ADR adds prints on a test process's stdout or stderr. A test may compare a child process's output byte for byte.
- **Fuzz workers report nothing.** In a process started with `-test.fuzzworker`, the runtime stays off. The coordinator process reports its own run.
- **The runtime is not injected.** A test binary links the runtime only when its package graph imports it, as in a test of `main` or a `_test.go` file with a blank import of `go.otherlode.dev/go/otherlode`. Otherwise ADR 0011's link warning stands, and the docs show the blank import.

## Considered options

- **The environment marks a test run, as today.** Rejected: a test binary with no setting becomes a tracked production service. The go command's test cache ignores the environment too.
- **Mark binaries named `*.test`.** Rejected: an output name is the adopter's choice, and a production binary flagged as a test stops counting, so live code reads dead.
- **A random instance per process.** Rejected: each package's run would replace none of its earlier runs, and the server reads one run per test instance.
- **A pinned instance used as written.** Rejected: the packages of one run would share it, and the server reads only the newest.
- **Require a service name for a test run, or warn without one.** Rejected: a misnamed test run loses callers and claims nothing, and a warning would print in every test process.
- **Inject the runtime into test mains.** Rejected after a spike. Linking it needs a nested go command that loads the module graph and picks the runtime's version during the build, and a module that does not require the runtime would need a download. Build info would not name the injected module (ADR 0002).
- **Each fuzz worker is a run.** Rejected: workers are killed, so their runs never end and multiply instances.

## Consequences

- Every unnamed test package is a service of its own. A service that only test runs reach is not listed and makes no claim.
- A test that starts its own binary again, the helper-process pattern, starts a second process on the same instance. Its counts are a run of their own, since a run is one process.

## Amended on 2026-12-14: what a test process prints

Decided in the chunk 8 build review. The advisor's rule of no added output under the default settings stands, and the build showed what it covers.

- **Delivery warnings.** In a test binary the runtime prints a delivery warning, scheduled or final, only when `OTHERLODE_EXPORT_URL` is set. With the default URL a test run that cannot deliver is missing on the server, which is visible.
- **What still prints.** A setting the runtime rejects still warns, and so does an endpoint module that turned itself off. Neither is the default case.
- **A binary built without the tool.** When the runtime finds no table and the main package's import path ends in `.test`, it stays off and prints nothing, so plain `go test` with the blank import is quiet. A production main whose import path ends in `.test` gets the same treatment: the agent is off and the instance is missing, as for any fatal problem, but it prints no error.

## Amended on 2026-12-18: the revisit items, ruled

A Fable agent ruled on the items this record marked *revisit*, at Luke's delegation, after a check of each against the code.

- **A test run's service name stays `<pkg>.test` by default.** The runtime cannot tell which production service a package belongs to. A build-time name would be a new opt-in setting, never a change of this default.
- **A binary built without the tool whose main path ends in `.test` stays off and prints nothing.** Without the build table the runtime has no structural fact, and plain `go test` must stay quiet. The link's own check reads the table's test flag instead of the suffix.
