---
title: What the agent sends when the process exits
description: When the agent sends a final report as your process ends, what the report holds, which exits send none, how long the exit waits, and how to turn the report off.
order: 25
---

The agent sends its counts on a timer. When the process ends, it sends one more report, so the counts made since the last flush are not lost. This page covers which exits send it, what it costs and how to turn it off.

## When the final report goes

The final report goes when `main` returns or the app calls `os.Exit`. `log.Fatal` calls `os.Exit`, so it sends the report too. A test binary sends it as well, as [Test runs](test-runs#what-the-agent-sends-when-the-test-process-exits) describes.

The report holds:

- the manifest, if it has not gone yet;
- the counts that changed since the last flush;
- a closing batch marked `final_flush`. It carries `flush_complete` when every earlier payload was confirmed.

The agent sends each payload once, with no retry, and stops at the first failure. It prints nothing at exit, whether the report arrives or not.

## Exits that send no report

These exits run no exit hook, so the agent sends nothing:

- a signal that kills the process, such as SIGTERM with no handler, or SIGKILL;
- `syscall.Exit`;
- a panic that nothing recovers;
- a fatal runtime error, such as a concurrent map write;
- C `exit()` from cgo code.

The counts made since the last flush are then lost. Functions that ran only in that window read as not hit, and the run reads as not ended cleanly.

A service that has no SIGTERM handler ends this way on every deploy. The agent registers for no signal, so it never changes how your app handles one.

## Get a report on SIGTERM

Handle SIGTERM and return from `main`:

```go
func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM)
	defer stop()

	srv := &http.Server{Addr: ":8080"}
	go srv.ListenAndServe()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	srv.Shutdown(shutdownCtx)
}
```

When `main` returns, the agent sends the final report. It goes after your shutdown code, so the counts include what the shutdown ran.

The report has to go before the process is killed:

- `stop()` restores the default SIGTERM action before `main` returns, unless something else in the process still listens for SIGTERM. A second SIGTERM during the wait then kills the process, and the report is lost.
- An orchestrator sends SIGKILL when its grace period ends. Your shutdown code and the wait of up to 5 seconds must fit within that period.

To check it, run the app and send it SIGTERM with `kill -TERM <pid>`. The app runs its shutdown code, sends the report and exits with status 0.

## How long the exit waits

The exit waits at most 5 seconds for the whole report.

- With an endpoint that answers or refuses the connection, the wait is milliseconds.
- With a large first manifest, the wait is longer. An app with 11,800 probes sent an 8 MB manifest at exit and took about 250 ms more.
- With an endpoint that accepts connections and never answers, the exit takes 5 seconds longer.

Your app's goroutines keep running during the wait. A goroutine that uses something `main` closed, such as a channel it sends on or an object it shut down, can panic. The process then exits with status 2 where it would have exited with 0 without the agent, and the panic's output appears. A goroutine's panic during the wait also loses the report. A goroutine that calls `os.Exit` or `log.Fatal` during the wait can set the exit status in place of `main`'s. A goroutine that prints during the wait prints as well.

## Short runs

A binary that exits before its first flush sends its full manifest and makes a run that ended cleanly. A startup failure, `--help` and a health check subcommand all do this. For a command that runs often, such as a health check, set `OTHERLODE_FINAL_FLUSH=false`.

## Turn the final report off

`OTHERLODE_FINAL_FLUSH` is `true` by default. With `false`, no binary registers the exit hook, so the process exits as it does without the agent: no wait and no goroutine window.

The cost is the report. Counts made since the last flush are lost, and a test run shorter than the flush interval reports nothing. The setting ignores case and surrounding spaces, and an empty value counts as `true`. A value that is neither `true` nor `false` prints a warning and leaves the setting `true`:

```text
otherlode: warning: OTHERLODE_FINAL_FLUSH must be true or false, not 'maybe', so it stays true
```

A test that leaks a goroutine can fail under `otherlode-go test` where plain `go test` passes. Set `OTHERLODE_FINAL_FLUSH=false` to remove the wait. The leaked goroutine still races the end of the process, so the test can still fail on some runs, as it can under plain `go test`.

## A build that cannot send it

`otherlode-go` reads the Go release's `internal/runtime/exithook` package to add the exit hook. It reads Go 1.26 and Go 1.27. A build that covers every package, such as `-coverpkg=all`, rewrites that package, and so does a changed Go release. The binary then links and runs, and the link prints a warning:

```text
otherlode-go: warning: example.com/shop/cmd/orders sends no final flush when it exits, so it loses the counts made since its last flush: internal/runtime/exithook hooks.go is not among the files the compiler received
```

The scheduled flush still runs. For a release `otherlode-go` doesn't read, update `otherlode-go`.
