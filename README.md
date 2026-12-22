# otherlode-go

Otherlode for Go counts which functions, branches and endpoints of a Go
app run in production, so you can find the ones that never do. It sends
the counts to Otherlode, straight or through the
[collector](https://otherlode.dev/source/collector). It has no release yet.

It has two parts in one module, `go.otherlode.dev/go`:

- `cmd/otherlode-go` is the build tool. You run it in place of `go build`,
  and it adds a counter to each function and branch of the packages you
  include before the compiler reads them.
- `otherlode` is the runtime package that your `main` imports. It sends the
  counts on a timer, and once more as the process exits.

The module needs Go 1.26 or 1.27 and imports only the standard library.

## Docs

The customer docs are in [`docs/site`](docs/site). Start with
[`build.md`](docs/site/build.md). The decisions behind the design are in
[`docs/adr`](docs/adr).

## Tests

```sh
gofmt -l .
go vet ./...
go test ./...
(cd wiretest && go test ./...)
(cd demo && go test ./...)
```

`wiretest` and `demo` are modules of their own, so `go test ./...` leaves
them out. The full suite builds and runs many small apps with the tool,
and takes about 100 minutes for each Go release. The fast set that runs
on every push is in `.gitlab-ci.yml`.

## Licence

Licensed under the Apache License, Version 2.0. See [LICENSE](LICENSE).
