---
title: Troubleshooting
description: The messages that the Go agent and its build tool print, what to do about each, and what to check when no data arrives or some code is missing.
order: 150
---

The agent prints to standard error, and only when something needs your attention. The start of the line tells you how serious it is:

| Line starts with | Meaning |
|---|---|
| `otherlode-go:` | The build failed |
| `otherlode-go: warning:` | The build worked, but the binary will do less than you may expect |
| `otherlode: error:` | [The agent is off](#the-agent-is-off-at-start-up) in this process. Your app runs as usual, and Otherlode doesn't show the instance |
| `otherlode: warning:` | The agent is on, but couldn't do something |

If you see nothing at all and no data arrives, go to [The agent prints nothing and no data arrives](#the-agent-prints-nothing-and-no-data-arrives).

## The build fails

**No include rules.** Set `OTHERLODE_INCLUDE_PACKAGES` to the import paths whose code you want counted.

```text
otherlode-go: OTHERLODE_INCLUDE_PACKAGES is not set; set it to the comma-separated import paths whose code should be counted, such as OTHERLODE_INCLUDE_PACKAGES=example.com/app
```

**The runtime isn't imported.** Add the import to a file in the `main` package that the message names. Each command that you build needs it. To build one without the agent, [exclude its package](build#build-more-than-one-command).

```text
otherlode-go: main package example.com/app must import the runtime: add import _ "go.otherlode.dev/go/otherlode" to one of its files
```

**The tool and the runtime are different releases.** Run the tool as a [tool dependency](build#install-the-build-tool), or install the version that your `go.mod` requires.

```text
otherlode-go: otherlode-go is v0.1.2 but example.com/shop requires go.otherlode.dev/go v0.1.3; run the tool as a tool dependency of the application (go tool otherlode-go), or align the two versions
```

**The tool was built for another platform.** `GOOS` or `GOARCH` is set, so `go tool` built `otherlode-go` for that platform and can't run it here. [Build the tool first](build#build-for-another-platform), without them.

```text
go tool otherlode-go: fork/exec /home/me/.cache/go-build/.../otherlode-go: exec format error
```

**An include rule covers the standard library.** Name only your own packages.

```text
otherlode-go: the include rules (net/http) match the standard library package net/http/httptrace, which is never woven; name only your own packages
```

**Another `-toolexec` tool is in the build.** A build can have only one. Remove the flag that the message names. If the message says that `go env -w` set it, run `go env -u GOFLAGS`, or set `GOFLAGS` again without it.

```text
otherlode-go: otherlode-go runs the build as its -toolexec tool and cannot run beside another one, such as otelc or Orchestrion; remove -toolexec=otelc toolexec from GOFLAGS
otherlode-go: otherlode-go must be the only -toolexec tool, but it was asked to run <tool>; it cannot run beside another one, such as otelc or Orchestrion
```

**`GOFLAGS` can't be read.** A quote in it isn't closed. Fix the value in the environment or with `go env -w`.

```text
otherlode-go: GOFLAGS cannot be read: unterminated ' string
```

**`go env` fails.** `otherlode-go` runs it to read `GOFLAGS`, in the current directory or the one that `-C` names. The message ends with what the go command printed, so fix that first.

```text
otherlode-go: go env failed, so GOFLAGS cannot be read: go: downloading go1.99.0 (linux/amd64)
go: download go1.99.0 for linux/amd64: toolchain not available
```

**Another tool rewrote a source file.** The first line of the file is a `//line` directive that names a `.go` file. Build without the tool that wrote it.

```text
otherlode-go: ./lined.go starts with a //line directive, so another tool may have rewritten it; otherlode-go weaves only source that no other tool rewrote, so it cannot run beside otelc or Orchestrion
```

**The toolchain is a development version of Go.** Build with a Go release.

```text
otherlode-go: <version> is a development Go toolchain, which otherlode-go does not support; use a Go release
```

**The tool is older than the compiler.** Build `otherlode-go` with the Go release that builds your app, or a newer one.

```text
otherlode-go: otherlode-go was built with go1.26.12, which cannot read packages compiled by go1.27; build otherlode-go with go1.27 or newer (cannot decode "fmt", export data version 5 is greater than maximum supported version 2)
```

**You named `.go` files.** Name the package, by its import path or directory.

```text
otherlode-go: otherlode-go builds packages, not lists of .go files; name the main package by its import path or directory
```

**The binary has a package that the tool didn't expect.** This happens with plain `go build -toolexec` when a build tag adds a package inside your include rules, or when an `-overlay` adds a file. Build with `otherlode-go build` or `otherlode-go test`, and without that overlay.

```text
otherlode-go: the link holds example.com/tagged/extra, inside the include rules, but otherlode-go did not list it when it compiled main, so it would not report; build with otherlode-go build or test, which pass -tags, -mod and -modfile to that listing, and with no -overlay that adds a file, since the listing does not read it
```

**`go list` fails**, for example because a module is missing. The message ends with Go's own error.

```text
otherlode-go: listing the packages of <main package>: <error>
```

**Something else.** Report these to Otherlode with the full text:

```text
otherlode-go: reading <package> failed: <error>
otherlode-go: the main package in <archive> holds no otherlode table
otherlode-go: the otherlode table in <archive> is damaged
```

### Warnings the build prints

**An include path matches no package.** Correct `OTHERLODE_INCLUDE_PACKAGES` and rebuild, or that code isn't counted. A path is an import path with no pattern: it covers the packages below it without `/...`, and a comma separates two paths.

```text
otherlode-go: warning: OTHERLODE_INCLUDE_PACKAGES names 'example.com/shpo', which matches no package in this build, so it counts nothing
otherlode-go: warning: OTHERLODE_INCLUDE_PACKAGES names 'example.com/shop/...', which matches no package in this build, so it counts nothing; leave out the dots, since a path covers every package below it
```

**An excluded command won't report.** You left its package out and it doesn't import the runtime, so this needs no change unless you want the command counted.

```text
otherlode-go: warning: example.com/shop/cmd/reindex is excluded and does not import go.otherlode.dev/go/otherlode, so it reports nothing
```

**A test binary won't report.** Import the runtime in one of the package's test files. See [Make a test binary report](test-runs#make-a-test-binary-report).

```text
otherlode-go: warning: example.com/noimp.test links packages inside the include rules but does not import go.otherlode.dev/go/otherlode, so it reports nothing
```

**The binary won't send a final report.** See [A build that cannot send it](exit#a-build-that-cannot-send-it).

```text
otherlode-go: warning: example.com/app/slow sends no final report when it exits, so it loses the counts made since its last flush: internal/runtime/exithook hooks.go is not among the files the compiler received
```

**The static baseline doesn't exist for Go.** Unset the variable. See [Classes that never load](methods-and-branches#classes-that-never-load).

```text
otherlode-go: warning: OTHERLODE_STATIC_BASELINE_ENABLED is 'true', but this release of otherlode-go has no static baseline, so the build links none
```

## The agent is off at start-up

Each of these lines starts with `otherlode: error:` and says `so the agent is off`.

| Message | What to do |
|---|---|
| `this binary was not built with otherlode-go, so nothing is counted` | Build with `otherlode-go build` in place of `go build`. |
| `no package in this binary is inside the include rules it was built with (example.com/nothing)` | Fix `OTHERLODE_INCLUDE_PACKAGES` and rebuild. |
| `this binary was built by an otherlode-go whose table format is <n>, not <m>` | Rebuild with the tool and the module at one version. |
| `OTHERLODE_EXPORT_URL must be an absolute http or https URL` | Set a URL such as `https://ingest.otherlode.dev`. Look for quotes in the value: `docker run --env-file` keeps the ones in the file. |
| `OTHERLODE_EXPORT_URL must not hold an @ after the scheme, as a user name or password does; set the token with OTHERLODE_AUTH_TOKEN, and write an @ in a path as %40` | Move the credential to `OTHERLODE_AUTH_TOKEN`. |
| `OTHERLODE_EXPORT_URL's host 'my_host' has an underscore, which a URL host name cannot contain; use a host name or alias without one, or an IP address` | Use another name for the host. |
| `OTHERLODE_EXPORT_URL must not have a query string`, `OTHERLODE_EXPORT_URL must not have a fragment` | Remove it. |
| `OTHERLODE_EXPORT_URL must use https for an otherlode.dev host while OTHERLODE_AUTH_TOKEN is set, since the token is an ingest key` | Use `https://`. |
| `OTHERLODE_AUTH_TOKEN holds a character outside visible ASCII (! to ~); set a token of visible ASCII characters only` | Look for a space, a line break or an invisible character that you copied along with the token. |
| `starting failed, so the agent is off: <reason>` | Report it to Otherlode with the reason. |

## A warning at start-up

| Message | What to do |
|---|---|
| `OTHERLODE_ENABLED must be true or false, not 'maybe', so it stays true` | Use `true` or `false`. `OTHERLODE_FINAL_REPORT_ENABLED`, `OTHERLODE_TEST_RUN` and `OTHERLODE_CALL_EDGES_RECORDED` have the same message. |
| `OTHERLODE_FLUSH_INTERVAL_SECONDS must be a whole number from 1 to 86400, so the interval stays 60` | Use a whole number of seconds. |
| `OTHERLODE_AUTH_TOKEN is set but OTHERLODE_EXPORT_URL is not, so the token goes to the default http://localhost:4319` | Set the URL. |
| `OTHERLODE_EXPORT_URL uses plain http, so the auth token is sent unencrypted` | Use `https`, unless the receiver is on your own network. |
| `OTHERLODE_INCLUDE_PACKAGES is 'x' here but 'y' when this binary was built; only the build's rules apply` | Rebuild to change the rules, or unset the variable where the binary runs. `OTHERLODE_EXCLUDE_PACKAGES` has the same message. |
| `ignoring '..' from OTHERLODE_SERVICE_NAME, since no URL path can name a service or namespace '..'` | Use another name. Until then the agent uses the [next source](configuration#service-identity). |
| `ignoring the value from OTHERLODE_SERVICE_VERSION, since it is longer than 1024 bytes in UTF-8` or `since it holds a NUL character` | Fix the value. The same message can name any of the text settings. |
| `ignoring all of OTEL_RESOURCE_ATTRIBUTES, since its entry 'bad' is not key=value; no service name, namespace, version or environment is read from it` | Write every entry as `key=value`. |
| `OTHERLODE_STATIC_BASELINE_ENABLED is 'true', but this release of otherlode-go has no static baseline, so it sends none` | Unset the variable. |
| `OTHERLODE_CALL_EDGES_RECORDED is true, but this run does not report its call edges as recorded: <reasons>` | Look up each reason under [Call edges](call-graph#the-run-isnt-marked). |

## Nothing reaches Otherlode or the collector

When a report can't be sent, the agent prints a warning, keeps counting and tries again at the next interval. You lose nothing [unless the process ends first](data-sent#when-the-receiver-is-down-or-refuses-a-payload). The line says whether the `manifest`, a `delta` or a `heartbeat` failed, and why.

**The connection failed.** Nothing is listening at the URL, or the host name doesn't resolve. Check `OTHERLODE_EXPORT_URL`, the network, and the proxy settings `HTTP_PROXY`, `HTTPS_PROXY` and `NO_PROXY`.

```text
otherlode: warning: manifest export failed, will retry next flush: sending to http://localhost:1/v1/otherlode/manifest failed: Post "http://localhost:1/v1/otherlode/manifest": dial tcp 127.0.0.1:1: connect: connection refused
```

**The certificate isn't trusted.** The line ends with `x509: certificate signed by unknown authority`. A `scratch` image has no CA certificates, so [copy them in](build#build-a-container-image). If a proxy signs connections with an authority of your own, name a PEM file that holds its certificate and the public ones you need in `SSL_CERT_FILE`. Go reads that variable on Linux, and on macOS and Windows you add the authority to the system's store.

```text
otherlode: warning: manifest export failed, will retry next flush: sending to https://ingest.otherlode.dev/v1/otherlode/manifest failed: Post "https://ingest.otherlode.dev/v1/otherlode/manifest": tls: failed to verify certificate: x509: certificate signed by unknown authority
```

**The receiver refused.** The line ends with the receiver's reason when it gives one:

| Reason | What to do |
|---|---|
| `401` with `unauthorized` | The token is missing or wrong, or has quotes around it. Set `OTHERLODE_AUTH_TOKEN` to an ingest key, or to the collector's token if you send through a collector. |
| `403` with `this route needs an ingest key` | The token is a read key. Create an [ingest key](/docs/server/api-keys). |
| `403` with `this route needs a read key` | The URL is the address of the read API. Set `OTHERLODE_EXPORT_URL` to `https://ingest.otherlode.dev`, with no path. |
| `403` with `redaction_required` | Your organisation accepts only redacted reports. Send through a [collector that redacts](/docs/server/require-redaction). |
| `401` or `403` with no reason | If you send through a collector, Otherlode refused the collector and your token is right. Look for `sink refused` in the [collector's log](/docs/collector/troubleshooting). If that isn't there, a proxy in between answered. |

With `3xx`, the URL redirects, which the agent doesn't follow. With `408`, `429` or `5xx`, the agent has already tried up to five times.

```text
otherlode: warning: manifest export failed, will retry next flush: unexpected status 401 from https://ingest.otherlode.dev/v1/otherlode/manifest: unauthorized
```

**Something else answered.** It isn't Otherlode or a collector, since those answer `202`. Check the URL.

```text
otherlode: warning: delta export failed, will retry next flush: https://collector.example.com/v1/otherlode/deltas answered 200, not 202, so the payload counts as not stored
```

### Otherlode stores a report but does not track it

```text
otherlode: warning: Otherlode stores this service's payloads but does not track the service, because your plan tracks no more services. See https://otherlode.dev/docs/server/scope#your-plan-tracks-a-fixed-number-of-services
otherlode: warning: Otherlode stores this environment's payloads but does not track the environment, because the service already has as many environments as Otherlode tracks. See https://otherlode.dev/docs/server/scope#a-service-watches-at-most-10-environments
```

The data arrives, but no finding uses it. [Scope and environments](/docs/server/scope) says how to free a place. The agent prints each line at most once an hour. If you send through a collector, the collector logs them instead.

`otherlode: warning: notice from the receiver: <name>` is a message meant for a newer agent.

### The agent prints nothing and no data arrives

Check these in order:

1. **Have you waited long enough?** The first report can take a whole interval, 60 seconds by default. Set `OTHERLODE_FLUSH_INTERVAL_SECONDS=5` to find out.
2. **Is `OTHERLODE_ENABLED` set to `false`?** The agent is then off and says nothing.
3. **Was the binary built with `otherlode-go`?** If it wasn't but it imports the runtime, it prints an error. If it doesn't import the runtime either, it prints nothing.
4. **Does the process end early or by a signal?** A process that is killed before its first report shows nothing. See [Exits that send no report](exit#exits-that-send-no-report).
5. **Is it a test binary?** It doesn't warn when `OTHERLODE_EXPORT_URL` [isn't set](test-runs#output). It sends nothing when go uses a cached result, which `-count=1` prevents, or when the test uses the [testkit](testkit).

To see what the agent sends, point it at a [local server](build#confirm-it-is-running) that answers `202`.

## Some code is missing

**Endpoints are missing.** If an endpoint module switched itself off, the agent printed the reason once:

```text
otherlode: warning: endpoint module net-http disabled itself: GODEBUG httpmuxgo121=1 makes net/http match routes by its Go 1.21 rules, which have no pattern to count
```

[When the agent switches a module off](endpoints#when-the-agent-switches-a-module-off) says what to do. Without such a line, check that the agent [supports your framework](endpoints#supported-frameworks). The routes of a chi or gorilla/mux router appear only [after its first request](endpoints#when-a-route-is-declared).

**A class is listed as skipped.** Its reason says why: a [cgo package](compatibility#packages-the-agent-cannot-weave), a function with [no Go body](methods-and-branches#what-gets-an-entry-counter), a [test file](test-runs#test-files-the-agent-skips) that the agent can't count, or a class that is too large.

**A class is too large.** The first line means that only its call edges are missing. The second means that none of its functions are reported, and Otherlode shows the reason `too large to report: its manifest entries exceed the ingest limits`. Split the type or file, or exclude its package.

```text
otherlode: warning: example.com/shop/internal/store.Store is reported without its call edges: with them its manifest entries exceed the ingest limits on encoded bytes or elements
otherlode: warning: example.com/shop/internal/store.Store is reported as skipped: its manifest entries alone exceed the ingest limits on encoded bytes or elements, so its functions are not reported
```

**Dependencies are missing.** The agent warns when [the list is incomplete](dependencies#when-the-list-is-incomplete), or can't be sent:

```text
otherlode: warning: the dependency listing is not sent because the binary carries no build info
otherlode: warning: the dependency listing is incomplete: 12 entries are left out because the listing exceeds the ingest limits on encoded bytes or elements
```

**The last counts before a deploy are missing.** The process was killed before it could send them. See [Get a report on SIGTERM](exit#get-a-report-on-sigterm).

**Spans from otelc or Orchestrion are missing.** A binary built with `otherlode-go` can't have [their instrumentation](compatibility#otelc-and-orchestrion) as well.

**A test fails under `otherlode-go test` but passes under `go test`.** It probably leaks a goroutine, which gets more time to run while the agent [sends its final report](exit#how-long-the-exit-waits).

## Lines that point to a bug in the agent

Report these to Otherlode with the full line:

- `otherlode: warning: flush failed outside its own send guards, will retry next flush: <message>`
- `otherlode: warning: N call edges name a function the manifests do not declare, so they are not reported`
- `otherlode: error: starting failed, so the agent is off: <reason>`
- An endpoint module that switches itself off with `ADVICE_FAILED`, unless it is one of the [gorilla/mux cases](endpoints#gorillamux).
