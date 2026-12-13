---
status: accepted
---

# A dependency is a module in build info, used through references in woven code

Decided on 2026-12-13 with Luke, in the chunk 5 grilling, with agent ADR 0100 and server ADR 0109.

Go has no class loading. Every module that provided a package to the build is linked into the binary, and `runtime/debug.ReadBuildInfo` lists each one with its path, version, checksum and replacement, under `go build`, `go run` and `go test` alike. A module is linked only because some package imports it, so whether the binary needs a module turns on whether the code that imports it runs.

## The rule

- **A dependency is a module in the build info.** The runtime reads the list once at startup. The main module, any module that holds a package the include rules admit, and `go.otherlode.dev/go` are not dependencies. The standard library is never one; `golang.org/x/...` modules are.
- **Identity is the module path.** It goes in `artifact_id` with an empty `group_id`, as `GO_MODULE` from `BUILD_INFO`. `version` is the module version. A `replace` keeps the required path as the identity; the version and the location show the replacement. A directory replacement has no version, so its version is empty. The location is `path@version`, or `path => replacement` when replaced.
- **A reference is anything that keeps an import.** Any identifier that the type checker resolves (`Uses` and `Selections`) to an object of a package outside the include rules and outside the standard library: a call, a method, a type, a conversion, a composite literal, a type assertion, a generic instantiation or a constant. The reference names the package's import path, not the object.
- **References in a function ride its entry probe**, its signature's included. A closure keeps its own. References outside any function, in package-level declarations and imports, are class-level references of the file class, sent by name when the file has no function of its own. A blank import is one, so a module imported only for its `init`, such as a database driver, is referenced.
- **A function with no probe still references.** A function named `_` or one with no Go body gets no probe, and its references are class-level references of its file.
- **A skipped cgo package still references.** It is not type-checked, so each of its files records the packages it imports as class-level references.
- **Code the compiler drops still references.** It gets no probe (ADR 0010), but its import stays and the module stays linked. Its references ride the probe of the function that holds it, or the file class when it sits outside a function.
- **The weaver leaves out** paths inside the include rules, paths of the standard library (a directory under `$GOROOT/src`) and `go.otherlode.dev/go`.
- **The runtime maps a path to its module** by the longest module path in the build info that prefixes it, the main module included, and sends that mapping once per path. A path whose module is not a dependency gets no mapping.
- **A location never names the running user's home folder.** A leading home folder in a replacement directory is written as `~`, as agent ADR 0051 does for a jar path. The directory is the one recorded on the build machine, so a binary built under another user's home, such as a CI runner's, sends that path in full.
- **Everything is known at startup.** The first manifest carries the dependencies and every mapping, and sets `references_recorded` and `dependencies_listed`, even when the run has no class left to send. The agent sends no loaded counts and no absent references, since the compiler guarantees every imported package exists. A run whose build info cannot be read never sets `dependencies_listed`.
- Each referenced path and each dependency counts toward the manifest's element limit. The manifest format is 6.

## Considered options

- **List modules at build time from the link step.** Rejected: build info is in every binary and the runtime reads it in one call.
- **Name the referenced object, such as `pgxpool.New`.** Rejected: the manifest grows with every symbol, and a dependency is judged by module.
- **Leave blank imports out.** Rejected: the adopter's code names the module, and deleting the import changes what the program does.
- **Leave constants out, as javac inlines them on the JVM.** Rejected: a constant keeps the import, so deleting the code that names it can drop the module.
- **Leave out references in code the compiler drops.** Rejected: the import stays, so the module would read as referenced by nothing while the adopter's code names it.
- **Hold each dependency back until a count for it is confirmed**, as the JVM agent does (agent ADR 0036). Rejected: Go has no loaded counts, and the list is complete and fixed when the run starts.
- **Map paths to modules at build time.** Rejected for now: a cached package is not compiled again, so the weaver does not see every module boundary, and the longest prefix is exact in all but one case below.
- **Send the module graph from `go mod graph`.** Left for a later chunk with the SBOM.

## Consequences

- A module is mapped wrongly when nested modules split a path and the outer one serves a package under the inner one's path. Go needs both in the build for that, with the package missing from the inner one.
- A module referenced only from packages outside the include rules reads as referenced by nothing. Test files are not woven, so a module used only by tests is referenced by nothing in a test binary.
- A function that holds a reference only in dropped code makes the module used when the function runs. That overstates use, never disuse.
- Workspace modules other than the main one are dependencies unless the include rules admit one of their packages. Their version is `(devel)`.
