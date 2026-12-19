---
title: Build your app with the agent
description: Add the Go agent's runtime and build tool to your module, build with otherlode-go, point the binary at Otherlode or a collector, turn it off, and confirm it reports.
order: 10
---

The Go agent has two parts, and both come from one module, `go.otherlode.dev/go`. The build tool, `otherlode-go`, adds counters to your code while it builds your app. The runtime, a package your app imports, reads the counters and sends them. You need Go 1.26 or later.

Both parts must be the same release. This page uses `v0.1.0` throughout.

## Add the runtime to your app

Add a file to your `main` package that imports the runtime. Any file name works:

```go
package main

import _ "go.otherlode.dev/go/otherlode"
```

Then require the module:

```bash
go get go.otherlode.dev/go@v0.1.0
go mod tidy
```

The module needs Go 1.26, so `go get` raises the `go` line in your `go.mod` to `go 1.26` when it is lower.

The runtime imports only the Go standard library. A test binary needs the import too. [Test runs](test-runs#make-a-test-binary-report) says where.

## Install the build tool

Add `otherlode-go` to your module as a tool dependency, so the tool and the runtime always have the same version:

```bash
go get -tool go.otherlode.dev/go/cmd/otherlode-go@v0.1.0
```

`go.mod` gains a `tool go.otherlode.dev/go/cmd/otherlode-go` line. Run the tool with `go tool otherlode-go`. To check the version, run:

```bash
go tool otherlode-go version
```

```text
otherlode-go v0.1.0
```

A tool built from a source checkout prints `otherlode-go a development build`.

In a CI image where you can't add a tool dependency, install the tool with `go install`. The version you install must be the version `go.mod` requires:

```bash
go install go.otherlode.dev/go/cmd/otherlode-go@v0.1.0
```

A build fails when the two versions differ:

```text
otherlode-go: otherlode-go is v0.1.1 but example.com/shop requires go.otherlode.dev/go v0.1.0; run the tool as a tool dependency of the application (go tool otherlode-go), or align the two versions
```

## Build

Set `OTHERLODE_INCLUDE_PACKAGES` to the import paths whose code you want counted, then build with `otherlode-go` in place of `go`:

```bash
OTHERLODE_INCLUDE_PACKAGES=example.com/shop go tool otherlode-go build -o shop .
```

`otherlode-go build` takes the same flags and package arguments as `go build`. It runs `go build` with itself as the `-toolexec` tool, and a build has one `-toolexec` tool, so a binary built with `otherlode-go` carries no instrumentation from `otelc` or Orchestrion. [Compatibility](compatibility#otelc-and-orchestrion) says what happens when you combine them. [Test runs](test-runs) covers `go tool otherlode-go test`.

### Choose what to count

`OTHERLODE_INCLUDE_PACKAGES` is a comma-separated list of import paths. A path covers the package and every package below it, so `example.com/shop` covers `example.com/shop/orders` but not `example.com/shopping`. Name your own packages. A path that covers a package of the Go standard library fails the build:

```text
otherlode-go: the include rules (net/http) match the standard library package net/http/httptrace, which is never woven; name only your own packages
```

`OTHERLODE_EXCLUDE_PACKAGES` takes the same kind of list and removes paths from what the include rules cover. [Configuration](configuration#build-time-settings) lists both.

The binary keeps the rules it was built with. A different value in the environment when the binary runs changes nothing, and the agent prints a warning that says so.

A change to either setting rebuilds every package, so the first build after it takes longer.

### Build errors

With no include rule, the build fails:

```text
otherlode-go: OTHERLODE_INCLUDE_PACKAGES is not set; set it to the comma-separated import paths whose code should be counted, such as OTHERLODE_INCLUDE_PACKAGES=example.com/shop
```

With no import of the runtime in `main`, the build fails and names your package:

```text
otherlode-go: main package example.com/shop must import the runtime: add import _ "go.otherlode.dev/go/otherlode" to one of its files
```

A binary that you build with plain `go build` has no counters. It runs as your app does without the agent, and prints one line at start-up:

```text
otherlode: error: this binary was not built with otherlode-go, so nothing is counted and the agent is off
```

A binary built with include rules that match none of its packages prints a similar line and runs without the agent:

```text
otherlode: error: no package in this binary is inside the include rules it was built with (example.com/nothing), so the agent is off
```

## Point the agent at Otherlode or a collector

The binary reads where to send at start-up, so one build serves every environment. Set `OTHERLODE_EXPORT_URL` to `https://ingest.otherlode.dev` to send straight to Otherlode, or to your collector's base URL. [Add a collector](/docs/collector/add) says when you need one. Set `OTHERLODE_AUTH_TOKEN` to your ingest key, or to the token your collector checks. Set `OTHERLODE_SERVICE_NAME` to the name Otherlode shows for the service:

```bash
OTHERLODE_SERVICE_NAME=shop \
OTHERLODE_EXPORT_URL=https://ingest.otherlode.dev \
OTHERLODE_AUTH_TOKEN=<ingest key> \
./shop
```

With no service name set, the agent uses the last element of your main package's import path, which is `shop` for `example.com/shop`. [Service identity](configuration#service-identity) lists every source and its order.

`OTHERLODE_EXPORT_URL` defaults to `http://localhost:4319`. The agent appends `/v1/otherlode/manifest` and `/v1/otherlode/deltas` to the URL and keeps a path you write. A collector must be release {{collectorVersionGap}} or later to accept a Go agent's payloads. The agent sends the token as `Authorization: Bearer <token>`, and it refuses a plain `http` URL for an `otherlode.dev` host while a token is set.

[Configuration](configuration#run-time-settings) has the accepted values and what the agent does with a value it can't use.

## Turn the agent off

Set `OTHERLODE_ENABLED=false` in the environment. The binary then counts nothing, sends nothing and prints nothing about the agent, and your app runs as it does without the agent. You don't rebuild.

To ship without the agent at all, remove the blank import and build with `go build`.

## Confirm it is running

A running agent prints nothing at start-up. It prints a line only for a setting it can't use, an agent that is off, or a send that fails. Each line starts with `otherlode:`.

1. Start your app with `OTHERLODE_FLUSH_INTERVAL_SECONDS=5`. The agent sends its first batch at a random moment within one interval, which is up to 60 seconds with the default.
2. Look at what the receiver gets. For each run the agent posts the manifest once to `/v1/otherlode/manifest`, then counts to `/v1/otherlode/deltas` on each flush:

```text
POST /v1/otherlode/manifest 592 bytes
POST /v1/otherlode/deltas 117 bytes
POST /v1/otherlode/deltas 102 bytes
```

The receiver must answer `202`. The agent counts any other status as not stored.

When a send fails, the agent keeps counting and retries at the next flush. It prints one line per failed send:

```text
otherlode: warning: manifest export failed, will retry next flush: unexpected status 401 from https://ingest.otherlode.dev/v1/otherlode/manifest
```

A `401` or `403` means the token is missing or wrong. When the process ends, the agent sends a final report, as [What the agent sends when the process exits](exit) describes. A SIGTERM that your app doesn't handle ends the process with no report.

## Next steps

- [Configuration](configuration) lists every setting.
- [Methods and branches](methods-and-branches) says what the agent counts in your code.
- [Endpoints](endpoints) covers the routes it counts in `net/http` and the frameworks it reads.
- [Test runs](test-runs) covers `otherlode-go test`.
- [Compatibility](compatibility) lists the Go releases and build modes the agent supports.
- [Data sent](data-sent) lists what leaves your process.
- [Troubleshooting](troubleshooting) covers an instance that doesn't appear.
