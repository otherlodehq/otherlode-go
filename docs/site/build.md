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
go get go.otherlode.dev/go@v0.1.3
go mod tidy
```

If the `go` line in your `go.mod` is lower than 1.26, `go get` raises it. The module imports only the Go standard library, so you gain no other dependency.

## Install the build tool

Add `otherlode-go` to your module as a tool:

```bash
go get -tool go.otherlode.dev/go/cmd/otherlode-go@v0.1.3
go tool otherlode-go version
```

```text
otherlode-go v0.1.3
```

If your module has a `vendor` directory, run `go mod vendor` now, so that it holds the runtime and the tool too.

The tool and the runtime have to be the same release, or the build fails. As a tool dependency they always are. If you can't add one, for example in a shared CI image, install the version that your `go.mod` requires, and run it as `otherlode-go`:

```bash
go install go.otherlode.dev/go/cmd/otherlode-go@v0.1.3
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

If the command imports the runtime, take that import out too. The build then warns that the command reports nothing.

If the command you leave out shares packages with one that you count, its calls to them are never reported. A function that only that command calls then reads as never hit. Build every command that runs the shared code with the agent, or check for other callers before you delete such a function.

### Build for another platform

`go tool` builds `otherlode-go` for the platform in `GOOS` and `GOARCH`, so with those set to another platform it can't run here, and fails with `exec format error`. Build the tool for this machine first, without them, then run it with them set:

```bash
go build -o otherlode-go go.otherlode.dev/go/cmd/otherlode-go
GOOS=linux GOARCH=arm64 OTHERLODE_INCLUDE_PACKAGES=example.com/shop ./otherlode-go build -o shop .
```

In a Dockerfile that builds for several platforms, do the same: set `GOOS` and `GOARCH` on the second command only.

### Build a container image

Build in one stage and copy the binary into the next. The agent sends over `https`, so the final image needs CA certificates. `scratch` has none, so copy them too:

```dockerfile
FROM golang:1.26 AS build
WORKDIR /src
COPY . .
RUN CGO_ENABLED=0 OTHERLODE_INCLUDE_PACKAGES=example.com/shop \
    go tool otherlode-go build -o /shop .

FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build /shop /shop
ENTRYPOINT ["/shop"]
```

Pass the settings below when you run the container, and keep the token out of the image.

## Point the agent at Otherlode or a collector

The binary reads the rest of its settings when it starts, so one build serves every environment. Read the key from the keyboard, which keeps it out of your shell's history. Paste it and press Enter:

```bash
read -rs OTHERLODE_AUTH_TOKEN && export OTHERLODE_AUTH_TOKEN
```

Then start the binary:

```bash
OTHERLODE_SERVICE_NAME=shop \
OTHERLODE_ENVIRONMENT=staging \
OTHERLODE_EXPORT_URL=https://ingest.otherlode.dev \
./shop
```

- `OTHERLODE_SERVICE_NAME` is the name that Otherlode shows. Each new name, a misspelled one included, takes one of the services that [your plan tracks](/docs/server/scope#your-plan-tracks-a-fixed-number-of-services). If you leave it out, the agent uses [another source](configuration#service-identity), in the end the last part of your main package's import path.
- `OTHERLODE_ENVIRONMENT` names where the binary runs, such as `staging` or `prod`, so that you can read each one on its own. Set the same name on every instance there. A service can have [up to 10](/docs/server/scope#a-service-watches-at-most-10-environments).
- `OTHERLODE_EXPORT_URL` is where the agent sends to. To send through a [collector](/docs/collector/add), give its base URL, such as `http://collector:4319`. The collector has to be release 0.1.2 or later.
- `OTHERLODE_AUTH_TOKEN` is your [ingest key](/docs/server/connect#create-an-ingest-key), or the token that your collector checks.

To have Otherlode group the functions that only unused code calls, set `OTHERLODE_CALL_EDGES_RECORDED=true` as well. [Call edges](call-graph#marking-call-edges-as-recorded) says what the build needs for that. Without it, each such function is listed on its own. Set it from the first start, since runs without it hold the grouping back until they expire.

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

## Upgrade the agent

The agent is part of your binary, so an upgrade needs a build and a deploy. Your service keeps its name and its history in Otherlode.

1. Read what changed in [the changelog](https://github.com/otherlodehq/otherlode-go/blob/master/CHANGELOG.md).
2. If you run a collector, [upgrade it first](/docs/collector/deploy#upgrade-the-collector). One that is older than the agent can drop fields, and Otherlode then makes no claim from that agent's run.
3. Move your module to the new release. The runtime, the build tool and the [testkit](testkit) are one module, so this moves them together:

   ```bash
   go get go.otherlode.dev/go@latest
   go mod tidy
   go tool otherlode-go version
   ```

4. If your module has a `vendor` directory, run `go mod vendor`. If you installed `otherlode-go` with `go install`, install the same release again.
5. [Build](#build) and deploy as before.

To go back to the old release, name it in place of `latest`, build and deploy.

## Turn the agent off

Start the app with `OTHERLODE_ENABLED=false`. The agent then counts, sends and prints nothing, and you don't have to rebuild.

To take the agent out:

1. Remove the import from your `main` package, and from any test file that [reports test runs](test-runs#make-a-test-binary-report) or uses the [testkit](testkit).
2. Remove the tool and the module from `go.mod`:

   ```bash
   go get -tool go.otherlode.dev/go/cmd/otherlode-go@none
   go mod tidy
   ```

3. If your module has a `vendor` directory, run `go mod vendor`.
4. Build with `go build`.
