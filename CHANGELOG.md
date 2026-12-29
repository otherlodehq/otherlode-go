# Changelog

This file records every notable change to otherlode-go, in the
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) format.

The release pipeline requires a `## [X.Y.Z]` section with a body for each release.
Keep link reference definitions (`[0.1.0]: https://...`) at the bottom of the file, because the first one
ends the section that the pipeline reads.

## [Unreleased]

## [0.1.3] - 2026-12-29

### Added

- **A warning at exit when no report from the run was accepted.** A short job with a wrong key or address printed nothing. The warning gives the reason. The exit status and the 5-second limit stay the same.

### Changed

- **`otherlode-go` with a command it doesn't have, such as `run`, or a flag before the command, prints its usage.** It failed with a message about `-toolexec`.

## [0.1.2] - 2026-12-29

### Added

- **A warning for an include path that matches no package.** The build names the path, so a typo in one of several no longer goes unseen.

### Changed

- **`otherlode-go test ./...` passes with a command that doesn't import the runtime.** It failed on every such command. `otherlode-go build` still refuses one, unless you exclude its package.
- **A refused report says why.** The warning ends with the receiver's reason, such as `this route needs an ingest key`.
- **A service or environment that Otherlode doesn't track says so.** The agent prints what is not tracked, why, and a link to the page that says how to free a place, at most once an hour. It printed only a code, on every send.

## [0.1.1] - 2026-12-28

### Fixed

- **Apps that vendor their dependencies build.** `go tool otherlode-go` built from a `vendor/` directory reported itself as a development build and refused every app.

## [0.1.0] - 2026-12-23

### Added

- **The build tool and the runtime.** `otherlode-go build` and `otherlode-go test` build your app with a counter on each function and branch of the packages your include rules name. The runtime package sends the counts to Otherlode or a collector on a timer. It supports Go 1.26 and Go 1.27. [Build your app with the agent](docs/site/build.md) shows the steps.
- **Branches.** `if`, `switch`, `select` and loop sites, with their conditions. An error check that only passes the error up is marked as routine. Code in a generated file is woven and marked.
- **Endpoints.** The routes of `net/http`, gin, echo v4 and v5, chi v5 and v1, and gorilla/mux, and the methods of grpc-go.
- **Dependencies.** The modules your binary links, and the references from your code to them.
- **Call edges.** Which functions call which, with an opt-in mark that the run lost none it knows of.
- **Test runs and the testkit.** A test binary reports as a test run, and `otherlodetest` lets a test read what the agent counted.
- **A final report at exit.** When `main` returns or the app calls `os.Exit`, the agent sends what it has not sent yet, for at most 5 seconds.

[Unreleased]: https://gitlab.com/otherlodehq/otherlode-go/-/compare/v0.1.3...master
[0.1.3]: https://gitlab.com/otherlodehq/otherlode-go/-/tags/v0.1.3
[0.1.2]: https://gitlab.com/otherlodehq/otherlode-go/-/tags/v0.1.2
[0.1.1]: https://gitlab.com/otherlodehq/otherlode-go/-/tags/v0.1.1
[0.1.0]: https://gitlab.com/otherlodehq/otherlode-go/-/tags/v0.1.0
