---
status: parked (see the end), supersedes ADR 0036's rule, amends ADR 0018
---

# A binary declares the classes its own link left out

Decided on 2026-12-18. Luke chose the claim after the chunk 6 park. A Fable agent decided the rest in his place.

ADR 0018 claimed that no build of the module, on any configuration of each `go.mod` on disk, links a listed package. ADR 0036 narrowed that to this module's builds. Both claims describe builds the tool never sees, and each review round found one it did not model: a resolver case, a `-modfile` or `-mod=mod` build, a loose file. The claim was too wide to prove from files.

This record makes the claim one the link knows. It restates the whole rule and replaces ADR 0036's rule wherever they differ. ADR 0036's park for v0.1.0 holds until a release after v0.1.0 ships this record.

## The claim

A binary declares the classes of each in-scope package of its own module that its link did not hold, less the packages the trim leaves out. The server reads a Go class as never loaded when a binary of the service declared it and no run of the service mentioned it (server ADR 0110). So a never-loaded Go class was in no binary of this service that reported. The listing makes no claim about any other build.

The trim is not part of the claim. It only removes rows, so a package the trim misses is still a true row.

## The rule

- **The listed module is the `GOMOD` module** of the directory `otherlode-go build` runs in, after `-C`. Its path is read from the effective module file, which is the `-modfile` file when one is given. Under `GOWORK` it is the same module, and other workspace modules are never listed. A main package outside the listed module gives one link warning and no listing. The link learns the main package's import path from `TOOLEXEC_IMPORTPATH`, which the go command sets for each link, so a cached compile of `main` changes nothing.
- **Candidates** are the in-scope packages of the listed module that the walk finds, minus every package in the link's `-importcfg`, minus every package the trim leaves out. A `main` package is never a candidate. A package with no function is left out. Packages of dependency modules are never listed, even inside the include rules.
- **The walk reads every `.go` file under the module directory, whatever its build constraints.** It skips `.git`. Under a `vendor` directory at the module root it reads no file and records every symlink. It does not follow a symlinked directory, and reads a symlinked file. A directory below the root starts a nested module when its `go.mod`, followed through any symlink, is a regular file. A directory whose import path is not a valid import path, such as one holding `@`, is no package of the module.
- **The trim leaves out any candidate a root reaches.** The roots are:
  - every `main` package under the module;
  - the imports of every `_test.go` file of packages other than its own;
  - every file whose package clause differs from its directory's package;
  - every `.go` file under the module directory that is not part of one of the module's packages, such as a nested module, `testdata`, a `_` or `.` directory, a directory with no valid import path, or a file whose name starts with `_` or `.`.

  Reach is transitive over the non-test files of every package of the module, in scope or not. The trim reads no file outside the module directory.
- **A symlink puts its target's packages off the list.** A candidate is left out when any symlink under the module, to a file or to a directory, resolves to the candidate's directory, into it or above it. This holds for a symlink anywhere under the module, `testdata` and nested modules included.
- **A walked file whose import block does not parse still gives roots.** Every import the parser recovered before the error counts, and so does every package of the listed module whose import path occurs anywhere in the file's bytes.
- **Dead imports dead.** A package only its own tests import is listed, and so is a package only listed packages import.
- **The renderer is exact or silent,** as ADR 0018 and ADR 0036 set it:
  - It reads the candidate files the build's own configuration compiles: `GOOS`, `GOARCH`, the architecture level such as `GOAMD64`, `GOEXPERIMENT`, cgo, `-tags`, `-race`, `-msan`, `-asan` (from the build's flags alone, never from the tags `go list` reports) and the release tags of the build's Go release, not the tool's, matched on file constraints with no command. A candidate with no such file, or whose files disagree on the package clause, is not listed.
  - A baseline class's `go_packages` may hold more than a loaded class's, as ADR 0036 set it.
  - An array length is rendered only as ADR 0036 set it.
  - With `GODEBUG=gotypesalias=0`, no package is listed.
  - A package the renderer cannot render exactly is an `UnreadableClass` named by its import path.
