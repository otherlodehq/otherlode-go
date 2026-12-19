---
title: Test runs
description: How a Go test binary reports to Otherlode, what its instance ID and service name are, and what the agent sends when the test process exits.
order: 70
---

A test binary built with `otherlode-go test` reports as a test run, with the tested package's import path as its instance ID, so its test counts never mix with a production service's. This page covers the binary's settings, its final report at exit and the cases that report nothing.

## Make a test binary report

A test binary reports only when it links the agent's runtime. The agent doesn't add the runtime to a test binary, so import it in one `_test.go` file of the package:

```go
package shop

import _ "go.otherlode.dev/go/otherlode"
```

Your module must require `go.otherlode.dev/go`, as it does for a production build. With `-mod=vendor`, run `go mod vendor` after you add the import, so `vendor/go.otherlode.dev/go/otherlode` exists.

Without the import, `otherlode-go` warns when it links the test binary and the binary reports nothing:

```text
otherlode-go: warning: example.com/shop.test links packages inside the include rules but does not import go.otherlode.dev/go/otherlode, so it reports nothing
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

A cached result sends nothing, because the go command doesn't run the binary. Pass `-count=1` in a scheduled run, so each run executes and reports.

A test that imports [`otherlodetest`](testkit) links the runtime without the blank import. From the attach on, the binary sends nothing to `OTHERLODE_EXPORT_URL`. A payload sent before the attach still reaches it, and that run never sends its final report.

## What the agent decides for a test binary

`otherlode-go` marks a binary as a test binary when its main package is the one the go command generates for `go test`. A `go build -o app.test` of your own main is a production binary.

| Setting | In a test binary |
|---|---|
| Test run | Always on. `OTHERLODE_TEST_RUN=false` is ignored. |
| Environment | `test`, unless you set an environment with `OTHERLODE_ENVIRONMENT` or in `OTEL_RESOURCE_ATTRIBUTES`. |
| Service name | The name a production binary gets, which for a test binary is the package's last path element plus `.test`, such as `shop.test`. Set `OTHERLODE_SERVICE_NAME` to name it yourself. |
| Instance ID | The tested package's import path, such as `example.com/shop`. |

`OTHERLODE_SERVICE_INSTANCE_ID` doesn't replace the import path. The agent appends `/` and the import path to the value you set, so `ci-7` becomes `ci-7/example.com/shop`. The packages of one `go test ./...` never share an instance. If the value and the path together exceed 1,024 bytes, the agent warns and uses the import path alone.

A test that starts its own binary again, such as a helper process, starts a second process with the same instance ID. The agent counts it as a run of its own.

## Test files

`otherlode-go` weaves the `_test.go` files of every package your include rules select, so a test, an example, a benchmark, a fuzz target and `TestMain` each get an entry probe and send call edges, by the same [rules as production code](call-graph). A test that passes a value as an interface, such as a handler to `httptest.NewServer(h)`, is named as a caller of the exported methods of the value's type, as [values converted to an interface](call-graph#values-converted-to-an-interface) describes. Test files get no branch sites. Production files of the same package are woven as in any other build.

A rule that selects a package selects its external test package too. The rule `example.com/shop` covers `example.com/shop_test` and covers no sibling such as `example.com/shopx`.

A test caller reaches a production service only when the test run reports as that service. The default service name of a test binary is `shop.test`, a service of its own, so set the name of the production service:

```sh
OTHERLODE_INCLUDE_PACKAGES=example.com/shop OTHERLODE_SERVICE_NAME=shop otherlode-go test -count=1 ./shop
```

What the edges from test files leave out:

- A call through a variable that `export_test.go` sets, such as `var Helper = helper`, names no test caller.
- A generated test file, such as a mock, names none, since its probes are marked generated.
- A method that a test file declares on a production type is reported as a probe of that type's class, so it is never a test caller.
- A benchmark of a function that a test file declares pays one counter increment per call.

The manifest of a test binary grows by the probes and edges of its test files.

### Test files the agent skips

The agent skips a test file whose name holds a line break, that starts with a `//line` directive naming a `.go` file, or that uses an identifier starting with `otherlode_`. Apart from the one case below, the tests run as they do without the agent, and the skip is reported under the test file's class, such as `example.com/shop/lined_test.go`, with the reason.

