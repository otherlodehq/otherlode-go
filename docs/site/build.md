---
title: Build your app with the agent
description: Add the Go agent to your module, build with otherlode-go, point the binary at Otherlode or a collector, confirm it reports, and turn it off.
order: 10
---

Go has no way to attach an agent to a running program, so the Otherlode agent goes in when you build. Your app imports a small runtime package, and you build with `otherlode-go` in place of `go`, which adds counters to your code. You need Go 1.26 or later.

## Add the runtime to your app

Import the runtime in any file of your `main` package:

```go
package main

import _ "go.otherlode.dev/go/otherlode"
```

Then add the module:

```bash
go get go.otherlode.dev/go@v0.1.2
go mod tidy
```

If the `go` line in your `go.mod` is lower than 1.26, `go get` raises it. The module imports only the Go standard library, so you gain no other dependency.

## Install the build tool

Add `otherlode-go` to your module as a tool:

```bash
go get -tool go.otherlode.dev/go/cmd/otherlode-go@v0.1.2
go tool otherlode-go version
```

```text
otherlode-go v0.1.2
```

The tool and the runtime have to be the same release, or the build fails. As a tool dependency they always are. If you can't add one, for example in a shared CI image, install the version that your `go.mod` requires, and run it as `otherlode-go`:

```bash
go install go.otherlode.dev/go/cmd/otherlode-go@v0.1.2
```

## Build

Name the packages you want counted, and build:

```bash
OTHERLODE_INCLUDE_PACKAGES=example.com/shop go tool otherlode-go build -o shop .
```

`OTHERLODE_INCLUDE_PACKAGES` is a comma-separated list of import paths, and each covers the packages below it. Leave out `/...`. The build [warns](troubleshooting#warnings-the-build-prints) about a path that matches no package. Name your own code, usually your module path. [Configuration](configuration#build-time-settings) has the exact rules, and how to exclude a package.

Everything after `build` goes to `go build`, so your usual flags work. The exception is `-toolexec`, which `otherlode-go` uses itself. That also means you can't combine it with [otelc or Orchestrion](compatibility#otelc-and-orchestrion).

The first build takes longer, because every package is rebuilt. So does the next build after you change the include rules.

If the build fails, look up the message in [Troubleshooting](troubleshooting#the-build-fails).

### Build more than one command

Each command that `otherlode-go build` builds needs the import, so `build ./...` fails for one without it. Every command also reports as a service of its own.

To build a command without the agent, leave its package out:

```bash
OTHERLODE_INCLUDE_PACKAGES=example.com/shop OTHERLODE_EXCLUDE_PACKAGES=example.com/shop/cmd/reindex \
go tool otherlode-go build -o bin/ ./...
```

The build then warns that the command reports nothing.

### Build for another platform

`go tool` builds `otherlode-go` for the platform in `GOOS` and `GOARCH`, so with those set to another platform it can't run here, and fails with `exec format error`. Build the tool for this machine first, without them, then run it with them set:

```bash
go build -o otherlode-go go.otherlode.dev/go/cmd/otherlode-go
GOOS=linux GOARCH=arm64 OTHERLODE_INCLUDE_PACKAGES=example.com/shop ./otherlode-go build -o shop .
```

In a Dockerfile that builds for several platforms, do the same: set `GOOS` and `GOARCH` on the second command only.

## Point the agent at Otherlode or a collector

The binary reads the rest of its settings when it starts, so one build serves every environment:

```bash
OTHERLODE_SERVICE_NAME=shop \
OTHERLODE_EXPORT_URL=https://ingest.otherlode.dev \
OTHERLODE_AUTH_TOKEN=<ingest key> \
./shop
```

- `OTHERLODE_SERVICE_NAME` is the name that Otherlode shows. If you leave it out, the agent uses [another source](configuration#service-identity), in the end the last part of your main package's import path.
- `OTHERLODE_EXPORT_URL` is where the agent sends to. To send through a [collector](/docs/collector/add), give its base URL, such as `http://collector:4319`. The collector has to be release 0.1.2 or later.
- `OTHERLODE_AUTH_TOKEN` is your ingest key, or the token that your collector checks.

## Confirm it is running

A working agent prints nothing, so check what arrives. Start the app with `OTHERLODE_FLUSH_INTERVAL_SECONDS=5`, and the service should appear in Otherlode within a few seconds. With the default interval the first report can take up to 60 seconds.

If you'd rather see the requests, point the agent at a local server that answers every `POST` with `202`. It gets one manifest, which describes your code, and then the counts at each interval:

```text
POST /v1/otherlode/manifest 592 bytes
POST /v1/otherlode/deltas 117 bytes
POST /v1/otherlode/deltas 102 bytes
```

If something is wrong, the agent prints a line to standard error that starts with `otherlode:`. An `error` line means that the agent is off, and a `warning` means that it is on and something needs your attention. [Troubleshooting](troubleshooting) lists them all.

Before you deploy, check how your service stops. An app that doesn't handle SIGTERM loses the counts since its last report on every deploy. [Get a report on SIGTERM](exit#get-a-report-on-sigterm) shows what to add.

## Turn the agent off

Start the app with `OTHERLODE_ENABLED=false`. The agent then counts, sends and prints nothing, and you don't have to rebuild.

To take the agent out, remove the import and build with `go build`.
