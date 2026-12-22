# Demo

A small shop service with something to show for most of what Otherlode reports. It serves three routes, requests two of them and exits.

## Run it

You need a collector on `localhost:4319` and its token. From the repository root:

    go build -o /tmp/otherlode-go ./cmd/otherlode-go
    cd demo && OTHERLODE_INCLUDE_PACKAGES=example.com/demo /tmp/otherlode-go build -o /tmp/demo-app .
    OTHERLODE_EXPORT_URL=http://localhost:4319 OTHERLODE_AUTH_TOKEN=<the collector's token> OTHERLODE_FLUSH_INTERVAL_SECONDS=1 /tmp/demo-app

The demo waits for two flush intervals and three seconds before it exits, so this takes about five seconds. Then look for the service `demo` in Otherlode. A final report that fails prints nothing, so an empty terminal doesn't prove that the data arrived.

To add test callers, run the tests as a test run of the same service, from `demo`:

    OTHERLODE_INCLUDE_PACKAGES=example.com/demo OTHERLODE_SERVICE_NAME=demo OTHERLODE_EXPORT_URL=http://localhost:4319 OTHERLODE_AUTH_TOKEN=<the collector's token> OTHERLODE_FLUSH_INTERVAL_SECONDS=1 /tmp/otherlode-go test -count=1 ./...

## What to look for

**Endpoints.** `/catalog` and `/order` get requests. `/refund` never does.

**Branches.** The order route runs one of each kind of branch site, and each has an outcome that never runs:

- an `if` for a bulk discount, in `shop.Total`;
- a `switch` on the region with an unused `eu` case, and a type switch with an unused `string` case;
- a `select` with an unused `closed` case;
- a loop over an empty coupon list, next to a loop over the order lines that does run;
- an error check that only returns the error, which Otherlode treats as routine.

**Generated code.** `stringer` wrote `tier_string.go` and `channel_string.go` in the `shop` package. `Tier.String` runs and `Channel.String` never does, but Otherlode doesn't list it as never hit, because the file is generated. To write the files again, run `go generate ./shop` in `demo`.

**Signatures.** `Catalog.Pick`, which is never called, takes a `*rand.Rand` from `math/rand/v2`. Otherlode shows it as `Pick(r *rand.Rand) string`, with the package's name in place of the `v2` that its path ends in.

**Dependencies.** The demo requires four modules besides the agent, each replaced by a directory under `deps`:

| Module | Used by | Status |
|---|---|---|
| `example.com/textfmt` | The catalog route | Used |
| `example.com/ledger` | Only the refund route | Unreached |
| `example.com/units` | Only `ledger` | Unreferenced |
| `example.com/wire` | Only `NewClient`, in the generated file `shop/client_gen.go` | Without evidence |

**Test callers.** The tests of the `shop` package reach code that the production run never calls. They cover an internal test file, an external test package, a closure in a test, an example, a benchmark, a fuzz target, a `TestMain` and a method on a type that a test file declares.