- **The resolver names each import's package clause for the renderer.** A standard-library import is read from `$GOROOT/src`, and an import of the listed module from the walk. Any other import is read only in a read-only or vendor build of an effective module file at `go 1.17` or later: through the build list with `replace` lines applied, from the module cache, a `replace` directory or `vendor/`. A `replace` line with a version applies only when that version equals the `require` line's. A relative `replace` path resolves against the module root, also under `-modfile`. A module named by an `exclude` line at a version a `require` line names is not read. In a `GOWORK` build, a `-mod=mod` build, or under a missing `go` line or one below 1.17, a candidate that imports a package outside the standard library and the listed module is an `UnreadableClass`. So is a candidate whose import the resolver cannot read. The module mode alone never fails the listing; the drift check below can.
- **The listing fails closed.** Each case below gives one link warning that names the reason, and no listing:
  - an unreadable directory under the module, or a tree over the walk's file cap;
  - an encoded listing over 4 MB;
  - `GODEBUG=gotypesalias=0`;
  - `plugin` in the link's `-importcfg`, a `-buildmode` other than `exe` or `pie`, or `-linkshared`;
  - a build flag the tool cannot read, `-tags` quoted or separated by spaces, a compiler other than gc, or a `GOFIPS140` snapshot;
  - the drift check.
- **The drift check.** Every package in the `-importcfg` under the listed module's path must be a package the walk found, unless it lies under a nested module's path. Where the resolver reads no dependency, a linked package under the listed module's path that the walk did not find fails the listing, even when another module holds it. Where the resolver reads dependencies, such a package passes when it lies under a longer module in the build list, and every other non-standard package in the `-importcfg` must lie under a module in the build list.
- **A test binary makes no listing.** The link is a test binary's when its `-importcfg` holds `testing/internal/testdeps`. A command whose name ends in `.test` is listed as any other.
- **`-overlay` and a plain `-toolexec` build attempt no listing.** With the setting on, the link warns once.
- **Only `otherlode-go build` makes a listing.** With the setting on and no `-overlay`, the wrapper reads `go env` honouring `-C`, and passes `GOMOD`, `GOWORK`, `GOMODCACHE`, `GOROOT`, the main package's import path and the effective flags to the link in one environment variable outside the compile digest. The flags come from the arguments and from `GOFLAGS`. A link without that variable makes no listing.
- **The link's `-V=full` answer carries a hash of the listing's inputs:**
  - the path and bytes of every `.go` file and `go.mod` the walk reads, and of every C, assembly, Fortran, SWIG and `.syso` file under the module, and each symlink's target;
  - the effective module file and `vendor/modules.txt`;
  - every file the resolver reads under a `replace` directory or `vendor/`;
  - each module cache directory the resolver reads, by its path, its version and whether it is present;
  - the include and exclude rules and the setting;
  - the effective `-tags`, `-mod`, `-modfile`, `-race`, `-msan`, `-asan`, `-buildmode` and `-linkshared`;
  - `GOOS`, `GOARCH`, the architecture level, `GOEXPERIMENT`, `CGO_ENABLED`, `GOMOD`, `GOWORK`, `GOMODCACHE` and `GOROOT`;
  - the Go releases of the build and of `otherlode-go`.

  A failed listing hashes its outcome, so it does not relink on every build.
- **The listing lives in an unexported string of the runtime package**, set with `-X` from a response file the tool writes. The value is each listed package's manifest in the weaver's format, concatenated, gzipped and base64-encoded. `main`'s compile and the table format do not change.
- **The runtime sends the baseline once per process,** in chunks, with the include rules, as the JVM agent sends its own. `scanned_at` is the process's start time.

## The setting

- **`OTHERLODE_STATIC_BASELINE_ENABLED`**, as `otherlode-go build` reads it, takes `true` or `false`, ignores case and surrounding spaces, and an empty value counts as `false`. Any other value warns and counts as `false`. The default is `false`.
- **`otherlode-go build` reads it.** With it off, the build walks nothing, hashes nothing and links no listing, and its output equals a build without the setting. It enters only the link's `-V=full` hash, so changing it relinks and recompiles nothing.
- **At start-up,** a binary that carries a listing sends it when the setting is unset, empty or `true`, and then prints nothing. The build is the opt-in, and the run is only an off switch. A setting of `false` sends nothing and prints nothing. Any other value warns once and sends nothing. A setting of `true` on a binary with no listing warns once, naming the setting and saying that `otherlode-go build` reads it.
- **A test binary** makes and sends no baseline, whatever the setting, and prints nothing about it.

