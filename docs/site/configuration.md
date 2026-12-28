---
title: Configuration
description: Every setting the Go agent reads, when it reads it, the values it accepts, the default, and what happens with a value it can't use.
order: 20
---

The agent reads its settings from environment variables. The [build-time settings](#build-time-settings) say which code to count and are fixed in the binary. The [run-time settings](#run-time-settings) are read once, when your app starts.

No setting can stop your app from running. If the agent can't use a run-time value, it prints an `otherlode: warning:` line and uses the default, or for the [service identity](#service-identity) the next source. A bad [URL](#otherlode_export_url) or [token](#otherlode_auth_token) turns the agent off, with an `otherlode: error:` line. [Troubleshooting](troubleshooting) lists the messages.

In every setting, spaces around the value are ignored. Settings that take `true` or `false` accept any case, and an empty value counts as not set.

## Build-time settings

Set these for `otherlode-go build` and `otherlode-go test`:

| Setting | Values | Default |
|---|---|---|
| `OTHERLODE_INCLUDE_PACKAGES` | A comma-separated list of import paths | None. The build fails without it |
| `OTHERLODE_EXCLUDE_PACKAGES` | A comma-separated list of import paths | Empty |
| `OTHERLODE_STATIC_BASELINE_ENABLED` | See [below](#otherlode_static_baseline_enabled) | Off |

If you set one of the first two to something else when the binary runs, the agent prints a warning and keeps the rules from the build. After you change either, the next build takes longer, because every package is rebuilt.

### OTHERLODE_INCLUDE_PACKAGES

The packages whose functions and branches the agent counts. A path covers its package, that package's tests and every package below it, so `example.com/shop` covers `example.com/shop/orders` but not `example.com/shopping`. Patterns such as `example.com/shop/...` match nothing.

Name only your own code. A path that covers a package of the standard library fails the build. If the rules match nothing in the binary, the build succeeds and the agent is off when it runs. Endpoints and dependencies don't need to be included.

### OTHERLODE_EXCLUDE_PACKAGES

Packages to leave out of what `OTHERLODE_INCLUDE_PACKAGES` covers. Paths match in the same way.

### OTHERLODE_STATIC_BASELINE_ENABLED

This does nothing in the Go agent except print a warning. [Classes that never load](methods-and-branches#classes-that-never-load) says what to use instead.

## Run-time settings

| Setting | Values | Default |
|---|---|---|
| `OTHERLODE_ENABLED` | `true` or `false` | `true` |
| `OTHERLODE_EXPORT_URL` | An absolute `http` or `https` URL | `http://localhost:4319` |
| `OTHERLODE_AUTH_TOKEN` | Visible ASCII characters, `!` to `~` | None |
| `OTHERLODE_FLUSH_INTERVAL_SECONDS` | A whole number from 1 to 86400 | `60` |
| `OTHERLODE_FINAL_REPORT_ENABLED` | `true` or `false` | `true` |
| `OTHERLODE_TEST_RUN` | `true` or `false` | `false` |
| `OTHERLODE_CALL_EDGES_RECORDED` | `true` or `false` | `false` |
| `OTHERLODE_SERVICE_NAME` | Text | See [service identity](#service-identity) |
| `OTHERLODE_SERVICE_NAMESPACE` | Text | None |
| `OTHERLODE_SERVICE_VERSION` | Text | None |
| `OTHERLODE_ENVIRONMENT` | Text | None |
| `OTHERLODE_SERVICE_INSTANCE_ID` | Text | A random UUID for each process |

### OTHERLODE_ENABLED

Set it to `false` to turn the agent off without a rebuild. The agent then counts, sends and prints nothing. A warning about another setting can still appear.

### OTHERLODE_EXPORT_URL

Where the agent sends to: `https://ingest.otherlode.dev`, or your collector's base URL. A collector has to be release 0.1.2 or later.

The agent adds `/v1/otherlode/manifest` and `/v1/otherlode/deltas` to the URL. It keeps a path that you include, so `http://collector:4319/base/` sends to `http://collector:4319/base/v1/otherlode/manifest`. It goes through the proxy that `HTTP_PROXY`, `HTTPS_PROXY` and `NO_PROXY` name.

The agent turns itself off if the URL has one of these:

- No `http` or `https` scheme, or no host.
- A query string or a fragment.
- A user name or password, or any other `@`. Put the token in `OTHERLODE_AUTH_TOKEN`, and write an `@` in a path as `%40`.
- An underscore in the host name, such as `http://my_host:4319`. Use an alias without one, or the IP address.

It doesn't fall back to the default URL in these cases.

### OTHERLODE_AUTH_TOKEN

Your ingest key, or the token that your collector checks. The agent sends it as `Authorization: Bearer <token>`. Without one it sends no such header.

The agent protects the token in these cases:

- With an `http` URL for `otherlode.dev` or a host below it, the agent is off, because your ingest key would travel unencrypted.
- With an `http` URL for any other host, the agent warns and carries on. It doesn't warn for `localhost` or a loopback address.
- Without an `OTHERLODE_EXPORT_URL`, the token goes to the default URL, and the agent warns.

A token with a space, a line break or an invisible character in it turns the agent off.

### OTHERLODE_FLUSH_INTERVAL_SECONDS

How often the agent sends its counts. Each process sends its first report at a random moment within one interval, so that a fleet that starts together doesn't send all at once.

### OTHERLODE_FINAL_REPORT_ENABLED

Set it to `false` to end the process without a last report. You then lose the counts since the previous one. See [Turn the final report off](exit#turn-the-final-report-off).

### OTHERLODE_TEST_RUN

Set it to `true` to have a run of a normal binary reported as a test run, for example in an end-to-end test environment. A test binary is always a [test run](test-runs), whatever the setting.

### OTHERLODE_CALL_EDGES_RECORDED

Set it to `true` on every instance to get unreached clusters and "uncalled" findings for Go code. Read [Marking call edges as recorded](call-graph#marking-call-edges-as-recorded) first, since it has conditions.

## Service identity

These settings say which service, version and environment a run belongs to. For each, the agent uses the first source that has a usable value:

| Part | Sources, in order |
|---|---|
| Service name | `OTHERLODE_SERVICE_NAME`, `OTEL_SERVICE_NAME`, `service.name`, the last part of the main package's import path, `unknown_service:go` |
| Namespace | `OTHERLODE_SERVICE_NAMESPACE`, `service.namespace` |
| Version | `OTHERLODE_SERVICE_VERSION`, `service.version` |
| Environment | `OTHERLODE_ENVIRONMENT`, `deployment.environment.name`, `deployment.environment`, and for a test run `test` |
| Instance ID | `OTHERLODE_SERVICE_INSTANCE_ID`, a random UUID for each process |

The names with dots are keys in `OTEL_RESOURCE_ATTRIBUTES`. So for `example.com/shop/cmd/orders-api` with nothing set, the service is `orders-api`. A test binary has [names of its own](test-runs#what-the-agent-decides-for-a-test-binary).

The agent warns about a value and goes on to the next source when the value is longer than 1,024 bytes or holds a NUL character, or when a name or namespace is `.` or `..`.

### OpenTelemetry variables

The agent reads `OTEL_SERVICE_NAME` and `OTEL_RESOURCE_ATTRIBUTES` and no other OpenTelemetry variable. `OTEL_RESOURCE_ATTRIBUTES` is a comma-separated list of `key=value` pairs, in which `%XX` escapes in values are decoded. If any entry isn't `key=value`, the agent warns and ignores the whole variable.
