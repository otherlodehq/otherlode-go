---
title: Compatibility
description: The Go releases, build flags, packages and frameworks the Go agent works with, what its build tool refuses, and what the agent leaves uncounted on a release it has not read.
order: 110
---

## Go releases

The agent builds and runs with Go 1.26 and Go 1.27, and its tests run against both. The module requires `go 1.26`.

Build `otherlode-go` with the Go release of your app or a newer one. A tool built with an older release can't read the packages a newer compiler produces, and the build fails:

```text
otherlode-go: otherlode-go was built with go1.26.12, which cannot read packages compiled by go1.27; build otherlode-go with go1.27 or newer (cannot decode "fmt", export data version 5 is greater than maximum supported version 2)
```

A tool built with a newer release builds apps with an older one. Run the tool as a tool dependency, as [Build your app with the agent](build#install-the-build-tool) says, and the go command builds it with the release that builds your app.

The agent refuses a development Go toolchain:

```text
otherlode-go: <version> is a development Go toolchain, which otherlode-go does not support; use a Go release
```

### Standard library edits

Two features edit the Go standard library as it compiles, and each does so only for a release line it holds a copy of:

- `net/http`, to count routes. See [Endpoints](endpoints#what-the-agent-changes-in-nethttp).
- `internal/runtime/exithook`, to send the final report. See [What the agent sends when the process exits](exit#a-build-that-cannot-send-it).

The agent holds a copy for Go 1.26 and Go 1.27, and it edits a package only when its functions match the copy byte for byte. For a Go release line it holds no copy of, the build succeeds and the binary runs, and these two features are off. The `net/http` module reports `HOOK_UNMATCHED` with a reason such as `otherlode-go has read no net/http source for go1.28`, and the link prints a warning with a reason such as `otherlode-go has read no internal/runtime/exithook source for go1.28`. A patch release that changes a function the agent edits has the same effect, with a reason that names the function.

### Closure names

Go 1.26 and Go 1.27 name a closure inside a range-over-func loop differently. For a loop body that holds a closure, Go 1.26 names it `outer.func1` and numbers the closures after it in the same function. Go 1.27 names it `outer-range1.1` and numbers the others without it. The agent reports the name the compiler that builds your binary gives, so moving from Go 1.26 to Go 1.27 gives those closures, and the closures after them in the same function, new names. Their history starts again.

## What the build refuses

`otherlode-go` fails the build in these cases. [Troubleshooting](troubleshooting#the-build-fails) quotes each message and says what to do.

- **Another `-toolexec` flag.** `otherlode-go build` and `otherlode-go test` fail when the build flags or `GOFLAGS` hold a `-toolexec` flag. They read `GOFLAGS` as the go command does, so a quoted entry and a value set with `go env -w` both count.
- **Source another tool rewrote.** A file of a woven package whose first line is a `//line` directive naming a `.go` file. A first line that names another file is woven. A test file with such a line is skipped, as [Test runs](test-runs#test-files-the-agent-skips) says.
- **A development Go toolchain.**
- **A list of `.go` files in place of a package.** `otherlode-go build main.go` fails. Name the package by its import path or directory.
- **Include rules that cover the standard library.** The rules name only your own packages.

## otelc and Orchestrion

otelc and Orchestrion also work as the `-toolexec` tool of a build, and a build has one. Choose one tool for each binary.

`otherlode-go` stops the build when it can see the other tool: a `-toolexec` flag in the build flags or `GOFLAGS`, or a file the other tool rewrote. In other combinations the build succeeds and the binary carries the agent's counters only:

- `orchestrion go tool otherlode-go build` builds without Orchestrion's instrumentation, and prints no message.
- A `-toolexec` value that runs `otherlode-go` inside `otelc toolexec` or `orchestrion toolexec` builds without that tool's instrumentation, and prints no message.

The agent's counts are right in both. `otelc go tool otherlode-go build` fails with an error from otelc.

`otelc setup` writes `otelc.runtime.go`, and sometimes `otelc.runtime_test.go`, into your packages. The agent marks the code in them as generated, as [Generated files](methods-and-branches#generated-files) says. `orchestrion.tool.go` and `otel.instrumentation.go` carry the `tools` build tag, so they aren't part of your build and the agent reports nothing for them.

## Build modes

| Mode | What the agent does |
|---|---|
| `-race` | Counts. Each probe calls a function the race detector skips, so the counter hides no race in your code. |
| `-cover`, `-coverpkg` | Counts, and maps the rewritten code back to your source. A build that covers every package, such as `-coverpkg=all`, also rewrites `net/http` and the exit hook, so those two features are off, as [Standard library edits](#standard-library-edits) says. |
| `-pgo`, `default.pgo` | Counts. Endpoints count in a build with a profile, `go test` weaves a module that has one, and stack traces keep their lines. |
| `-trimpath` | Counts. Stack traces keep their lines. |
| `-buildmode=pie` | Counts routes. |
| `-tags`, `-mod`, `-modfile` | `otherlode-go build` and `otherlode-go test` pass them on when they list the packages of your binary. A build with plain `go build -toolexec` doesn't pass them, and fails at link when a tag adds a package inside your include rules. |
| `-overlay` | Builds. The agent leaves the call edges unmarked as recorded, with the reason `the build used -overlay`. See [Call graph](call-graph#marking-call-edges-as-recorded). |
| `go test` | Counts, as [Test runs](test-runs) describes. |

The agent's tests cover `-race`, `-cover`, `-coverpkg`, `-pgo`, `-trimpath`, `-buildmode=pie`, `-tags` and `go test`. They run on Linux on amd64. The agent has no check on the operating system or the architecture, and no other build mode is tested.

## Packages the agent cannot weave

- **cgo.** A package that uses cgo isn't woven. It works as it does without the agent, and the agent reports it as skipped with the reason `cgo package, not woven`. A run with a skipped package can't mark its call edges as recorded.
- **Assembly.** A package with assembly files is woven. A function with no Go body gets no counter and is reported as skipped, as [Methods and branches](methods-and-branches#what-gets-an-entry-counter) says.
- **Generated code.** Code in a generated file is woven and marked as generated. [Generated files](methods-and-branches#generated-files) says which files those are.

## Frameworks

The agent counts the routes of `net/http` and the five frameworks below, and the methods of grpc-go. For each, it edits the framework's source as it compiles, only when every function it edits matches a copy of the same function from a release it has read.

| Package | Releases it reads |
|---|---|
| `net/http` | Go 1.26 and Go 1.27 |
| `github.com/gin-gonic/gin` | [1.9.0 to 1.12.0](endpoints#gin) |
| `github.com/labstack/echo/v4` | [4.11.0 to 4.16.6](endpoints#echo-v4) |
| `github.com/labstack/echo/v5` | [5.0.0 to 5.5.0](endpoints#echo-v5) |
| `github.com/go-chi/chi/v5` and `github.com/go-chi/chi` | [chi v5 5.0.0 to 5.5.0, and chi 1.5.2 to 1.5.5](endpoints#chi) |
| `github.com/gorilla/mux` | [1.7.0 to 1.8.1](endpoints#gorillamux) |
| `google.golang.org/grpc` | [1.63.0 to 1.86.0](endpoints#grpc-go) |

A release that no copy matches, a patched or vendored copy with a changed function, a build that covers the framework, and a build that places the framework inside your include rules each leave that framework's module off with `HOOK_UNMATCHED`. The binary links and serves as it does without the agent, and the agent prints the reason once:

```text
otherlode: warning: endpoint module net-http disabled itself: net/http server.go, pattern.go and csrf.go are not among the files the compiler received
```

Otherlode lists the module as disabled and reads none of its routes as never called. [Endpoints](endpoints#when-the-agent-switches-a-module-off) lists every kind of switch-off and what to do about each.

## What the agent adds to your module

The module `go.otherlode.dev/go` imports only the Go standard library. Your `go.mod` gains that one module and, when you install the tool as a tool dependency, its `tool` line. The runtime adds no other module to your build.
