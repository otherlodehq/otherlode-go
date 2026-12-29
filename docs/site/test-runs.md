---
title: Test runs
description: How to report your Go tests to Otherlode as test runs, tie them to a production service, and avoid the cases where a test binary reports nothing.
order: 70
---

If you report your tests to Otherlode, an [unreached cluster](/docs/server/unreached-clusters#test-callers) names the tests that call it. That tells you which code only your tests keep in use, and which tests to delete with it. For a cluster to read "called only by tests", your production build also has to [record its call edges](call-graph#marking-call-edges-as-recorded). A test run is marked as one, so it never makes code count as used in production.

To check counts inside a test instead, use the [testkit](testkit).

## Make a test binary report

Import the runtime in one `_test.go` file of each package whose tests should report:

```go
package shop

import _ "go.otherlode.dev/go/otherlode"
```

Then run the tests through `otherlode-go`, under the name of your production service:

```sh
OTHERLODE_INCLUDE_PACKAGES=example.com/shop \
OTHERLODE_SERVICE_NAME=shop \
OTHERLODE_EXPORT_URL=https://ingest.otherlode.dev \
OTHERLODE_AUTH_TOKEN=<ingest key> \
go tool otherlode-go test -count=1 ./...
```

- **The service name** ties the tests to the service. Without it each package reports as a service of its own, such as `shop.test`, and Otherlode can't match its tests to your production code.
- **`-count=1`** makes the tests run every time. A cached result reports nothing, because go doesn't run the binary.
- **With `-mod=vendor`**, run `go mod vendor` after you add the import.

If a package has no import, its tests still run, and the build says that they won't report:

```text
otherlode-go: warning: example.com/shop.test links packages inside the include rules but does not import go.otherlode.dev/go/otherlode, so it reports nothing
```

`otherlode-go test -c` works too, and you can run the binary yourself under any name.

## What the agent decides for a test binary

Any binary that `go test` builds is a test binary. These settings work differently in one:

| Setting | In a test binary |
|---|---|
| Test run | Always on. `OTHERLODE_TEST_RUN=false` is ignored |
| Environment | `test`, unless you set one |
| Service name | The package's last path element and `.test`, such as `shop.test`, unless you set one |
| Instance ID | The import path of the tested package, such as `example.com/shop`. If you set `OTHERLODE_SERVICE_INSTANCE_ID`, the path is added to it, as in `ci-7/example.com/shop` |

So the packages of one `go test ./...` are separate instances. If your instance ID and the path are longer than 1,024 bytes together, the agent warns and uses the path alone. If a test starts its own binary again, that process is another run of the same instance.

## Test files

The agent counts the functions in your `_test.go` files: tests, examples, benchmarks, fuzz targets, `TestMain` and helpers. It records what they refer to by the [same rules](call-graph#what-makes-an-edge) as in production code, and that is how Otherlode knows which test calls what. It doesn't count branches in them. In a benchmark, each call to a function in a test file costs one increment.

An include rule for a package covers its tests, whether they are in the package itself or in `shop_test`.

Some tests don't show up as callers:

- One that calls through a variable set in `export_test.go`, such as `var Helper = helper`.
- One in a generated file, such as a mock.
- A method that a test file declares on a production type, since it counts as part of that type.

### Test files the agent skips

The agent can't count a test file that starts with a `//line` directive naming a `.go` file, that uses a name starting with `otherlode_`, or whose file name has a line break in it. The tests still run, and the file is listed as skipped with the reason. In an external test package such as `shop_test`, one file like this means that the whole test package is skipped.

If a test file inside the package itself declares a package-level name that the agent uses, such as `otherlode_m`, the build fails.

## What the agent sends when the test process exits

Most tests finish before the first scheduled report, so a test binary relies on the [final report](exit). It is sent when the tests pass or fail, and also when a test or `TestMain` calls `os.Exit`.

You lose the counts since the last report when:

- A test panics or runs into `-timeout`.
- `os.Exit` is called inside a `synctest` bubble.
- You turned the final report off. A test run shorter than the flush interval then reports nothing.
- The build couldn't add the report, as with `-coverpkg=all`. It then warns:

  ```text
  otherlode-go: warning: example.com/shop.test sends no final report when it exits, so a test run shorter than the flush interval reports nothing
  ```

  [A build that cannot send it](exit#a-build-that-cannot-send-it) says when that happens.

The report can keep the process alive for [up to 5 seconds](exit#how-long-the-exit-waits), and goroutines that your tests left behind keep running in that time. So a test that leaks one can fail here and pass under `go test`, for example when the goroutine calls `t.Log` after its test has ended. Fix the leak, or [turn the final report off](exit#turn-the-final-report-off).

## Fuzz workers

`go test -fuzz` starts worker processes, and those report nothing. The process that coordinates them reports as usual.

## Output

With no `OTHERLODE_EXPORT_URL`, a test binary doesn't complain that it can't deliver, so your test output stays clean when nobody is listening. With one, it warns about failed reports as a production binary does. go hides what a passing package prints, so add `-v` to see the warning.

Other warnings do appear, such as one about a setting that the agent can't use, or an endpoint module that switched itself off. If a test compares the output of a child process byte for byte, these can make it fail.

A test binary that you build with plain `go test` reports nothing. It prints no error about that, but it does still warn about a bad setting.
