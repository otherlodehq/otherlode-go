---
title: Compatibility
description: The Go releases, build flags, packages and frameworks that the Go agent works with, what its build tool refuses, and what goes uncounted on a release it doesn't know.
order: 110
---

## Go releases

The agent supports Go 1.26 and Go 1.27. The build refuses a development toolchain.

Build `otherlode-go` with the same Go release as your app, or a newer one. If you run it as a [tool dependency](build#install-the-build-tool), the go command takes care of that.

### Standard library edits

Two features need changes to Go's own source as it is compiled: counting [`net/http`](endpoints#nethttp) routes, and sending the [final report](exit) from `internal/runtime/exithook`. The agent makes them only when that source is exactly what it expects. On a newer Go release, or a patch release that changed the functions involved, your app still builds and runs, and functions and branches still count, but these two features are off:

- The `net-http` endpoint module [switches itself off](endpoints#when-the-agent-switches-a-module-off).
- The build [warns](exit#a-build-that-cannot-send-it) that the binary sends no final report.

A release of `otherlode-go` that supports your Go release brings them back.

### Closure names

Go 1.27 names closures inside a range-over-func loop differently from Go 1.26. What was `outer.func1` becomes `outer-range1.1`, and the closures after it in the same function are renumbered. Otherlode follows a function by name, so when you move to Go 1.27 those closures start again with no history.

## What the build refuses

[Troubleshooting](troubleshooting#the-build-fails) has the message for each of these:

- Another `-toolexec` flag, in the build flags or in `GOFLAGS`, including one set with `go env -w`.
- Source that another tool rewrote, which the agent recognises by a first line that is a `//line` directive naming a `.go` file. In a test file, [only the file or its test package is skipped](test-runs#test-files-the-agent-skips).
- A development Go toolchain.
- A list of `.go` files in place of a package, such as `otherlode-go build main.go`.
- Include rules that cover a package of the standard library.

## otelc and Orchestrion

Both of these also work through `-toolexec`, and a Go build has only one, so choose one tool for each binary. Usually `otherlode-go` stops the build when it sees the other tool. Two combinations build without a message, and the binary then has the agent's counters and none of the other tool's instrumentation:

- `orchestrion go tool otherlode-go build`.
- A `-toolexec` value that runs `otherlode-go` inside `otelc toolexec` or `orchestrion toolexec`.

`otelc go tool otherlode-go build` fails with an error from otelc.

The files that these tools leave in your source do no harm. The agent treats `otelc.runtime.go` and `otelc.runtime_test.go` as [generated](methods-and-branches#generated-files). `orchestrion.tool.go` and `otel.instrumentation.go` have the `tools` build tag, so they aren't in your build.

## Build modes

| Flag | What to expect |
|---|---|
| `-race` | Works. The counters are hidden from the race detector, and they don't hide races in your own code. |
| `-cover`, `-coverpkg` | Works. A build that covers every package, as `-coverpkg=all` does, also rewrites Go's own source, so the two features under [Standard library edits](#standard-library-edits) are off. Endpoints of the web frameworks that it covers aren't counted either. |
| `-pgo`, `-trimpath`, `-buildmode=pie` | Works. |
| `-tags`, `-mod`, `-modfile` | Works with `otherlode-go build` and `otherlode-go test`. With plain `go build -toolexec`, the link fails if a tag adds a package inside your include rules. |
| `-overlay` | Works, but you can't [mark call edges as recorded](call-graph#marking-call-edges-as-recorded). |

The agent is tested with these flags on Linux on amd64. It doesn't refuse other platforms or other build modes, but they are untested.

## Packages the agent cannot weave

- **A package that uses cgo** is skipped, with the reason `cgo package, not woven`. It works as usual, and Otherlode lists it as skipped. While a run has a skipped package, you can't mark its call edges as recorded.
- **A package with assembly files** is counted, apart from the functions with [no Go body](methods-and-branches#what-gets-an-entry-counter).

## Frameworks

The agent counts endpoints for `net/http`, gin, echo, chi, gorilla/mux and grpc-go. [Endpoints](endpoints#supported-frameworks) lists the releases. On any other release your app builds and runs as usual, but the framework's endpoints [aren't counted](endpoints#when-the-agent-switches-a-module-off). A copy that you patched or vendored with changes is treated the same way.