- In an internal test file, the agent skips that file only. The rest of the package stays woven. An internal test file that declares a name the agent generates at package level, such as `otherlode_m`, still fails the build, since the agent declares that name in the same package.
- In an external test package, the agent skips every file of the package. Each file is reported with the reason, or with "not woven" and the name of the file that caused the skip.

## What the agent sends when the test process exits

The first flush runs at a random moment within the flush interval (60 seconds by default), so a short test can end before it. A test binary therefore sends a final report when the process exits. It covers a passing run, `t.FailNow`, `os.Exit` inside a test and a `TestMain` that calls `os.Exit` itself. It doesn't cover `os.Exit` inside a `synctest` bubble, which sends nothing.

The final report is the manifest if it hasn't gone yet, then the counts that changed, then an empty batch marked `final_flush`. That batch carries `flush_complete` when every earlier payload was confirmed. The agent tries each payload once and stops at the first failure.

- The exit waits at most 5 seconds for the whole report.
- With nothing listening on the export URL, the connection is refused and the exit adds no time, even when a scheduled flush is retrying at that moment. The exit stops that flush and sends the report once.
- With an endpoint that accepts connections and never answers, the exit takes 5 seconds longer.
- The agent prints nothing at exit.

Goroutines your tests started keep running during the wait. A test that leaks a goroutine can fail under `otherlode-go test` where plain `go test` passes, for example a goroutine that calls `t.Log` after its test ended. Set `OTHERLODE_FINAL_REPORT_ENABLED=false` to remove the wait. A test run shorter than the flush interval then reports nothing. The leaked goroutine still races the end of the process, so the test can still fail on some runs, as it can under plain `go test`. [What the agent sends when the process exits](exit) covers the wait, the exits that send no report and the setting.

A panic and a `-timeout` expiry don't run the exit report. Their counts since the last flush are lost.

The exit report needs `otherlode-go` to read the Go release's `internal/runtime/exithook` package, which it does for Go 1.26 and Go 1.27. It also needs that package to reach the compiler unchanged. A build that covers every package, such as `go test -coverpkg=all`, rewrites it, and so does a changed Go release. The binary then links and runs without the exit report, and the link prints a warning that starts like this:

```text
otherlode-go: warning: example.com/shop.test sends no final report when it exits, so a test run shorter than the flush interval reports nothing
```

The scheduled flush still runs. For a release `otherlode-go` doesn't read, update `otherlode-go`.

## Fuzz workers

`go test -fuzz` starts worker processes from the test binary. A worker reports nothing. The process that coordinates the fuzzing reports its own run.

## Output

With `OTHERLODE_EXPORT_URL` unset, a test binary prints no delivery warning. A scheduled flush that can't deliver stays silent, so the output of a test that runs its own children matches a run without the agent. With the variable set, a flush that can't deliver prints a warning, as it does in a production binary. The exit report never prints.

The agent still prints what isn't about delivery:

- A setting it rejects or questions, such as `OTHERLODE_AUTH_TOKEN` set with no `OTHERLODE_EXPORT_URL`:

  ```text
  otherlode: warning: OTHERLODE_AUTH_TOKEN is set but OTHERLODE_EXPORT_URL is not, so the token goes to the default http://localhost:4319
  ```

- A warning about what it can't count. A `-coverpkg=all` test binary prints this when its first scheduled flush runs:

  ```text
  otherlode: warning: endpoint module net-http disabled itself: net/http server.go, pattern.go and csrf.go are not among the files the compiler received
  ```

A test that compares a child's output byte for byte sees the same bytes with and without the agent only when none of these apply.

A test binary built with plain `go test`, without `otherlode-go`, stays off. It sends no exit report and prints no delivery warning, but it reads its settings first, so a rejected setting still prints its warning.
