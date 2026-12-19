---
title: How the agent works
description: How the Go agent adds counters while it builds your app, sends cumulative totals to Otherlode, and leaves your program running as it would without it, so you can judge whether to run it in production.
order: 140
---

## What the agent records

The agent counts how often each function runs, which way each branch goes, and how often each route or gRPC method is matched. It also records which functions call which and which modules your code uses. It reports what it observes, such as these counts and the code it could not count. It carries no threshold, no "dead" flag and no confidence score.

A count of zero means the code did not run in the processes the agent watched, over the time it watched them. Otherlode puts every run of every instance together and judges which code no run reached. See [how findings are judged](/docs/server/how-it-works).

Where the agent can't count something, it reports that it did not count it, so missing data never reads as a zero. The sections below show where.

## The build tool adds counters while it builds

Go has no hook that runs as a program loads, so the agent works at build time. `otherlode-go build` runs `go build` with itself as the `-toolexec` tool, and the go command calls it for each compile and link. For a package inside your include rules, it reads the original source and inserts a counter increment at each function entry and each branch outcome. [Build your app with the agent](build) says how to run it.

The agent inserts the increments on the line they guard, so a stack trace through your code shows the same lines as it does without the agent. It adds no exported identifier and no method to your packages.

Include rules are required. With none set, the build fails. The rules the binary was built with stay in it, and a different value in the environment at run time changes nothing.

## Each package owns an array of counts

Every woven package gets one array of 64-bit counters, with one slot per probe. A probe is `counters[N]++`. The hit is one increment of its slot, with no lock, lookup, function call or allocation. A `-race` build is the one exception: its probes call a function that the race detector skips, so the counters hide no race in your code.

The increment is not atomic. When two goroutines hit one probe at once, one count can be lost, so use counts to ask whether code ran, not exactly how many times.

Compiling your `main` package, the tool writes a table that reaches each woven package's counters and its description. The table adds no `init` function, so your program initialises in the same order as it does without the agent. The runtime package, which your `main` imports, reads the table when the process starts.

## The runtime pushes results on a fixed interval

The runtime sends to `OTHERLODE_EXPORT_URL`, which is Otherlode's ingest or your collector. It opens no port of its own. Every `OTHERLODE_FLUSH_INTERVAL_SECONDS`, 60 by default, a goroutine reads the counters and sends the ones that changed. Each process waits a random time within one interval before its first flush, so a fleet that starts together doesn't send on the same tick.

A flush also sends a description of each function, branch and route once: which name, source file and line each probe is. The agent sends no count for code before the receiver has confirmed its description. [What the agent sends](data-sent) lists each payload and what happens when the receiver is down.

## Totals are cumulative, and each process is a run

Each update carries a probe's total since the process started, not the growth since the last flush. A payload sent twice carries the same totals both times, so the agent keeps no queue of payloads, and a failed send is recovered by the next flush.

The agent makes a random run ID at every start and stamps it on every payload, and Otherlode keeps each run's data apart. The instance ID is a fresh random value per process unless you set `OTHERLODE_SERVICE_INSTANCE_ID`. A restart is a new run.

When the process ends, the agent sends a final report once, after your own shutdown code and for at most 5 seconds. A kill signal, a crash and `syscall.Exit` send none. [What the agent sends when the process exits](exit) lists each case.

## A built app behaves like the original

The agent keeps your program the same apart from counting and the end of the process. Your stack traces keep their lines, your init order stays the same, and your packages gain no exported name. During the wait for the final report, the process stays alive and its goroutines keep running, as [the exit page](exit#how-long-the-exit-waits) describes.

When the agent can't weave code, it leaves the code as it was, and reports it as skipped with the reason. A cgo package and a function with no Go body are examples. The agent doesn't edit the `net/http` package or a framework unless its source matches one the agent has read, so a release it hasn't read leaves your routes uncounted and reports that. See [Compatibility](compatibility#frameworks).

## When the agent turns itself off

If the agent can't start safely, it turns itself off and sends nothing, so the instance is missing from Otherlode instead of reporting zero everywhere. It does this, for example, when the binary was built without `otherlode-go`, when no package in the binary is inside the include rules, or when `OTHERLODE_EXPORT_URL` or `OTHERLODE_AUTH_TOKEN` holds a value it can't use. Each case prints an error line to standard error, such as:

```text
otherlode: error: this binary was not built with otherlode-go, so nothing is counted and the agent is off
```

Your program keeps running as it does without the agent. `OTHERLODE_ENABLED=false` turns the agent off the same way and prints nothing. A problem in a flush or in a framework's counting doesn't turn the whole agent off. The agent prints a warning, retries at the next flush, or switches off only the module that failed, as [Endpoints](endpoints#when-the-agent-switches-a-module-off) describes.

## What this costs you

- A rebuild, to build with `otherlode-go`. A change to the include rules or to the tool rebuilds every package, so the first build after it takes longer.
- Approximate counts.
- A little memory: 8 bytes for each probe, and the runtime's record of what it has sent.
- The counts since the last confirmed flush, if a process ends in a way that sends no final report.