## The gate

These limits freeze before the gate runs. A false claim is any of:

- a declared class whose package the same binary's link held, or any of whose files that link compiled under another path;
- a declared class that the build's own configuration does not compile;
- a declared class whose name differs from the name the weave gives that class when another binary links its package in the same configuration;
- a baseline marked complete whose chunks do not hold every class the listing encoded;
- a `docs/site` sentence that a fixture falsifies.

A row for a class another build links is not a false claim, and nor is a trim miss or a row from a limit the consequences name.

A stale listing is a defect to fix, not a false claim, unless it gives one of the above.

The mechanical oracles are:

- the renderer's differential against the weave;
- an accounting property: every in-scope package the walk finds is linked, listed, trimmed or reported unreadable;
- the fingerprint property test: a change to any input changes the hash;
- a linked-set differential: for random fixtures, the `-importcfg` subtraction matches `go list -deps` of the same build, in tests only;
- a cross-run test: binary A does not link a package and binary B does, in the same configuration, and every class A declares for it appears in B's manifest under the same name;
- a resolver differential against `go list -f '{{.Name}}'`;
- the six chunk 6 gate findings as regression fixtures, and fixtures for a symlinked directory, a host that imports `plugin`, and a file gated on a `go1.N` tag newer than the tool's release.

A fresh verifier gets only this record, the docs and the code. A false claim in a class this record already closes parks the work. A new class gets one fix and one more verifier, and any false claim from that verifier parks the work.

## Considered options

- **No trim.** Rejected: Go keeps test helpers and generated mocks in the main tree, and a module often holds several commands deployed as separate services. Each would read never loaded.
- **Trim by tests only.** Rejected: a package only a sibling command uses would read never loaded.
- **A Go-only name, such as "never linked".** Rejected, as server ADR 0110 rejected it: never loaded already means "in scope, never in a running process of this service".
- **The normal review loop as the only gate.** Rejected: the renderer's names are still a claim, and a false never-loaded row tells an adopter to delete live code.
- **Every build of the module, as ADR 0018 and ADR 0036 claimed.** Rejected: see the opening.

## Consequences

- A class reads never loaded when this service's binaries left it out, even when another service, another repository, a dependency, a sibling workspace module or a binary built without `otherlode-go` uses it. The docs say so.
- A command in the module that is never deployed still keeps every package it reaches off the list.
- A build in a workspace, under `-mod=mod` or with `-modfile` makes a listing. Its candidates that import a package outside the standard library and the module are unreadable unless the resolver can read them.
- A hand-edited module cache gives a stale listing, since a cache directory enters the hash by path and version.
- Every `otherlode-go build` with the setting on reads and hashes every Go file under the module. The binary grows by the listing's size.
- A symlink from outside the module into a candidate, and a hard link, are invisible to the walk. A binary that compiles a candidate's file through one may declare it.
- `internal/gomod` serves the resolver. The dependency search of ADR 0036 is dropped.
- Server ADR 0110 gets an amendment that retracts its 2026-12-17 bullets saying a declared Go package is one no build of the listed module links, and that a workspace build sends no baseline.

## Supersedes ADR 0036's rule

ADR 0036's claim, its dependency search and its fail-closed cases for `GOWORK`, `-mod=mod`, `-modfile`, an old `go` line and an absent module source are replaced by this record. Its setting, its storage in the runtime package and its renderer rules stand as restated here.

## Amends ADR 0018

The claim covers this binary's link, not every configuration of each `go.mod` on disk.

## Amended on 2026-12-18: the link checks files against the build's own list

Slice 1's review found five cases where the link compiled a candidate's file under another import path. Each came from a path rule that modelled the go command. This amendment asks the go command instead. A Fable agent decided it in Luke's place.

