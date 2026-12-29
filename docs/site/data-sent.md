---
title: What the agent sends
description: Everything that leaves your process with the Go agent, what never does, when it is sent, and what happens when Otherlode or your collector is down.
order: 130
---

The agent sends names and counts: which functions, branches, routes and modules your binary has, and how often each ran. It sends no request data, and no argument, return or variable values.

One thing to know before you send anything is that **conditions are sent as you wrote them, with their string literals**. For `if role == "admin"`, the word `admin` leaves the process. If your source has strings that shouldn't leave your network, send through a collector with [redaction](/docs/collector/redaction) on. The agent has no redaction setting of its own.

On this page, the receiver is whatever `OTHERLODE_EXPORT_URL` names, either Otherlode or your collector.

## What it never sends

- Arguments, return values and the values of variables.
- Anything from a request or response: bodies, headers, cookies, query strings or paths. An endpoint is sent as the template you registered, such as `/orders/{id}`.
- Environment variables, apart from the settings that [the process](#the-process) and your include and exclude rules come from.
- Host names and IP addresses.
- Stack traces, or a time for each hit.
- Source code, apart from the conditions and `case` labels above, and names.

## What it sends

### The process

Every payload says where it comes from:

| Fact | Value |
|---|---|
| Service name, namespace, version and environment | From your settings. See [service identity](configuration#service-identity) |
| Instance ID | `OTHERLODE_SERVICE_INSTANCE_ID`, or a random UUID for each process |
| Run ID | A random UUID for each process |
| Test run | Whether this is a [test run](test-runs) |
| Agent version and platform | The release of `go.otherlode.dev/go`, and that it is Go |
| Delivery | The flush interval, a sequence number, whether the whole manifest has arrived, and since when counts have been waiting if a send failed |

### The manifest

The manifest describes your code, so that Otherlode can put names to the counts. It has:

- **Functions**: class, name, signature, parameter names, line, whether it is generated, a closure or static, and which functions it [refers to](call-graph).
- **Branches**: line, condition, `case` labels, the lines that each outcome guards, and a [key](methods-and-branches#keys-across-builds).
- **Classes**: the type or source file, its package and the interfaces it implements. A source file is sent without its directory, such as `place.go`.
- **Endpoints**: verb, template, the pattern you registered, framework, handler, and the package that registered it.
- **Modules** that your binary links, with version, [location](dependencies#location), and which functions use them. A `replace` with a directory sends that directory.
- **What the agent didn't count**: skipped code and switched-off endpoint modules, with the reasons, and which [web frameworks](endpoints#framework-markers) you link.
- **Your include and exclude rules**.

### The counts

For each function, branch outcome and endpoint whose count has changed, the agent sends the total since the process started, and the time of the report that first saw it above zero.

## Requests

The agent makes two kinds of request, both `POST`:

| Path under the URL | Content | When |
|---|---|---|
| `/v1/otherlode/manifest` | The manifest | Until the receiver has confirmed it |
| `/v1/otherlode/deltas` | The counts | At every interval, even when nothing changed |

The body is an uncompressed protobuf message, with the content type `application/x-protobuf`. If you set `OTHERLODE_AUTH_TOKEN`, it goes in the `Authorization` header as `Bearer <token>`. The `User-Agent` is Go's default. Requests go through the proxy that `HTTP_PROXY`, `HTTPS_PROXY` and `NO_PROXY` name, and time out after 10 seconds.

The receiver has to answer `202`. The agent ignores the rest of the answer, except for an `Otherlode-Notice` header, which it [prints](troubleshooting#otherlode-stores-a-report-but-does-not-track-it) at most once an hour.

The first report goes at a random moment within one [interval](configuration#otherlode_flush_interval_seconds), and the last one [when the process ends](exit). Counts for a function go only after its description has been confirmed.

A large service sends several requests in place of one. A manifest request holds at most 5,000 functions and outcomes, 100,000 elements and 16 MiB, and a counts request holds at most 20,000 counts. A single type or file that is over the manifest limits [is skipped](troubleshooting#some-code-is-missing).

The format is defined in `src/main/proto/otherlode/v1/otherlode.proto` in the [otherlode-agent repository](https://github.com/otherlodehq/otherlode-agent), with a comment on each field, and published as `buf.build/otherlode/otherlode` on the Buf Schema Registry. The Java agent sends the same format.

## When the receiver is down or refuses a payload

Nothing is lost as long as the process lives. Counts are totals, so the next report that arrives makes up for those that didn't. The agent keeps no queue, so its memory doesn't grow during an outage. It [prints a warning](troubleshooting#nothing-reaches-otherlode-or-the-collector) for each report that fails.

Within one report, the agent tries up to 5 times, waiting 200 ms and then twice as long each time:

| Answer | What the agent does |
|---|---|
| No connection, a timeout, `408`, `429` or `5xx` | Tries again. It waits as long as a `Retry-After` header asks, but gives up on this report if that is more than 2 seconds |
| Another `4xx`, a redirect, or a `2xx` that isn't `202` | Gives up on this report |

It then starts afresh at the next interval. The final report gets one try.

If the process dies during an outage, or [ends without a final report](exit#exits-that-send-no-report), you lose the counts since the last report that arrived. What the receiver already has is safe. A deploy during an outage does this to every instance it replaces. Code that ran only in that time can then read as never hit, or an endpoint as never called.
