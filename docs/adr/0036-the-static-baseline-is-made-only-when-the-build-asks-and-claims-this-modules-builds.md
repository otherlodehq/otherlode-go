---
status: accepted, amends ADR 0018, parked for v0.1.0 (see the end), rule superseded by ADR 0037
---

# The static baseline is made only when the build asks, and claims this module's builds

Decided on 2026-12-17. Luke chose the scope, this module's builds, and to rebuild from ADR 0018; a Fable agent decided the rest in his place.

ADR 0018 lists every in-scope package no binary of the module links. Its claim covered every configuration of each `go.mod` on disk, which needed a resolver for every import that leaves the module, under every `go.mod` that governs it. Five review rounds each found a false claim in that resolver. A false never-loaded row tells an adopter to delete live code.

This record restates the whole rule. It replaces ADR 0018's rule and its amendment of 2026-12-14 wherever they differ.

## The claim

A Go class reads never loaded when its package is inside the include rules and no build of this module links it: no command, no test of another of its packages, on no platform and under no build tag. A dependency's own tests are not builds of this module. The package is what is unlinked; the listing names its types and files.

## The rule

- **The listing never resolves an import that leaves the listed module.** It reads the import graph inside the module from files. For each module that `go.mod` requires, it asks only whether any of that module's files imports a package of the listed module.
- **One listed module:** the module whose `go.mod` governs the build, which is the `GOMOD` of the directory `otherlode-go build` runs in, after `-C`. The walk covers that module's directory tree and nothing above or beside it.
- **Candidates** are the in-scope packages of the listed module, minus every package in the link's `-importcfg`, minus anything a root reaches. Packages of dependency modules are never listed, even inside the include rules. A `main` package is never a candidate. A package with no function is left out.
- **The walk reads every `.go` file under the module, whatever its build constraints.** It skips `.git` and a `vendor` directory at the module root. It does not follow a symlinked directory, and reads a symlinked file.
- **Roots:** every package in the link's `-importcfg`; every `main` package under the module; the imports of every `_test.go` file of packages other than its own; every file whose package clause differs from its directory's package; and every `.go` file under the module directory that is not part of a listed package, such as a nested module, `testdata`, or a `_` or `.` directory. Reach is transitive over the non-test files of listed packages. A candidate any root reaches is left out.
- **A walked file whose import block does not parse still gives roots.** Every import the parser recovered before the error counts, and so does every package of the listed module whose import path occurs anywhere in the file's bytes. This holds in the module and in a dependency's source. A build that compiles such a file fails, and a build whose constraints exclude it never compiles it. `golang.org/x/tools` ships such files under `testdata`.
- **Dead imports dead.** A package only its own tests import is listed, and so is a package only listed packages import.
- **Dependencies are searched, not resolved.** The build list is the `require` lines of `go.mod` with its `replace` lines applied. For each required module the listing reads the import blocks of every `.go` file in its source: its module cache directory or its `replace` directory. In vendor mode it reads every `.go` file under `vendor/`, since a build can link a vendored package that `vendor/modules.txt` does not list. A listed package that any of those files imports is a root, whether or not a build links that dependency.
- **A `replace` line with a version** applies only when that version equals the `require` line's.
- **The search rests on three properties of a `go.mod` at go 1.17 or later:** it names every module that provides a package to any build or test of the module, on any platform and tag set; `go build` refuses a `go.mod` that lacks one; and the version a build selects is the version on the `require` line after `replace`.
- **Vendor mode** (`-mod=vendor`, or a `vendor/modules.txt` at the root with no `-mod` override) reads `vendor/` only and needs no module cache. Outside vendor mode, a `vendor` directory at the root is searched as well as the module cache.
- **In vendor mode, every import of a walked file under a required module's path must be a package in `vendor/`.** A stale `vendor` tree lets another build link an unvendored package under `-mod=readonly`.
- **The listing fails closed.** Each case below gives one link warning that names the reason, and no listing:
  - `GOWORK` in effect;
  - `-mod=mod`, `-modfile`, no `go` directive or one below 1.17, or an `exclude` line naming a version a `require` line names;
  - a required module's source absent from disk, with a warning that names the module and says to run `go mod download`;
  - `vendor/modules.txt` and `go.mod` disagreeing on the module list, or an import missing from `vendor/` in vendor mode;
  - the main package outside the listed module;
  - a walked file whose import block does not parse, when the build's Go release is newer than the release that built `otherlode-go`;
  - an unreadable directory, a tree over the walk's file cap, or an encoded listing over 4 MB;
  - the drift check.
