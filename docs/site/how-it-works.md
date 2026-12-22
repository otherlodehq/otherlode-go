---
title: How the agent works
description: How the Go agent adds counters when it builds your app, what they cost at run time, how it sends its totals, and what it does when something goes wrong.
order: 140
---

This page is for judging whether to run the agent in production. To set it up, start with [Build your app with the agent](build).

## Counters are added when you build

Go can't change a program as it loads, so the work happens in the build. `otherlode-go build` runs `go build` and sits between the go command and the compiler. For each package in your include rules, it adds a counter to every function and every branch outcome in the source before the compiler reads it.

It leaves everything else in your packages as it was. Stack traces show the same line numbers, `init` functions run in the same order, and your packages gain no exported names or methods.

To count endpoints, it also adds counters to the source of `net/http`'s router and of the web frameworks it supports, wherever your build links them. It changes only [releases whose source it knows](endpoints#supported-frameworks). The same holds there: line numbers stay the same, and `net/http` gains no exported names.

## What a counter costs

A count is one increment of a number in memory. There is no lock, no lookup and no function call, and nothing is allocated. A request costs the same kind of increment. Registering a route takes a lock, and so do the first requests to a chi or gorilla/mux router, when the agent reads its routes.

The increment isn't atomic, so two goroutines that hit the same counter at the same moment can lose a count. Use the counts to see whether code runs, and treat how often as approximate.

In a `-race` build each counter is a function call, which keeps the race detector from reporting the counters themselves. It still finds the races in your code.

Memory is 8 bytes for each counter, plus the agent's record of what it has sent. It depends on the size of your code and doesn't grow with traffic.

## Totals are sent on a timer

A background goroutine sends to `OTHERLODE_EXPORT_URL` every `OTHERLODE_FLUSH_INTERVAL_SECONDS`, 60 by default. The agent opens no port.

It first sends a description of your code: the functions, branches and routes that it counts. After that it sends the counts that changed. Each is the total since the process started, so if one report gets lost, the next one makes up for it. [What the agent sends](data-sent) has the details, including what happens when nothing answers.

Every start of the process is a **run** with a random ID of its own. Otherlode keeps each run's counts apart and [puts the runs together](/docs/server/how-it-works) to find the code that none of them reached. The agent itself decides nothing about what is dead.

When the process ends, the agent sends [one last report](exit), for which the exit waits at most 5 seconds. Some ways to end, such as an unhandled SIGTERM, send none.

## When something goes wrong

A count of zero should mean that the code didn't run. So the agent would rather tell you that it didn't count something than send a zero it can't stand behind:

- **Code that it can't count**, such as a cgo package, is left as it was and listed as skipped, with the reason.
- **An endpoint module that can't count correctly** [switches itself off](endpoints#when-the-agent-switches-a-module-off), and Otherlode doesn't claim its endpoints as never called.
- **A problem that affects everything** turns the whole agent off. That happens, for example, when the binary wasn't built with `otherlode-go`, or when the export URL can't be used. The instance is then missing from Otherlode, where it would otherwise read as if nothing ran.

In each case your app carries on, and the agent [prints a line](troubleshooting) to say so. A report that can't be sent is tried again at the next interval.
