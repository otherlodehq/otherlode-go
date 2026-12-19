---
title: What the agent sends
description: The requests the Go agent makes, what each payload contains, when it is sent, what it never contains, and what happens when Otherlode or the collector is down.
order: 130
---

## Summary

The agent pushes two kinds of payload to the address you set with `OTHERLODE_EXPORT_URL`: Otherlode's ingest at `https://ingest.otherlode.dev`, or your collector. This page calls either one the receiver. Every payload is a protobuf message that names code (types, functions, source files, lines, conditions, routes, modules) and carries counts. It holds no request data and no argument or return value.

The agent has no redaction setting, and it sends everything this page lists in clear. To blank string literals before a payload leaves your network, send through a collector with redaction on. See [redaction](/docs/collector/redaction).

## Requests

Every request is a `POST` to a path under `OTHERLODE_EXPORT_URL`. The agent drops trailing slashes from the URL, keeps a path you write, and refuses a query string or a fragment. The default URL is `http://localhost:4319`.

| Path under the URL | Payload | Sent |
|---|---|---|
| `/v1/otherlode/manifest` | Probe manifest | On a flush that has something not yet confirmed |
| `/v1/otherlode/deltas` | Delta batch | Every flush, even when empty |

Each request has these headers:

| Header | Value |
|---|---|
| `Content-Type` | `application/x-protobuf` |
| `Authorization` | `Bearer <token>`, only when you set `OTHERLODE_AUTH_TOKEN` |

The body is not compressed. The agent sets no `User-Agent`, so Go's default goes out. It sends through the proxy that `HTTP_PROXY`, `HTTPS_PROXY` and `NO_PROXY` name, and it follows no redirect. [Configuration](configuration#otherlode_export_url) and [Build your app with the agent](build#point-the-agent-at-otherlode-or-a-collector) cover the URL and the token. With a token set, the agent refuses a plain `http` URL for an `otherlode.dev` host and stays off. For any other plain `http` host that isn't loopback, it prints a warning once at start-up.

Only a `202` status counts as stored. Any other `2xx` status fails the send at once, and the agent sends the payload again at the next flush. The agent reads at most 64 KiB of a response and uses none of it, except for `Otherlode-Notice` headers on a `202`. It prints each one:

```text
otherlode: warning: notice from the receiver: <notice>
```

Each connection attempt and each request times out after 10 seconds.

## When payloads are sent

The agent flushes on a timer. Each process waits a random time within one `OTHERLODE_FLUSH_INTERVAL_SECONDS` (60 by default) before its first flush and then flushes at that interval, so a fleet that starts together doesn't send on the same tick. A flush sends, in this order:

1. The manifest chunks that the receiver has not confirmed.
2. A delta batch of every count that changed since the last confirmed send. With no count changed, the batch is empty.
3. An empty batch, when the state of what is waiting for delivery has changed since the last send.

A process that ends sends one more report, as [What the agent sends when the process exits](exit) describes. It makes a single attempt and waits at most 5 seconds. A [test binary](test-runs) sends the same payloads.

The agent sends hit counts only for code whose manifest the receiver has confirmed. It sends a count only when it changed.

### Chunk caps

The agent splits a payload that would pass the receiver's limits:

| Payload | Cap per request |
|---|---|
| Manifest | 5,000 probes, 100,000 elements and 16 MiB encoded |
| Delta batch | 20,000 entries, counting probes and endpoints |

