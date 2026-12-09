---
status: accepted
---

# One standard-library module, which the application declares

Decided on 2026-12-09 with Luke, in the chunk 1 grilling.

The build tool and the runtime are one module, `go.otherlode.dev/go`, with the tool at `cmd/otherlode-go` and the runtime at `otherlode`. Both import only Go's standard library. The application declares the module: `go.mod` requires it, a file in `main` holds `import _ "go.otherlode.dev/go/otherlode"`, and the tool is a tool dependency (`go get -tool`), run as `go tool otherlode-go build`. The tool fails the build when the import is missing or its version differs from the tool's.

Go's minimal version selection reads the requirements of every module in the build. An application pinned at `golang.org/x/text v0.20.0` that imported one package of a module whose `go.mod` required `v0.21.0` got `v0.21.0`, though that package never used `x/text`. So any requirement of ours could change the application's other dependencies. With the standard library only, ours cannot.

## Considered options

- **Two modules, a tool needing `golang.org/x/tools` and a standard-library runtime.** Chosen first, then reopened: the standard library's `go/types` and `go/importer` were enough, and `x/tools` gave no real tolerance of newer releases (ADR 0001).
- **The tool injects the runtime unseen,** through the importcfg it passes to compile and link, with no change to the application. Rejected. It works, but neither `go version -m` nor `debug.ReadBuildInfo()` lists the injected package, so an adopter's scanners would not see code we put in their binary.
- **`go install` as the main way to get the tool.** Kept for CI images only. The tool's version then lives outside the application, and its Go release can fall behind the build's. A tool dependency builds with the application's own Go release.

## Consequences

- One version and one tag per release, so the tool and the runtime cannot drift apart.
- The module may never take a dependency outside the standard library.