- **`-overlay` and a plain `-toolexec` build attempt no listing.** With the setting on, the link warns once.
- **The drift check has two halves.** Every in-scope package in the link's `-importcfg` under the listed module's path must be a package the walk found. Every other non-std package in the `-importcfg` must lie under a required module's path.
- **A baseline class's `go_packages` may hold more than a loaded class's.** It holds its own package, each package a declared method's descriptor names, and each package any function literal's signature in the class names, whether or not the weave drops that literal. A loaded class names a dropped literal's package nowhere. A reader uses an entry only when the descriptor in hand names its path, so an extra entry is never read.
- **An array length is rendered** when it is an integer constant expression over literals, `len` of a string literal and constants the package declares with an integer type or none, each with its own value. A length that names another package's constant, `iota` or an implicitly repeated value makes the package unreadable.
- **With `GODEBUG=gotypesalias=0`, no package is listed.** go/types then prints an alias's target, which the source does not name.
- **The renderer is exact or silent,** as ADR 0018 says. It reads the candidate files that the build's own configuration compiles: `GOOS`, `GOARCH`, cgo, `-tags`, `-race`, `-msan`, `-asan` and the release tags, matched on file constraints with no command. A candidate with no such file, or whose files disagree on the package clause, is not listed. The `package` clause of an imported package is read from `$GOROOT/src`, the listed module or a required module's source. An import whose clause cannot be read makes the candidate an `UnreadableClass`.
- **The listing has no side effects.** It runs no `go` command, makes no network request and writes nothing outside the link's work directory.
- **Only `otherlode-go build` makes a listing.** With the setting on and no `-overlay`, the wrapper runs one `go env`, honouring `-C`, and passes `GOMOD`, `GOWORK`, `GOMODCACHE`, `GOROOT` and the effective flags to the link in one environment variable outside the compile digest. The flags come from the arguments and from `GOFLAGS`. A link without that variable makes no listing.
- **The link's `-V=full` answer carries a hash of the listing's inputs.** The inputs are the path and bytes of every `.go` file and `go.mod` under the module, `vendor/modules.txt`, and every file read under a `replace` directory or `vendor/`. A module cache directory enters by its path, its version and whether it is present. The hash also covers the include and exclude rules, the setting, the effective `-tags`, `-mod`, `-modfile`, `-race`, `-msan` and `-asan`, `GOOS`, `GOARCH`, `CGO_ENABLED`, `GOMOD`, `GOWORK`, `GOMODCACHE` and `GOROOT`, and the Go releases of the build and of `otherlode-go`. A failed listing hashes its reason, so it does not relink on every build.
- **The listing lives in an unexported string of the runtime package**, set with `-X` from a response file the tool writes. The value is each listed package's manifest in the weaver's format, concatenated, gzipped and base64-encoded. `main`'s compile and the table format do not change.
- **The runtime sends the baseline once per process,** in chunks, with the include rules. `scanned_at` is the process's start time.

## The setting

- **`OTHERLODE_STATIC_BASELINE_ENABLED`** takes `true` or `false`, ignores case and surrounding spaces, and an empty value counts as `false`. Any other value warns and counts as `false`. The default is `false`.
- **`otherlode-go build` reads it.** With it off, the build walks nothing, hashes nothing and links no listing, and its output equals a build without the setting. It enters only the link's `-V=full` hash, so changing it relinks and recompiles nothing.
- **At start-up,** a binary that carries a listing sends it unless the setting is `false`, and then prints nothing. A setting of `true` on a binary with no listing warns once, naming the setting and saying that `otherlode-go build` reads it.
- **A test binary** makes and sends no baseline, whatever the setting, and prints nothing about it.

