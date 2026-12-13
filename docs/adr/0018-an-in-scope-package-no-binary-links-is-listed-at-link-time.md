---
status: accepted, amends ADR 0003 and ADR 0005
---

# An in-scope package no binary links is listed at link time

Decided on 2026-12-13 in the chunk 6 grilling, with agent ADR 0101 and server ADR 0110.

Go has no class loading: a package is in the binary because the build linked it, and every woven class of a linked package is in `main`'s static table (ADR 0003). The JVM's never-loaded class has one Go counterpart: an in-scope package that no binary of the module links. Only the build knows which packages exist and which ones the link left out, so the listing is made when `main` is linked.

## The rule

- **The listing is a static baseline.** It declares the classes of each unlinked package, as the weaver would name them (ADR 0004): top-level functions and methods, never closures, with the mark of a generated file (ADR 0015). Each class carries `go_kind` and `go_packages` (ADR 0016). It is parsed from source alone, without type checking.
- **It is made at the link of `main`.** The tool lists the in-scope packages of the main module and of each workspace module under the include rules, with the build's `-tags`, `-mod`, `-modfile`, `-race`, `-msan`, `-asan` and `-overlay`. It subtracts every package in the link's `-importcfg`. Dependency modules are never listed.
- **Left out of the listing:** every `main` package of those modules; a package that another `main` links; a package that another package's tests import; a package that any other Go file under a listed module's directory imports, which covers files every build constraint excludes, `_` and `testdata` directories and nested modules; and each package those reach in turn. A package that only its own tests import is listed. A package with no function is left out, since it has no class.
- **Only `go build` through the wrapper makes a listing.** The wrapper passes its subcommand in an environment variable outside the settings digest. `go test` links no listing, so a test binary sends no baseline and its cached results survive an edit to an unlinked file. A plain `-toolexec` build links no listing and warns at link.
- **The link's `-V=full` answer carries a hash of the listing's inputs:** the bytes of every file the listing parses, the `go list` fields the left-out rules read, the include rules, the forwarded flags, and the tool and Go versions. Go then relinks when any of them changes. Parsing waits for the link, which runs only when the hash changed.
- **The listing travels in `main` as one string**, set by `-X` from a response file. The value is each listed package's manifest, in the format the weaver writes, gzipped and base64-encoded, so no byte of a name or a struct tag meets the response file's escaping. A value over 4 MB is not injected: the link warns and the binary sends no baseline.
- **A drift check guards the subtraction.** Every in-scope package in the link's `-importcfg` must be in the listing; if one is missing, the listing ran under a different build configuration, and the link warns and injects nothing.
- **The renderer is exact or silent.** It renders only the shapes known to match what the weaver writes, and sorts an interface literal's methods by name as go/types does. A package with any other shape, such as a dot import or an array length written as a constant expression, is sent as an `UnreadableClass` named by its import path, with no declared class. So is a package that fails to parse. The rest of the scan stays complete.
- **The runtime sends the baseline once per process**, in chunks, with the include rules, as the Java agent does. A binary with no listing sends none, and a run with no baseline makes no never-loaded claim.

## Considered options

- **List at the compile of `main`.** Rejected: the compile of `main` is cached when `main`'s own sources do not change, so an edit to an unlinked package would never reach the binary.
- **A sidecar file beside the binary.** Rejected: a deployment copies the binary and nothing else, and the file and the binary can drift apart.
- **Type-check each unlinked package.** Rejected: it needs export data for packages the build never compiled. Parse-only names matched the weaver on 99.75% of 43,318 probes over 700 packages, and every difference was a descriptor shape the allow-list can refuse.
- **Claim every unlinked package.** Rejected: a package another binary, a test or another platform's files use is not dead because this binary leaves it out.

## Consequences

- Every `go build` through the wrapper runs `go list` and hashes the listed files for the link's `-V=full` answer, and again at each link of `main`: about 0.1 s on a 21-package module and 0.6 s on 716 packages each time.
- The binary grows by the size of the injected value.
- A package that only another repository imports reads never loaded. The docs say so.
- Every build reads the imports of each Go file under the listed modules' directories, and the hash covers those files.
- A vendored copy of an in-scope package is not listed.
- The left-out rules and the name identity rest on `go list` and go/parser, and a differential test over `$GOROOT/src` pins the identity on each supported Go release.

## Amends ADR 0003

`main` carries one more value beside its static table: the listing string. It is static data set by the linker, so `main` gains no init function.

## Amends ADR 0005

The link's `-V=full` answer adds the listing's input hash to the settings digest, for `go build` only.
