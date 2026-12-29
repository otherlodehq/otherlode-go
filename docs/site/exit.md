---
title: What the agent sends when the process exits
description: Which exits send a final report and which lose the last counts, how to get a report on SIGTERM, how long the exit waits, and how to turn the report off.
order: 65
---

The agent sends its counts on a timer, once a minute by default. When the process ends, it sends one last report with whatever has been counted since. Whether that works depends on how the process ends, and a Go service often ends in a way that skips it: a SIGTERM that nothing handles kills the process on the spot.

If your service gets a SIGTERM on every deploy, [handle it](#get-a-report-on-sigterm). Otherwise you lose the last counts of every instance, and code that ran only in that time, such as your shutdown code, reads as not hit.

## Exits that send a report

The agent sends the final report when `main` returns, or when something calls `os.Exit`, as `log.Fatal` does. A [test binary](test-runs) sends one too.

It holds the counts that changed since the last report, and the description of your code if that hasn't been sent yet. The agent sends it once, without retries.

If no report from the whole run was accepted, the agent prints a warning with the reason, so a short job with a wrong key or address doesn't fail in silence. The exit status stays the same:

```text
otherlode: warning: no report from this run was accepted; the final one failed: unexpected status 401 from https://ingest.otherlode.dev/v1/otherlode/manifest: unauthorized
```

[Troubleshooting](troubleshooting#nothing-reaches-otherlode-or-the-collector) lists the reasons. `had no answer within 5s` in place of `failed` means that something accepted the connection and never answered. If an earlier report was accepted and only the final one fails, the agent prints nothing.

## Exits that send no report

- A signal that kills the process: SIGKILL, or a SIGTERM that your app doesn't handle.
- A panic that nothing recovers.
- A fatal runtime error, such as a concurrent map write.
- `syscall.Exit`.
- C `exit()` from cgo code.

You lose the counts since the last report, and Otherlode shows the run as not ended cleanly.

## Get a report on SIGTERM

Handle the signal and return from `main`:

```go
func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	srv := &http.Server{Addr: ":8080"}
	failed := make(chan error, 1)
	go func() { failed <- srv.ListenAndServe() }()

	select {
	case err := <-failed:
		log.Fatal(err)
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	srv.Shutdown(shutdownCtx)
}
```

`os.Interrupt` is Ctrl-C, so you get the report on your own machine too. If the server can't start, for example because its port is taken, `log.Fatal` ends the process, so you notice. An app that stayed up without serving would keep reporting every handler as never hit.

The report goes after your shutdown code, so it includes what that ran. The agent never handles a signal itself, so it doesn't change how your app reacts to one.

To check it, start the app, run `kill -TERM <pid>` or press Ctrl-C, and see that it exits with status 0.

Two things can still kill the process before the report has gone:

- **The grace period of your orchestrator.** Your shutdown code and up to 5 seconds for the report have to fit in it.
- **A second signal.** Once `stop()` has run, the next SIGTERM or Ctrl-C kills the process, unless something else in it still handles the signal.

## How long the exit waits

At most 5 seconds, and usually milliseconds. That is also true when nothing listens at the export URL and the connection is refused. A process that hasn't sent its description yet takes longer: an app with 11,800 counters sent 8 MB at exit, which took about 250 ms. The full 5 seconds pass only when the receiver accepts the connection and never answers.

Your goroutines keep running while the exit waits, and that can matter:

- A goroutine that uses something `main` has already closed, such as a channel, can panic. The process then prints the panic, exits with status 2 and loses the report. Without the agent it would have exited with 0.
- A goroutine that calls `os.Exit` or `log.Fatal` can change the exit status.
- Output from a goroutine can appear that you wouldn't have seen before.

## Turn the final report off

Set `OTHERLODE_FINAL_REPORT_ENABLED=false`. The exit then waits for nothing, and you lose the counts since the last report.

This makes sense for a command that runs often and briefly, such as a health check. Otherwise each run sends the full description of your code and shows up in Otherlode as a run that ended cleanly. `--help` and a failed start do the same.

It can also help with a test that leaks a goroutine, which can fail under `otherlode-go test` and pass under `go test`, because the goroutine gets more time to run. The test can still fail now and then without the wait, as it can under `go test`. A test run that is shorter than the flush interval then reports nothing.

## A build that cannot send it

To send the report, the build has to change Go's `internal/runtime/exithook` package. It can do that for Go 1.26 and Go 1.27. It can't when the build covers every package, as `-coverpkg=all` does, or when a Go release has changed that package. The binary then works without the final report, still sends its counts on the timer, and the build warns:

```text
otherlode-go: warning: example.com/shop/cmd/orders sends no final report when it exits, so it loses the counts made since its last flush: internal/runtime/exithook hooks.go is not among the files the compiler received
```

For a newer Go release, the reason is `otherlode-go has read no internal/runtime/exithook source for go1.28`, and you need a release of `otherlode-go` that supports it.
