---
status: accepted, amends ADR 0022
---

# A production binary sends a final report when it exits

Decided on 2026-12-15 in the chunk 10 grilling. The advisor approved it in Luke's place; the choices marked *revisit* wait for his look in `GO-STATUS.md`.

ADR 0022 registered the exit hook in test binaries only and deferred production until SIGTERM handling was decided. A production binary sends its counts on a jittered timer. Without a final report it loses the hits made since its last flush, and a process that ends before its first flush sends nothing.

## Evidence

Two spikes ran on go1.26.12 and go1.27.5.

The first compared three mechanisms with plain Go in 26 signal cases:

- M1 flushed on SIGTERM and re-raised it;
- M2 subscribed to SIGTERM and counted the app's own handlers;
- M3 registered the exit hook in production and handled no signal.

M1 killed apps that handle SIGTERM in mid-cleanup, and it flushed before their shutdown code ran. M2 raced an app's early `stop()`: 4 or 5 runs in 20 died by the signal. Against a hanging endpoint it turned death by signal into exit 0. M3 kept status and output identical to plain Go in every case.

The second spike measured what M3 costs:

- **The window.** Plain Go stops every goroutine when `main` returns. Under M3, goroutines run while the report is sent. The test used a goroutine that acts every 1 ms. When that goroutine sent on a channel `main` had closed, or used an object `main` had closed, the process exited 2 with a panic trace where plain Go exits 0:
  - 20 runs of 20 with the endpoint answering;
  - 7 to 9 of 20 with it refused.
- **The collector.** It has 11,800 probes. Exiting before its first flush, it sent an 8.3 MB manifest at exit and took about 250 ms longer. With a handled SIGTERM after 5 s it took 160 to 190 ms longer. Status and output matched plain Go.
- **The agent off.** An off agent added no time and no window.

## The rule

- **Every binary registers the hook.** A production binary registers the woven exit hook from the runtime's start, as a test binary does. When `main` returns or the app calls `os.Exit`, the runtime sends the final report: the manifest if it has not gone, the counts that changed, and a closing batch marked `final_flush`.
- **No signal handling.** The agent registers for no signal. A process that dies by a signal runs no exit hook and sends no final report *(revisit)*. To get one, an app handles SIGTERM and returns from `main`.
- **The cap is 5 seconds for every binary** *(revisit)*. It replaces ADR 0022's 10 seconds. The send tries once, with no retry, as before.
- **`OTHERLODE_FINAL_FLUSH`** *(revisit)*. With `false`, no binary registers the hook, so the exit runs as without the agent. Any other value except `true` warns and leaves it `true`. The default is `true`.
- **The final report prints nothing** in production or in tests, whether it is delivered or not.
- **The link warns about a stamped exit seam for every main package**, not only for a test binary, since a production binary registers the hook too.

## Considered options

- **M1: flush on SIGTERM, then re-raise.** Rejected: it kills an app that handles SIGTERM before its cleanup ends, and it sends the report before the app's shutdown code runs.
- **M2: subscribe to SIGTERM and count the app's handlers.** Rejected: the count races an app's early `stop()`, and a slow endpoint changes the exit status.
- **A hidden registration in `os/signal`.** Not spiked. It needs edits to the bodies of `Notify`, `cancel` and `process`, which differ between releases. It would still need this exit hook for exits that come through `main`.
- **Keep the 10 second cap.** Rejected: a healthy endpoint answers well under 1 second, and the longer cap doubles the window against a failing one.
- **No off switch.** Rejected: an app whose goroutines race its exit would have no remedy but to turn the agent off.

## Consequences

- **The exit window breaks an invariant.** An application with the agent no longer runs exactly as it does without it. Its goroutines run for up to the cap after `main` returns or `os.Exit` is called. Where they use what `main` closed, a process can panic and exit 2 where plain Go exits 0. Their output during the wait appears. A goroutine that calls `os.Exit` during the wait spins a CPU until it ends, and its status won 17 times in 1000. A goroutine's panic during the wait loses the report.
- **This amends ADR 0022's Consequences.** Test binaries have had this window since chunk 8. A test that leaks a goroutine can fail under `otherlode-go test` where plain `go test` passes: a goroutine calling `t.Log` after its test ended failed 11 to 13 runs in 20 with the export URL unset, and 20 of 20 with the endpoint answering. `OTHERLODE_FINAL_FLUSH=false` removes the wait, at the cost of a test run shorter than the flush interval reporting nothing. The leaked goroutine still races the end of the process: with the setting off, the `t.Log` case failed 2 runs in 10, and plain `go test` failed 3 in 60.
- **Short runs arrive.** A binary that exits before its first flush sends the full manifest and makes a run that ended cleanly. Examples are a startup failure, `--help`, a health check subcommand and a crash loop. A command run often should set `OTHERLODE_FINAL_FLUSH=false`.
- **A service with no SIGTERM handler ends uncleanly on every deploy.** Its run reads as not ended cleanly. The hits since its last periodic flush read as never hit, as for a Java process killed with SIGKILL.
- **The exit takes longer.** It takes milliseconds when the endpoint answers or refuses, longer for a large first manifest, and up to 5 seconds when the endpoint hangs.
- **The dev stack's Go demo returns from `main`,** so its runs end cleanly.

