---
title: Configuration
description: Every setting the Go agent reads, at build time and at run time, with its accepted values, default and what it does with a value it can't use.
order: 20
---

The agent reads its settings from environment variables. Three are read when you build, by `otherlode-go`. The rest are read once when your binary starts. [Build your app with the agent](build) shows where each goes.

A bad value never stops your app. A value the agent can't use prints one line to standard error, and the agent keeps the default or moves to the next source. A warning starts with `otherlode: warning:`. A few conditions turn the agent off for the run instead, and print a line that starts with `otherlode: error:`: an `OTHERLODE_EXPORT_URL` or `OTHERLODE_AUTH_TOKEN` the agent refuses, a binary that `otherlode-go` didn't build, and a binary built with include rules that cover none of its packages. At run time the agent trims spaces around every value.

## Build-time settings

`otherlode-go build` and `otherlode-go test` read these. They are fixed in the binary. A different value when the binary runs changes nothing and prints one warning:

```text
otherlode: warning: OTHERLODE_INCLUDE_PACKAGES is 'other/x' here but 'example.com/shop' when this binary was built; only the build's rules apply
```

A change to the include or exclude list rebuilds every package.

| Setting | Values | Default |
|---|---|---|
| `OTHERLODE_INCLUDE_PACKAGES` | A comma-separated list of import paths. Required. | None |
| `OTHERLODE_EXCLUDE_PACKAGES` | A comma-separated list of import paths. | Empty |
| `OTHERLODE_STATIC_BASELINE_ENABLED` | See [below](#otherlode_static_baseline_enabled). | Off |

### OTHERLODE_INCLUDE_PACKAGES

The import paths whose code the agent counts. The tool trims spaces and a trailing `/` from each path and skips empty ones. A path covers its package and every package below it, matched on whole path elements, so `example.com/shop` covers `example.com/shop/orders` but not `example.com/shopping`. A rule on a package also covers its external `_test` package. Packages in the `go.otherlode.dev/go` module are never counted.

With no include rule, the build fails:

```text
otherlode-go: OTHERLODE_INCLUDE_PACKAGES is not set; set it to the comma-separated import paths whose code should be counted, such as OTHERLODE_INCLUDE_PACKAGES=example.com/shop
```

A rule that covers a standard library package fails the build:

```text
otherlode-go: the include rules (net/http) match the standard library package net/http/httptrace, which is never woven; name only your own packages
```

A rule that covers no package the binary links builds, and the binary prints this at start-up and runs with the agent off:

```text
otherlode: error: no package in this binary is inside the include rules it was built with (example.com/nothing), so the agent is off
```

### OTHERLODE_EXCLUDE_PACKAGES

Import paths removed from what `OTHERLODE_INCLUDE_PACKAGES` covers, matched the same way. The tool applies the exclude list after the include list.

### OTHERLODE_STATIC_BASELINE_ENABLED

This release of `otherlode-go` makes no static baseline, so the setting changes nothing. Any value other than an empty one or `false`, in any case, makes `otherlode-go build` print one warning and build the binary it builds without the setting, and the binary print one warning at start-up. [Classes that never load](methods-and-branches#classes-that-never-load) shows both. `otherlode-go test` and a test binary print neither.

## Run-time settings

Your binary reads these at start-up, in the `init` of the runtime package.

| Setting | Values | Default |
|---|---|---|
| `OTHERLODE_ENABLED` | `true` or `false` | `true` |
| `OTHERLODE_EXPORT_URL` | An absolute `http` or `https` URL | `http://localhost:4319` |
| `OTHERLODE_AUTH_TOKEN` | Visible ASCII characters, `!` to `~` | None |
| `OTHERLODE_FLUSH_INTERVAL_SECONDS` | A whole number from 1 to 86400 | `60` |
| `OTHERLODE_FINAL_REPORT_ENABLED` | `true` or `false` | `true` |
| `OTHERLODE_TEST_RUN` | `true` or `false` | `false` |
| `OTHERLODE_CALL_EDGES_RECORDED` | `true` or `false` | `false` |
| `OTHERLODE_SERVICE_NAME` | Text, see [Service identity](#service-identity) | See below |
| `OTHERLODE_SERVICE_NAMESPACE` | Text | None |
| `OTHERLODE_SERVICE_VERSION` | Text | None |
| `OTHERLODE_ENVIRONMENT` | Text | None |
| `OTHERLODE_SERVICE_INSTANCE_ID` | Text | A random UUID for each process |

The four settings that take `true` or `false` ignore case, and an empty value counts as the default. Any other value prints a warning and keeps the default, such as:

```text
otherlode: warning: OTHERLODE_ENABLED must be true or false, not 'maybe', so it stays true
```

### OTHERLODE_ENABLED

With `false`, the agent counts nothing, sends nothing and prints nothing about being off. Your app runs as it does without the agent. The agent acts on this setting before it refuses a bad `OTHERLODE_EXPORT_URL` or `OTHERLODE_AUTH_TOKEN`, so a switched-off agent prints no error for them. A warning about another setting can still print.

### OTHERLODE_EXPORT_URL

The base URL the agent sends to: `https://ingest.otherlode.dev` to send straight to Otherlode, or your collector's URL. The agent removes trailing `/` characters, appends `/v1/otherlode/manifest` or `/v1/otherlode/deltas` and keeps a path you write, so `http://collector:4319/base/` posts to `http://collector:4319/base/v1/otherlode/manifest`. A collector must be release {{collectorVersionGap}} or later to accept a Go agent's payloads. The agent sends through the proxy that `HTTP_PROXY`, `HTTPS_PROXY` and `NO_PROXY` name.

The agent refuses these values, prints one error with the reason and is off for the life of the process. It does not fall back to the default.

- A value that isn't an absolute `http` or `https` URL with a host:

  ```text
  otherlode: error: OTHERLODE_EXPORT_URL must be an absolute http or https URL, so the agent is off
  ```

- A value with a query string or a fragment. The reasons read `OTHERLODE_EXPORT_URL must not have a query string` and `OTHERLODE_EXPORT_URL must not have a fragment`.
- A value with a user name or password, or any other `@` after the scheme. Set the token with `OTHERLODE_AUTH_TOKEN`, and write an `@` in a path as `%40`.
- A host name with an underscore, such as `http://my_host:1`. Use a host name or alias without one, or an IP address:

  ```text
  otherlode: error: OTHERLODE_EXPORT_URL's host 'my_host' has an underscore, which a URL host name cannot contain; use a host name or alias without one, or an IP address, so the agent is off
  ```

### OTHERLODE_AUTH_TOKEN

The agent sends the token as `Authorization: Bearer <token>`. To send straight to Otherlode, set your ingest key. To send through a collector, set the token the collector checks. With no token, the agent sends no `Authorization` header.

A token with a character outside `!` to `~`, such as a space or an invisible character copied from a web page, turns the agent off:

```text
otherlode: error: OTHERLODE_AUTH_TOKEN holds a character outside visible ASCII (! to ~); set a token of visible ASCII characters only, so the agent is off
```

Two more cases depend on the URL:

- A token with an `http` URL whose host is `otherlode.dev` or ends in `.otherlode.dev` turns the agent off, with the reason `OTHERLODE_EXPORT_URL must use https for an otherlode.dev host while OTHERLODE_AUTH_TOKEN is set, since the token is an ingest key`.
- A token with an `http` URL to any other host that isn't `localhost`, `::1` or an IPv4 loopback address prints a warning and the agent keeps sending: `OTHERLODE_EXPORT_URL uses plain http, so the auth token is sent unencrypted`.

A token with no `OTHERLODE_EXPORT_URL` prints a warning and goes to the default URL:

```text
otherlode: warning: OTHERLODE_AUTH_TOKEN is set but OTHERLODE_EXPORT_URL is not, so the token goes to the default http://localhost:4319
```

### OTHERLODE_FLUSH_INTERVAL_SECONDS

How often the agent sends. The first flush comes at a random moment within one interval. A value that isn't a whole number from 1 to 86400 prints a warning and the interval stays 60:

```text
otherlode: warning: OTHERLODE_FLUSH_INTERVAL_SECONDS must be a whole number from 1 to 86400, so the interval stays 60
```

### OTHERLODE_FINAL_REPORT_ENABLED

With `false`, the agent sends no final report when the process ends and the exit adds no wait. [What the agent sends when the process exits](exit#turn-the-final-report-off) has the details.

### OTHERLODE_TEST_RUN

With `true`, the run reports as a test run. A test binary always reports as one, and the setting is ignored there. See [Test runs](test-runs).

### OTHERLODE_CALL_EDGES_RECORDED

With `true`, the run marks its call edges as recorded when the build lost none it knows of. A test binary never marks them. [Call graph](call-graph) says what the mark does and lists the reasons the agent leaves it off.

## Service identity

The agent resolves each part of a run's identity once, in this order. It takes the first source that holds a usable value.

| Part | Sources, first match wins |
|---|---|
| Service name | `OTHERLODE_SERVICE_NAME`, then `OTEL_SERVICE_NAME`, then `service.name` in `OTEL_RESOURCE_ATTRIBUTES`, then the last element of the main package's import path, then `unknown_service:go` |
| Namespace | `OTHERLODE_SERVICE_NAMESPACE`, then `service.namespace` in `OTEL_RESOURCE_ATTRIBUTES` |
| Version | `OTHERLODE_SERVICE_VERSION`, then `service.version` in `OTEL_RESOURCE_ATTRIBUTES` |
| Environment | `OTHERLODE_ENVIRONMENT`, then `deployment.environment.name`, then `deployment.environment` in `OTEL_RESOURCE_ATTRIBUTES`. A test run with none of them uses `test`. |
| Instance ID | `OTHERLODE_SERVICE_INSTANCE_ID`, or a random UUID for each process |

For `example.com/shop/cmd/orders-api`, the default service name is `orders-api`. A test binary's name is the tested package's last element plus `.test`, such as `shop.test`, and its instance ID is the tested package's import path. [Test runs](test-runs#what-the-agent-sends-when-the-test-process-exits) covers both.

A source whose value is empty is skipped. A value the agent can't use prints a warning and the agent moves on to the next source:

- A name or namespace of `.` or `..`:

  ```text
  otherlode: warning: ignoring '..' from OTHERLODE_SERVICE_NAME, since no URL path can name a service or namespace '..'
  ```

- A value longer than 1024 bytes, or one with a NUL character, in any of the text settings: `ignoring the value from OTHERLODE_SERVICE_VERSION, since it is longer than 1024 bytes in UTF-8` or `ignoring the value from OTHERLODE_SERVICE_VERSION, since it holds a NUL character`.

### OpenTelemetry variables

The agent reads two OpenTelemetry variables and no others: `OTEL_SERVICE_NAME` and `OTEL_RESOURCE_ATTRIBUTES`. It reads the five keys in the table above from `OTEL_RESOURCE_ATTRIBUTES`, a comma-separated list of `key=value` pairs. It trims each key and value, decodes `%XX` escapes in values and drops empty values.

One entry that isn't `key=value` makes the agent ignore the whole variable:

```text
otherlode: warning: ignoring all of OTEL_RESOURCE_ATTRIBUTES, since its entry 'bad' is not key=value; no service name, namespace, version or environment is read from it
```
