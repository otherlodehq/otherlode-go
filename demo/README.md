# Demo

A small shop service that serves three routes, requests two of them and exits.
From the repository root, build the tool and the demo, then run it against a collector on `localhost:4319` with the collector's token:

    go build -o /tmp/otherlode-go ./cmd/otherlode-go
    cd demo && OTHERLODE_INCLUDE_PACKAGES=example.com/demo /tmp/otherlode-go build -o /tmp/demo-app .
    OTHERLODE_EXPORT_URL=http://localhost:4319 OTHERLODE_AUTH_TOKEN=<the collector's token> OTHERLODE_FLUSH_INTERVAL_SECONDS=1 /tmp/demo-app

The order route runs one of each kind of branch site. Each has an outcome the demo never takes, apart from one loop that shows a body that ran:

- an `if` whose bulk-discount side never runs, in `shop.Total`;
- a `switch` on the region with an `eu` case that never runs, and a type switch with a `string` case that never matches;
- a `select` with a ready order and a `closed` clause that never runs;
- a loop over an empty coupon list whose body never runs, and a loop over the order lines whose body does;
- an error check that only returns the error, whose error side never runs.

The `shop` package also holds two files that `stringer` generated, `tier_string.go` and `channel_string.go`.
The order route prints a `Tier`, so its `String` runs.
`Channel.String` is never called.
The agent marks both as functions in a generated file, so Otherlode never lists the unused one as never hit.
To write them again, run `go generate ./shop` in `demo`.

`Catalog.Pick` takes a `*rand.Rand` from `math/rand/v2` and is never called.
The package's path ends in `v2` and its name is `rand`, so Otherlode shows the signature as `Pick(r *rand.Rand) string`.

Beside the agent, the demo requires four modules, each replaced by a directory under `deps`:

- `example.com/textfmt`, which the catalog route calls, so it reads as used;
- `example.com/ledger`, which only the refund route calls, so it reads as unreached;
- `example.com/units`, which only `ledger` imports, so it reads as unreferenced;
- `example.com/wire`, which only `NewClient` in the generated file `shop/client_gen.go` calls, so it reads as without evidence, with its site marked generated.

The demo waits two flush intervals and three seconds before it exits, so it takes about five seconds with the interval at 1.
It sends a final report when `main` returns, and a failed final send prints nothing, so check the service in Otherlode once it ends.

The `shop` package holds test files that reach code the production run never calls: an internal test file, an external test package, a closure in a test, an example, a benchmark, a fuzz target, a `TestMain` and a method on a type a test file declares.
The production run reports as the service `demo`, so run the tests as a test run of that service, from `demo`:

    OTHERLODE_INCLUDE_PACKAGES=example.com/demo OTHERLODE_SERVICE_NAME=demo OTHERLODE_EXPORT_URL=http://localhost:4319 OTHERLODE_AUTH_TOKEN=<the collector's token> OTHERLODE_FLUSH_INTERVAL_SECONDS=1 /tmp/otherlode-go test -count=1 ./...
