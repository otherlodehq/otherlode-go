---
status: accepted, amends ADR 0021 and ADR 0026
---

# Test files send the edges that name test callers

Decided on 2026-12-15 in the chunk 9b grilling. The advisor approved it in Luke's place; the choices marked *revisit* wait for his look in `GO-STATUS.md`.

The server names a method's test callers from the edges on METHOD probes in the newest test run of each test instance of the same service (server ADR 0047). The build tool skips every `_test.go` file, so a Go test run sends edges only from production code it links. A test caller in a test file has no name. A missing test caller claims nothing, since called only by tests needs a complete production baseline, which Go does not send. So this ADR adds names, not claims.

## Evidence

A spike wove `_test.go` files on go1.26.12 and go1.27.5. `go test` output stayed byte-identical to plain `go test` under failure: `t.Errorf` file and line, helper attribution, panic traces and example diffs. Examples, fuzz, benchmarks, `-cover`, `-coverpkg` and `-race` behaved as before, and build cache keys held. In the collector's and the server's tests, 37 and 76 production methods ran with no caller before; none did after. On the dev stack the server listed the new test callers on the unreached-clusters page. A probe that only a test file declares on a production type entered no route, scope or claim.

## The rule

- **Test files get entry probes and edges,** with the same edge rules as production code, conversions and widened calls included *(revisit)*. They get no branch sites, since nothing reads a test file's branches.
- **Scope.** An include rule that covers a package covers its external test package, matched on the test variant (`x_test [x.test]`), not on a `_test` suffix.
- **A test file the weave cannot take is skipped with a reason,** never refused: a file whose name holds a line break, one whose first line is a `//line` naming a `.go` file, or one that uses an `otherlode_` identifier. Every file of an external test package counts as a test file, whatever its name. In an external test package, such a file skips the package's weave, since the woven files would add `otherlode_` identifiers to the same package. A skip names the test file's class only, never a production type. A test build that built before still builds.
- **Methods a test file declares on a production type** are declared in the test run as probes of that class. The server reads them as part of a production class, so they are never test callers, and calls made through them name none.
- **The gate is unchanged.** A test binary never sets `call_edges_recorded`.
- **Service name** *(revisit)*. A test run keeps ADR 0021's default, `<package>.test`. Test callers reach a production service only when its name is set in the test run, and the docs say so.

## Accepted

- A call through an `export_test.go` variable, such as `var Helper = helper`, leaves no edge.
- A generated test file, such as a mock, gives no test callers, since the server drops edges from generated probes.
- A benchmark of a function a test file declares pays one increment per call.
- About 360 of 820 never-hit production methods in the server's tests gain a test caller only through a conversion (measured without a database).
- A function or method that a skipped test file declares has no probe, yet a call to it from a woven test file leaves an edge, and a method it declares appears in its type's method set. The skip names no class the server can tie these to. A test run claims nothing, so this hides nothing.
- An external test package that the listing does not see fails the link *(revisit)*. That happens under an `-overlay` that adds an external test file not on disk, since the listing does not read the overlay, and in a direct `-toolexec` build with `-tags`, since the listing gets no list flags without the wrapper. Such a build worked before test files were woven, so this is the one place a test build that built before stops building.
- An internal test file that declares a package-level name the weave generates, such as `otherlode_m`, fails the build, as it did before test files were woven. Skipping the file cannot help, since it shares the package with the generated file.

## Consequences

- Test-run manifests grow. The server's `store.test` goes from 4.33 MB to about 9.6 MB with entry probes only.
- The server stores a conversion as a CREATES edge, like a closure or a method value. A filter on the server could later drop CREATES test edges, but not conversions alone.
- Test files also send module and initialiser references, so a test run can name a module only its tests import. The server reads dependencies from production runs only.
- ADR 0026's test-binary reason changes: test files are woven, but the listing still reads a test binary's production imports only, and the generated test main is not woven.

## Considered options

- **No Go test callers.** The fallback. Rejected: the names cost manifest bytes in test runs only and claim nothing.
- **Branch sites in test files.** Rejected: nothing reads them, and they grow `store.test` to 15.6 MB.
- **Leave out conversion and widened edges.** Rejected: it drops `httptest.NewServer(h)`, the common Go handler test, and `reflect` callers, and saves 0.06 MB on `store.test`. A cut in the agent cannot be undone for stored runs.
- **Refuse a test file the weave cannot take,** as production does. Rejected: a test build that worked on the last version would stop building.
- **Default a test run's service name to the production one.** Rejected for now: the runtime cannot tell which production service a package belongs to.

## Amended on 2026-12-18: the revisit items, ruled

A Fable agent ruled on the items this record marked *revisit*, at Luke's delegation, after a check of each against the code.

- **Test callers stay in the manifest.** The growth is in test runs only, and a cut in the agent cannot be undone for stored runs. With the `<pkg>.test` default, they reach a production service only when the adopter sets the service name.
