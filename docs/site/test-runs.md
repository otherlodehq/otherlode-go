---
title: Test runs
description: How a Go test binary reports to Otherlode, what its instance ID and service name are, and what the agent sends when the test process exits.
order: 70
---

A test binary built with `otherlode-go test` reports as a test run. Each tested package is a service of its own, and the counts of its tests never mix with a production service's. This page covers the binary's settings, its final report at exit, and the cases that report nothing.

## Make a test binary report

A test binary reports only when it links the agent's runtime. The agent doesn't add the runtime to a test binary, so import it in one `_test.go` file of the package:

```go
package shop

import _ "go.otherlode.dev/go/otherlode"
```

Your module must require `go.otherlode.dev/go`, as it does for a production build. With `-mod=vendor`, run `go mod vendor` after you add the import, so `vendor/go.otherlode.dev/go/otherlode` exists.

Without the import, `otherlode-go` warns when it links the test binary and the binary reports nothing:

```text
otherlode-go: warning: example.com/shop/shop.test links packages inside the include rules but does not import go.otherlode.dev/go/otherlode, so it reports nothing
```

Run the tests with `otherlode-go test` and your include rules:

```sh
OTHERLODE_INCLUDE_PACKAGES=example.com/shop otherlode-go test -count=1 ./shop
```

You can also build the binary and run it yourself. The output name decides nothing, so `-o shop.bin` and `-o shop.test` are the same:

```sh
OTHERLODE_INCLUDE_PACKAGES=example.com/shop otherlode-go test -c -o shop.bin ./shop
./shop.bin
```

A cached result sends nothing, because the go command doesn't run the binary. A scheduled test run passes `-count=1`, so each run executes and reports.

## What the agent decides for a test binary

`otherlode-go` marks a binary as a test binary when its main package is the one the go command generates for `go test`. A `go build -o app.test` of your own main is a production binary.

| Setting | In a test binary |
|---|---|
| Test run | Always on. `OTHERLODE_TEST_RUN=false` is ignored. |
| Environment | `test`, unless you set `OTHERLODE_ENVIRONMENT`. |
| Service name | The name a production binary gets, which for a test binary is the package's last path element plus `.test`, such as `shop.test`. Set `OTHERLODE_SERVICE_NAME` to name it yourself. |
| Instance ID | The tested package's import path, such as `example.com/shop`. |

`OTHERLODE_SERVICE_INSTANCE_ID` doesn't replace the import path. The agent appends `/` and the import path to the value you set, so `ci-7` becomes `ci-7/example.com/shop`. The packages of one `go test ./...` never share an instance. If the value and the path together exceed 1,024 bytes, the agent warns and uses the import path alone.

A test that starts its own binary again, such as a helper process, starts a second process with the same instance ID. The agent counts it as a run of its own.

## What the agent sends when the test process exits

A test usually ends before the first flush, which happens within the flush interval (60 seconds by default). So a test binary sends a final report when the process exits. It covers a passing run, `t.FailNow`, `os.Exit` inside a test and a `TestMain` that calls `os.Exit` itself.

The final report is the manifest if it hasn't gone yet, then the counts that changed, then an empty batch marked `final_flush`. That batch carries `flush_complete` when every earlier payload was confirmed. The agent tries each payload once and stops at the first failure.

- The exit waits at most 10 seconds for the whole report.
- With nothing listening on the export URL, the connection is refused and the exit adds no time.
- With an endpoint that accepts connections and never answers, the exit takes 10 seconds longer.
- The agent prints nothing at exit and never changes the exit code.

A panic and a `-timeout` expiry don't run the exit report. Their counts since the last flush are lost, and the run reads as not ended cleanly.

The final report needs `otherlode-go` to read the Go release's `internal/runtime/exithook` package, which it does for Go 1.26 and Go 1.27. On another release the binary links and runs without the final report, and the link prints a warning that starts like this:

```text
otherlode-go: warning: example.com/shop/shop.test sends no final flush when it exits, so a test run shorter than the flush interval reports nothing
```

The periodic flush still runs. Update `otherlode-go` to a release that reads your Go release.

## Fuzz workers

`go test -fuzz` starts worker processes from the test binary. A worker reports nothing. The process that coordinates the fuzzing reports its own run.

## Output

Under the default settings the agent adds nothing to a test process's output. A test that compares the output of a child process byte for byte sees the same bytes with and without the agent.