A type or file whose manifest entries alone pass the limits is sent as skipped, with the reason `too large to report: its manifest entries exceed the ingest limits`. A type or file that fits only without its call edges is sent without them. [Troubleshooting](troubleshooting#some-code-is-missing) shows the warnings.

## Payloads

### Resource attributes

Every payload carries these attributes and no others about the process.

| Attribute | Value |
|---|---|
| Service name | `OTHERLODE_SERVICE_NAME`, then the sources [Configuration](configuration#service-identity) lists |
| Service namespace, version and environment | The same sources. Each is absent when unset |
| Instance ID | `OTHERLODE_SERVICE_INSTANCE_ID`, or a random UUID for each process |
| Run ID | A random UUID for each process |
| Test run | `true` in a [test binary](test-runs) |
| Agent version | The version of `go.otherlode.dev/go` the binary was built with |
| Platform | Go |
| Flush interval | In seconds |
| Manifest confirmed | Whether the receiver has confirmed every manifest chunk |

A payload also carries a sequence number, and the time since which counts have been waiting for delivery when a send failed.

### Delta batch

A delta batch holds the cumulative count of each probe and each endpoint that changed: the class and probe, or the endpoint, the count since the process started, and the time of the first flush that saw the count above zero. It holds no time for an individual hit. The closing batch of a final report carries `final_flush`, and `flush_complete` when every earlier payload was confirmed.

### Probe manifest

The manifest describes each probe once, so the receiver can name what a count belongs to. It holds:

- **Probes.** For a function: its class, name, signature, line, whether it is generated, a closure or static, its parameter names, the sites of its branches and its call edges. For a branch outcome: its class, its role and its key. [Methods and branches](methods-and-branches) and [Call graph](call-graph) describe each.
- **Classes.** The type or file each function belongs to, its interfaces, its source file name, and the Go packages that hold it.
- **Skipped code.** Each type, file or package the agent did not weave, with the reason.
- **Endpoints.** For each route: the verb, the template, the framework, the handler's class and method, and the registrant. [Endpoints](endpoints) describes each.
- **Disabled modules.** Each endpoint module that counts nothing, with its kind and reason.
- **Framework markers.** Which frameworks the binary links.
- **Dependencies.** The modules your binary links, with version and location, and the references from your code to them, as [Dependencies](dependencies) describes.
- **Rules.** Your include and exclude rules.

#### Condition text and string literals

For each branch site the manifest holds the condition as parts: the code you wrote, with comments removed and whitespace joined, and each string literal as a part of its own **with its value**. A function literal is a placeholder with no text. A `case` label is built the same way. If a condition tests `role == "admin"`, `admin` leaves the process. See [Describing a site](methods-and-branches#describing-a-site).

#### Names and paths

A source file is named without its directory, such as `place.go`. A function with no receiver belongs to a class named by import path and file, such as `example.com/shop/orders/place.go`.

A module replaced by a directory is sent as `module => directory`. An absolute directory under the home folder of the user running the binary is sent with `~` in place of the folder. [Dependencies](dependencies#location) has the exact rules.

## What the agent never sends

- Arguments, return values and the values of variables.
- Requests and responses: bodies, headers, query strings, cookies and the paths of requests. An endpoint carries the template you registered, not the path a request had.
- Environment variables, other than the settings in the resource attributes.
- Host names and IP addresses.
- A time for each hit, and stack traces.
- Source code, other than the conditions and labels above, names, and parameter names.

## When the receiver is down or refuses a payload

Counts are cumulative totals, so a payload that doesn't arrive costs nothing once a later one does. The agent keeps no queue.

### Retries inside one send

A scheduled send makes up to 5 attempts and waits 200 ms before the second, then doubles the wait each time, up to 30 seconds. It retries a network error, a timeout, a `408` and a `429`, and a `5xx` status. It gives up at once on any other `4xx` status, which it treats as a refusal, on any other `2xx` status and on a redirect. When a retryable response has a `Retry-After` header, the agent waits that long, but gives up the send when the wait is longer than 2 seconds. The final report doesn't retry.

### After a failed send

The agent prints one warning for the failed send and goes on counting:

```text
otherlode: warning: manifest export failed, will retry next flush: unexpected status 401 from https://ingest.otherlode.dev/v1/otherlode/manifest
```

At the next flush it sends the manifest chunks the receiver didn't confirm, and the live totals. The memory the agent holds depends on the size of your code, not on your traffic, so an unreachable receiver doesn't make it grow. A test binary with no `OTHERLODE_EXPORT_URL` set prints no delivery warning. [Troubleshooting](troubleshooting#nothing-reaches-otherlode-or-the-collector) lists each message.

### What a crash loses

Counts live only in the process. A process that dies during an outage, or that ends in [a way that sends no report](exit#exits-that-send-no-report), loses the hits since its last confirmed flush. History the receiver already stored isn't affected.

## Where the schema lives

The wire schema is one file, `src/main/proto/otherlode/v1/otherlode.proto`, package `otherlode.v1`, in the [otherlode-agent repository](https://github.com/otherlodehq/otherlode-agent). Its comments describe each field. It is published to the Buf Schema Registry as `buf.build/otherlode/otherlode`. The Go agent fills the same schema as the Java agent, with the platform set to Go.
