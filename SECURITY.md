# Security policy

## Reporting a vulnerability

Report a vulnerability privately by email to support@otherlode.dev.

Do not open a public issue or merge request about it.

Include these in your report:

- the affected version, or the commit if you built from source
- steps to reproduce, with a minimal setup where you can
- the impact: what an attacker can do, and under which conditions

## Scope

The build tool, `otherlode-go`, runs as `-toolexec` while you build. It
rewrites your in-scope packages' source and a few standard library and
framework packages before the compiler reads them. The runtime package,
`go.otherlode.dev/go/otherlode`, runs inside your process and sends what
it counted to a collector or to Otherlode over HTTP. A problem in either
is in scope.

The `otherlodetest` package is an in-process receiver for your own tests.
Import it from test files only, and never ship it in production. It is in
scope. We rate a problem in it lower, since it runs only in tests.

Problems in the collector belong in the
[otherlode-collector](https://github.com/otherlodehq/otherlode-collector)
repository. Report problems in the hosted Otherlode service by email to
support@otherlode.dev.

## Supported versions

Fixes land on `master` and go into the next release. Only the latest
release gets fixes.

## What to expect

You will get an acknowledgement of your report. After that you will get a
fix, or a reply that explains why no change is needed.