- **The walk tests names by stat.** A directory is a `vendor` or `.git` directory when a stat of that name in its parent gives the same directory. Under each one, at any depth, the walk reads no file and records every symlink. These entries do not count toward the file cap. A directory below the root starts a nested module when a stat of `go.mod` in it succeeds and gives anything but a directory. This replaces "skips `.git`", the root-only `vendor` rule and "is a regular file".
- **The wrapper lists the build.** With the setting on, `otherlode-go build` runs `go list -deps` with the build's own flags, environment and package arguments, less `-o`. It writes each package's import path, directory, `GoFiles` and `CgoFiles` to a file and passes the file's path to the link.
- **The link checks the list.** Every package in the `-importcfg` must be in the list, apart from the packages the tool adds to the link.
- **A candidate is left out when the build compiles one of its files.** The test covers every `.go` file in the candidate's directory, whatever its build constraints, against the listed files of this link's packages: the main package and each `-importcfg` package. A build of several binaries lists them all, and a file only another binary compiles does not leave a candidate out here. Two files match when `os.SameFile` holds after both are followed through symlinks. The import path the build used does not matter.
- **The listing fails closed** in three more cases: `go list` fails, an `-importcfg` package is missing from the list, or a `replace` directory of the effective module file is the same directory as the module root.
- **The list names a package once.** A package the list names with a bracketed suffix, such as a per-main copy for profile-guided optimisation, counts as the package without it.
- **The fingerprint** also holds the list's content, not the path of the file that carries it, and which walked files are the same file as a listed one. A copy that becomes a hard link with the same bytes changes it.
- **The oracles.** The linked-set differential is a build-time check, and a test pins it. Fixtures are added for a workspace vendor directory below the root, a symlink under `.git`, a `go.mod` that is a symlink to a non-directory, a `replace` to the module root under `-modfile`, a hard link, and a symlink from outside the module.

Consequences:

- The module's own packages under any directory named `vendor` are never listed.
- Every build with the setting on runs one `go list -deps`.
- A binary that compiles a candidate's file through a hard link, or through a symlink from outside the module, does not declare it. Another binary of the service that does not compile the file still may. This replaces the consequence on those links.
- A copy of a file is another file. A binary that compiles only the copy may declare the original.
- A file that changes between the list and the link gives a stale listing.

Considered: one more path rule per case. Rejected: each rule copies a go command rule, and the review found five that the copies missed.

## Amended on 2026-12-18: parked

A Fable agent decided this in Luke's place, under the park rule recorded before the verifier ran.

The gate's fresh verifier reproduced two false claims under the gate's first bullet. In each, an `-overlay` build listed a package whose file the link compiled under another path, and the binary ran that file's code.

- `-asmflags -args -overlay=FILE` hid the overlay from the tool's check. The check stopped at the token `-args`, which here is the value of `-asmflags`.
- An `-overlay` in the `GOENV` file was missed when `go env` failed in the directory the tool ran from and `-C` named the module.

The record says an `-overlay` build attempts no listing, and no consequence names it as a limit. The park rule recorded before the run says any such false claim parks the work with no fix round.

- **Nothing of this record ships.** ADR 0036's park holds, with no release named. The setting only warns, as that record says.
- **The work is kept** in git history, merged without changes into the tree by commit 05c28f1: the runtime at ed1a987, and the build side with the file check at 7b45c83, with the verifier's scripts in `parked-6b/`.
- **Unverified:** an overlayfs view of a directory gives the same inode under another device, so `os.SameFile` does not match the two paths. The verifier could not mount one without root.
- **A reopening is Luke's call** and a new record. Its premise would be that the tool reads no go command grammar: flags, environment and overlay come from the go command, run in the build's own directory with its own arguments. Any error from that command, and any overlay, fails the listing closed. Both false claims become fixtures, the overlayfs case is settled first, and a fresh gate is frozen before it runs.

## Amended on 2026-12-20: where the parked work lives

Before the repository went public, the working branch that held commit 05c28f1 was deleted, and with it 05c28f1, ed1a987 and 7b45c83. The parked work lives on two branches, each one commit on master's c997a75:

- `parked/6b-runtime` at 9069db8, with ed1a987's tree.
- `parked/6b-build` at 9e2208e, with 7b45c83's tree. Its `parked-6b/` scripts read `W` and `V` from the environment in place of one session's paths.
