---
title: Troubleshooting
description: The messages the Go agent and its build tool print, what each one means and what to do, and what to check when data doesn't arrive and no message says why.
order: 150
---

## Read the agent's output

The build tool prints lines that start with `otherlode-go:` and the runtime prints lines that start with `otherlode: warning:` or `otherlode: error:`, all to standard error. A running agent prints nothing at start-up.

- A `warning` line means the agent is on and something it was asked to do, or something it found, needs your attention.
- An `error` line means the agent is off for this process. Your app keeps running as it does without the agent, and Otherlode shows no instance for it.
- `OTHERLODE_ENABLED=false` turns the agent off and prints nothing.

## The build fails

A message that starts with `otherlode-go:` and ends the build has an exit status of 1. [Build your app with the agent](build#build-errors) shows the first three below.

**No include rules.** Set `OTHERLODE_INCLUDE_PACKAGES` to the import paths whose code you want counted.

```text
otherlode-go: OTHERLODE_INCLUDE_PACKAGES is not set; set it to the comma-separated import paths whose code should be counted, such as OTHERLODE_INCLUDE_PACKAGES=example.com/app
```

**The runtime is not imported.** Add the blank import to a file in your `main` package.

```text
otherlode-go: main package example.com/app must import the runtime: add import _ "go.otherlode.dev/go/otherlode" to one of its files
```

**The tool and the runtime are different releases.** The message names both versions. Align the version that `go.mod` requires with the tool's, and run the tool as a tool dependency.

```text
otherlode-go: otherlode-go is v0.1.1 but example.com/shop requires go.otherlode.dev/go v0.1.0; run the tool as a tool dependency of the application (go tool otherlode-go), or align the two versions
```

**An include rule covers the standard library.** Name only your own packages.

```text
otherlode-go: the include rules (net/http) match the standard library package net/http/httptrace, which is never woven; name only your own packages
```

**Another `-toolexec` flag is in the build.** A build has one `-toolexec` tool, and `otherlode-go` is it. Remove the flag the message names from the build flags or from `GOFLAGS`. When the message says `go env -w` set it, run `go env -u GOFLAGS`, or set it again without the flag.

```text
otherlode-go: otherlode-go runs the build as its -toolexec tool and cannot run beside another one, such as otelc or Orchestrion; remove -toolexec=otelc toolexec from GOFLAGS
```

**`GOFLAGS` can't be read.** A quote in `GOFLAGS` has no closing quote. Fix the value in the environment or with `go env -w`.

```text
otherlode-go: GOFLAGS cannot be read: unterminated ' string
```

When the go command asks `otherlode-go` to run a program that isn't one of the Go tools, it prints this instead:

```text
otherlode-go: otherlode-go must be the only -toolexec tool, but it was asked to run <tool>; it cannot run beside another one, such as otelc or Orchestrion
```

**Another tool rewrote a source file.** A file whose first line is a `//line` directive that names a `.go` file. Build without the tool that generated it.

```text
otherlode-go: ./lined.go starts with a //line directive, so another tool may have rewritten it; otherlode-go weaves only source that no other tool rewrote, so it cannot run beside otelc or Orchestrion
```

**A development Go toolchain.** Build with a Go release.

```text
otherlode-go: <version> is a development Go toolchain, which otherlode-go does not support; use a Go release
```

**The tool is older than the compiler.** Build `otherlode-go` with the Go release that builds your app or a newer one. The text in parentheses is Go's own.

```text
otherlode-go: otherlode-go was built with go1.26.12, which cannot read packages compiled by go1.27; build otherlode-go with go1.27 or newer (cannot decode "fmt", export data version 5 is greater than maximum supported version 2)
```

**A list of `.go` files.** Name the package by its import path or directory.

```text
otherlode-go: otherlode-go builds packages, not lists of .go files; name the main package by its import path or directory
```

**The link holds a package the tool didn't list.** This happens when you build with plain `go build -toolexec` and a build tag adds a package inside your include rules. Build with `otherlode-go build` or `otherlode-go test`, which pass `-tags`, `-mod` and `-modfile` on, and without an `-overlay` that adds a file.

```text
otherlode-go: the link holds example.com/tagged/extra, inside the include rules, but otherlode-go did not list it when it compiled main, so it would not report; build with otherlode-go build or test, which pass -tags, -mod and -modfile to that listing, and with no -overlay that adds a file, since the listing does not read it
```

Three more messages come from a build the tool couldn't read. Each ends in Go's own error text:

- `otherlode-go: listing the packages of <main package>: <error>` means `go list` failed, for example because a module is missing.
- `otherlode-go: reading <package> failed: <error>` means the tool couldn't read a package. Report it to Otherlode with the text.
- `otherlode-go: the main package in <archive> holds no otherlode table` and `the otherlode table in <archive> is damaged` mean the link didn't get the table that the compile of `main` wrote. Report it to Otherlode with the text.

### Warnings the build prints

These don't fail the build.

```text
otherlode-go: warning: example.com/noimp.test links packages inside the include rules but does not import go.otherlode.dev/go/otherlode, so it reports nothing
```

A test binary needs the import. See [Make a test binary report](test-runs#make-a-test-binary-report).

```text
otherlode-go: warning: example.com/app/slow sends no final report when it exits, so it loses the counts made since its last flush: internal/runtime/exithook hooks.go is not among the files the compiler received
```

The build can't add the exit hook, as [A build that cannot send it](exit#a-build-that-cannot-send-it) describes.

```text
otherlode-go: warning: OTHERLODE_STATIC_BASELINE_ENABLED is 'true', but this release of otherlode-go has no static baseline, so the build links none
```

Unset the variable. See [Classes that never load](methods-and-branches#classes-that-never-load).

## The agent is off at start-up

Each `otherlode: error:` line ends in `so the agent is off`. The app runs, and Otherlode shows no instance.

| Message | What to do |
|---|---|
| `this binary was not built with otherlode-go, so nothing is counted and the agent is off` | Build with `otherlode-go build`, not `go build`. |
| `no package in this binary is inside the include rules it was built with (example.com/nothing), so the agent is off` | Rules that match none of the linked packages. Fix `OTHERLODE_INCLUDE_PACKAGES` and rebuild. |
| `this binary was built by an otherlode-go whose table format is <n>, not <m>, so the agent is off` | The binary and its runtime come from different releases. Rebuild with the tool and the module at one version. |
| `starting failed, so the agent is off: <reason>` | The agent hit an unexpected failure at start-up. Report it to Otherlode with the reason. |
| `OTHERLODE_EXPORT_URL must be an absolute http or https URL` | Set a URL such as `https://ingest.otherlode.dev`. |
| `OTHERLODE_EXPORT_URL must not hold an @ after the scheme, as a user name or password does; set the token with OTHERLODE_AUTH_TOKEN, and write an @ in a path as %40` | Move the credential to `OTHERLODE_AUTH_TOKEN`. |
| `OTHERLODE_EXPORT_URL's host 'my_host' has an underscore, which a URL host name cannot contain; use a host name or alias without one, or an IP address` | Use a host name without an underscore. |
| `OTHERLODE_EXPORT_URL must not have a query string` and `OTHERLODE_EXPORT_URL must not have a fragment` | Remove it. |
| `OTHERLODE_EXPORT_URL must use https for an otherlode.dev host while OTHERLODE_AUTH_TOKEN is set, since the token is an ingest key` | Use `https://`. |
| `OTHERLODE_AUTH_TOKEN holds a character outside visible ASCII (! to ~); set a token of visible ASCII characters only` | Remove spaces, line breaks and other characters from the token. |

[Configuration](configuration) has the accepted values of each setting.

## A warning at start-up

These leave the agent on. Each setting keeps its default or its earlier value.

| Message starts | What to do |
|---|---|
| `OTHERLODE_ENABLED must be true or false, not 'maybe', so it stays true` | The same form applies to `OTHERLODE_FINAL_REPORT_ENABLED`, `OTHERLODE_TEST_RUN` and `OTHERLODE_CALL_EDGES_RECORDED`. Use `true` or `false`. |
| `OTHERLODE_FLUSH_INTERVAL_SECONDS must be a whole number from 1 to 86400, so the interval stays 60` | Use a whole number of seconds. |
| `OTHERLODE_AUTH_TOKEN is set but OTHERLODE_EXPORT_URL is not, so the token goes to the default http://localhost:4319` | Set the URL. |
| `OTHERLODE_EXPORT_URL uses plain http, so the auth token is sent unencrypted` | Use `https` unless the receiver is on your own network. |
| `OTHERLODE_INCLUDE_PACKAGES is 'x' here but 'y' when this binary was built; only the build's rules apply` | The rules are fixed at build time. Rebuild to change them, or unset the variable at run time. The same form applies to `OTHERLODE_EXCLUDE_PACKAGES`. |
| `ignoring '..' from OTHERLODE_SERVICE_NAME, since no URL path can name a service or namespace '..'` | Use another name. The agent falls back to the next source. |
| `ignoring all of OTEL_RESOURCE_ATTRIBUTES, since its entry 'bad' is not key=value; no service name, namespace, version or environment is read from it` | Write each entry as `key=value`. |
| `OTHERLODE_STATIC_BASELINE_ENABLED is 'true', but this release of otherlode-go has no static baseline, so it sends none` | Unset the variable. |
| `OTHERLODE_CALL_EDGES_RECORDED is true, but this run does not report its call edges as recorded: <reasons>` | Each reason has a fix in [Call graph](call-graph#warnings). |

## Nothing reaches Otherlode or the collector

The agent prints one warning for each send that fails after its attempts, and goes on counting. The text after `failed:` says why.

```text
otherlode: warning: manifest export failed, will retry next flush: sending to http://localhost:1/v1/otherlode/manifest failed: Post "http://localhost:1/v1/otherlode/manifest": dial tcp 127.0.0.1:1: connect: connection refused
```

Nothing listens at the URL, or the host name doesn't resolve. Check `OTHERLODE_EXPORT_URL`, the network, and `HTTP_PROXY`, `HTTPS_PROXY` and `NO_PROXY`.

```text
otherlode: warning: manifest export failed, will retry next flush: unexpected status 401 from https://ingest.otherlode.dev/v1/otherlode/manifest
```

The receiver answered with a status other than `202`. A `401` or `403` means the token is missing or wrong. A `5xx`, `408` and `429` are retried up to five times before the warning.

```text
otherlode: warning: delta export failed, will retry next flush: https://collector.example.com/v1/otherlode/deltas answered 200, not 202, so the payload counts as not stored
```

Something answered with a `2xx` status other than `202`, so it isn't Otherlode's ingest or a collector. Check that the URL points at one. A `3xx` status is reported as an unexpected status, because the agent follows no redirect.

A flush prints `manifest`, `delta` or `heartbeat` before `export failed`, according to the payload that failed. [What the agent sends](data-sent#when-the-receiver-is-down-or-refuses-a-payload) says what is retried and when.

```text
otherlode: warning: notice from the receiver: <notice>
```

The receiver stored the payload and sent a notice. The text is the receiver's.

### The agent prints nothing and no data arrives

Check these in order:

1. The first flush comes at a random moment within `OTHERLODE_FLUSH_INTERVAL_SECONDS`, 60 seconds by default. Set it to `5` and wait.
2. `OTHERLODE_ENABLED` isn't `false`. That value turns the agent off with no output.
3. The binary came from `otherlode-go build`. A binary built with plain `go build` prints the first error in the table above at start-up.
4. The binary is a test binary with no `OTHERLODE_EXPORT_URL`. It prints no delivery warning, as [Test runs](test-runs#output) says. A cached `go test` result sends nothing, so pass `-count=1`.
5. The process ended without a final report, so a short run shows nothing. See [Exits that send no report](exit#exits-that-send-no-report) and [Get a report on SIGTERM](exit#get-a-report-on-sigterm).
6. A test binary that attaches the [testkit](testkit) sends nothing to `OTHERLODE_EXPORT_URL`.

To see what the agent sends, point `OTHERLODE_EXPORT_URL` at a local server that answers `202` and log its requests. [Build your app with the agent](build#confirm-it-is-running) shows the lines to expect.

## Some code is missing

**A route or a framework's routes are missing.** The agent prints this once, with the reason:

```text
otherlode: warning: endpoint module net-http disabled itself: GODEBUG httpmuxgo121=1 makes net/http match routes by its Go 1.21 rules, which have no pattern to count
```

[When the agent switches a module off](endpoints#when-the-agent-switches-a-module-off) lists each kind and what to do. A framework outside the releases in [Compatibility](compatibility#frameworks) gives `HOOK_UNMATCHED`.

**A class reads as skipped.** The skip reasons are listed with the code that causes them: `cgo package, not woven` in [Compatibility](compatibility#packages-the-agent-cannot-weave), a function with no Go body in [Methods and branches](methods-and-branches#what-gets-an-entry-counter), and a skipped test file in [Test runs](test-runs#test-files-the-agent-skips).

**A class is too large.** These warnings name the type or file:

```text
otherlode: warning: example.com/shop/internal/store.Store is reported without its call edges: with them its manifest entries exceed the ingest limits on encoded bytes or elements
otherlode: warning: example.com/shop/internal/store.Store is reported as skipped: its manifest entries alone exceed the ingest limits on encoded bytes or elements, so its functions are not reported
```

The first leaves out the type's call edges. The second reports the type as skipped, with the reason `too large to report: its manifest entries exceed the ingest limits`. Split the type or file, or leave its package out with `OTHERLODE_EXCLUDE_PACKAGES`.

**The dependency list is missing or incomplete.** [Dependencies](dependencies) says what the list holds. These warnings explain a gap:

```text
otherlode: warning: the dependency listing is not sent because the binary carries no build info
otherlode: warning: the dependency listing is incomplete: 12 entries are left out because the listing exceeds the ingest limits on encoded bytes or elements
```

**Spans or traces from otelc or Orchestrion are missing.** A binary built with `otherlode-go` carries only the agent's counters. Build that binary with one tool or the other. See [otelc and Orchestrion](compatibility#otelc-and-orchestrion).

**A count is missing after a deploy or a SIGTERM.** The process ended in a way that sends no final report. See [What the agent sends when the process exits](exit).

**A test fails under `otherlode-go test` and passes under `go test`.** The final report's wait lets a leaked goroutine run on. See [How long the exit waits](exit#how-long-the-exit-waits).

## Lines that point to a bug in the agent

Report these to Otherlode with the full line:

- `otherlode: warning: flush failed outside its own send guards, will retry next flush: <message>`
- `otherlode: warning: N call edges name a function the manifests do not declare, so they are not reported`
- `starting failed, so the agent is off: <reason>`
- An endpoint module that switches off with `ADVICE_FAILED`.