## Accepted

- `syscall.Exit`, an unrecovered panic, a fatal runtime error and C `exit()` from cgo run no exit hook, so they send no final report.
- A binary whose exit seam is a stamp sends no final report. The link warns.

## Amended on 2026-12-18: the revisit items, ruled

A Fable agent ruled on the items this record marked *revisit*, at Luke's delegation, after a check of each against the code.

- **The setting is `OTHERLODE_FINAL_REPORT_ENABLED`**, default `true`, for production and test binaries alike. It replaces `OTHERLODE_FINAL_FLUSH`, and the old name is not read. A switch that turns a feature on or off ends in `_ENABLED` in both agents, as `OTHERLODE_ENABLED` and `OTHERLODE_STATIC_BASELINE_ENABLED` do, and "final flush" names only the closing batch, while this switch removes the whole exit send.
- **The final report stays on by default.** Off would lose the last interval's hits and every run shorter than the flush interval. The agent's invariant now reads "apart from counting and the end of the process": while the final report is sent, for at most 5 seconds, the process stays alive and its goroutines keep running. This covers `os.Exit` and `log.Fatal` as well as a return from `main`.
- **The cap stays 5 seconds.**
- **No minimum lifetime.** A short process sends its final report. A cutoff would leave a short job silently absent, and code a long-lived instance declares would read never hit. Compression is no remedy for the size: the collector's ingest refuses any `Content-Encoding` but `identity`. Bytes and run counts from short runs are to be measured once an adopter exists.
- **A signal still sends no final report, pending a spike.** It is the one way live code can read never hit under default settings: a service with no SIGTERM handler loses the hits since its last flush on every deploy. A spike before v0.1.0 tries a weave of `os/signal`: at delivery, under the package's own lock, it sends the final report only when no handler of the app wants SIGTERM, then dies through the runtime's own signal path. It ships only if every one of the 26 signal cases matches plain Go in status and output, apart from the delay. Any difference parks it, and this gap stays accepted for v0.1.0.

## Amended on 2026-12-19: the signal spike fired its kill rule

The spike the amendment above set out ran on go1.26.12 and go1.27.5 in 44 cases, each against plain Go, 5 runs a case and 100 for races. The first spike's 26 cases were not kept, so this matrix was rebuilt to cover them and the cases Fable added. It wove `os/signal` by a patched copy of each Go root, held a hidden SIGTERM registration outside the handler map, and at delivery sent the final report when no app handler wanted SIGTERM, then died through the runtime's own signal path.

- **What matched.** Every case without a goroutine that acts during the wait: no handler, with the collector answering, hanging or refusing; handlers that exit, re-raise, stop or reset; `Ignore` and `Ignored`; a second SIGTERM; an early `Stop` racing delivery; PID 1; c-archive and c-shared. The final report arrived with its closing batch.
- **What did not, so the kill rule fires.** The process stays alive while the report is sent, so the app's goroutines run on:
  - a goroutine that panics or calls `syscall.Exit` during the wait sets exit 2 or 5 where plain Go dies by SIGTERM;
  - output from goroutines during the wait appears where plain Go prints none;
  - an app whose `Stop` races a SIGTERM from another goroutine died by the signal in 66 to 71% of runs against 27 to 30% for plain Go;
  - goroutine dumps gain the `os/signal` receive goroutine.
  The cause is the mechanism, not the prototype, so no revision of it passes.
- **The rule.** The signal gap is accepted for v0.1.0. A process that dies by a signal sends no final report, as the rule above says, and an app that wants one handles SIGTERM and returns from `main`. The docs say so.
- **Facts the spike found.**
  - `Notify` and `cancel` differ between go1.26 and go1.27; `Ignore`, `Reset`, `Stop` and `process` do not.
  - Plain Go dies by a SIGTERM its parent ignored, and `Ignored` answers false. Only SIGHUP and SIGINT keep an inherited ignore.
  - At PID 1, plain Go exits 2 on go1.26 and dies by SIGTERM (status 143) on go1.27.
  - Under the agent as it ships, a SIGTERM that arrives during the exit wait kills a process that plain Go would have ended with its own exit code. That is the exit window this record accepts.