## Considered options

- **Every configuration of each `go.mod` on disk,** as ADR 0018 amended. Rejected: it needs a resolver for every import that leaves the module. Five rounds each found a false claim in it.
- **Workspaces in the same step.** Deferred: a workspace needs the version selected for each dependency, which no workspace `go.mod` has to state. A later record adds workspaces behind their own review. If that review finds a false claim, workspaces stay a documented limit.
- **On by default.** Rejected for v0.1.0: every round found a false claim, and a false never-loaded row invents dead code.
- **Read the setting at start-up**, as ADR 0035 does. Rejected: the call-edge gate costs nothing more at build, but the listing walks the tree on every build, grows the binary and warns at link. Read at build, the setting keeps a bug in the walk away from an adopter who did not ask.
- **A new setting name.** Rejected: the JVM agent publishes this name for the same wire message, with the same default and the same reason, its cost.
- **Ask whether a main reaches a dependency that imports a listed package.** Rejected: it needs the dependency-to-dependency graph that scope B leaves out. A dependency's import is a root whatever links it.
- **Match the weave's `go_packages` exactly.** Rejected: the weave drops a literal in code that a constant condition removes, so matching it means repeating the type checker's constant folding from syntax. The first build of that walk made a false entry the review found.
- **Keep the string in `main`**, as ADR 0018 wrote. Rejected: a variable in the runtime package leaves `main`'s compile and the table format unchanged.

## Consequences

- The listing cannot see a package that only another repository, a parent module or a sibling module imports. That package reads never loaded, and the docs say so.
- A nested module is another module. A package it reaches only through one of its own dependencies reads never loaded; a package one of its files imports directly does not.
- A command in the module that is never deployed still keeps every package it imports off the list.
- A hand-edited module cache gives a stale listing, since a cache directory enters the hash by path and version.
- Every `otherlode-go build` with the setting on reads and hashes every Go file under the module: about 20 ms for 584 files, and 180 ms more for a `vendor` tree of 9,800 files. Each link of `main` also reads the import blocks of every required module's source: 0.65 s for 228 modules and 25,000 files, and 2.5 s when none of them is in the page cache. The binary grows by the listing's size.
- A workspace build sends no listing until the later record lands.
- Server ADR 0110 judges the baseline unchanged; a Go service built without the setting shows what it shows today.

## Amends ADR 0018

The claim covers this module's builds, not every configuration of each `go.mod` on disk. The listing never resolves an import that leaves the module, and the per-`go.mod` resolution of the 2026-12-14 amendment is dropped. A setting read at build decides whether a listing is made. The string lives in the runtime package, so ADR 0018's amendment of ADR 0003 no longer applies.

## Amended on 2026-12-18: parked for v0.1.0

A Fable agent decided this in Luke's place, under the merge gate recorded before the gate ran.

The gate's fresh verifier found a false claim. The module's `go.mod` requires module A only. A second module file in the same directory also requires module X, and a command of the module imports X, which imports a listed package. `otherlode-go build` of another command lists that package, and `go build -modfile` of the first command links it. A `-mod=mod` build that adds the requirement to `go.mod` does the same. The search rests on `go.mod` naming every module that provides a package to a build, which holds only for a read-only or vendor build of that `go.mod`. The gate parks the work on any false claim from that verifier, and the limits above were frozen before it ran.

- **v0.1.0 makes and sends no listing.** The walk, the dependency search, the hash and the wiring are left out of it.
- **The setting only warns.** This replaces the section "The setting" above. `OTHERLODE_STATIC_BASELINE_ENABLED` set to any value but empty or `false`, ignoring case and surrounding spaces, gives one warning from `otherlode-go build` and one from the agent at start-up. Each warning names the value and says this release has no static baseline. The build's output equals a build without the setting. `otherlode-go test`, a test binary and an agent that is off print nothing about it.
- **The park does not revive ADR 0018's rule.**
- **A reopening is a new record after v0.1.0,** with its own gate and its limits frozen before the gate runs.
