---
title: Dependencies
description: Which modules the Go agent reports as your service's dependencies, and how it records where your code uses them.
order: 60
---

The agent reports on modules without counting anything inside them. It sends two observations: which modules are linked into the binary, and which of their packages each function in your code names. Otherlode turns those into a status for each dependency, such as used, unreached or unreferenced. [Unused dependencies](/docs/server/findings#unused-dependencies) has Otherlode's rules. A status tells you where to look. None of them says a module can be removed.

## What counts as a dependency

A dependency is a module listed in the binary's build info, which the `go` command writes into every binary it builds in module mode. These modules are not dependencies:

- The main module.
- A module that holds a package your include rules select. It is your own code.
- The agent's own module, `go.otherlode.dev/go`.

In a workspace, every module other than the main one is a dependency unless your include rules select one of its packages. Its version is `(devel)`.

The standard library is not a module in build info, so it is never a dependency. A module is linked only when some package imports one of its packages, so every listed dependency is linked.

### Identity

The agent identifies a dependency by its module path, such as `github.com/jackc/pgx/v5`. The version comes from build info and is not part of the identity, so an upgrade does not make a dependency look new.

A module that a `replace` directive replaced keeps its required path as its identity. Its version is the replacement's version. A replacement by a local directory has no version, so the dependency has none either.

### Location

Each dependency carries a location for display:

- `path@version`, such as `github.com/jackc/pgx/v5@v5.7.2`.
- `path => replacement` for a replaced module, such as `example.com/ledger => ./deps/ledger`, or `example.com/ledger => example.com/fork@v1.5.0`.

A relative replacement directory is sent as `go.mod` writes it, relative to the main module. An absolute replacement directory under the home folder of the user running the binary is written with `~` in place of that folder, such as `example.com/ledger => ~/src/ledger`. Only a whole leading folder matches: `/home/al` does not rewrite `/home/alice/ledger`. A home folder at `/` rewrites no path. The directory is the one the `go` command recorded where the binary was built, so a binary built under another user's home folder, such as a CI runner's, sends that folder in full.

## How the agent records references

The agent records references only in the packages your include rules select, and a production binary holds no test file. So a module that only packages outside your include rules use, or only your tests use, has no reference, and Otherlode reads it as unreferenced. So does a module that only another dependency imports.

When it weaves a function, the agent records each package that the function names outside your include rules and the standard library: the package of a function, type, variable, constant, field or method it uses. A reference names the package's import path. The agent then finds the module in build info whose path is the longest prefix of that import path, at a `/`. When that module is a dependency, the reference maps to it. A path whose module is not a dependency, such as the main module, maps to none.

A reference belongs to the function that holds it, and a closure holds its own references. Otherlode judges the reference live when that function has hits. Some references belong to a file instead, and are always live:

- A reference in a package-level declaration, such as `type Repo struct{ db *pgxpool.Pool }` or `var client = wire.Dial(target)`.
- A blank import, such as `import _ "github.com/lib/pq"`, which registers a driver when the program starts.
- A reference in a function that has no [entry counter](methods-and-branches#what-gets-an-entry-counter), such as a function named `_` or one with no Go body.
- The imports of a cgo package, which the agent does not weave. The agent records each of its files' imports.

A function in a [generated file](methods-and-branches#generated-files) records its references as any other does. Otherlode treats a never-hit one as no evidence that the module is unused, so the module reads as without evidence instead of unreached.

A run that skipped anything, such as a cgo package or a function with no Go body, lists the skip with its reason. Otherlode then cannot rule out a reference it never received, so that run's dependencies read as no live reference instead of unreferenced or unreached.

## When the agent sends the listing

The agent sends the whole listing, with the mapping of each referenced package, on its first report. It sends it again until the receiver accepts it.

If the listing, the mappings and the file-level references do not fit in one report, the agent sends what fits, in that order, and prints:

```
otherlode: warning: the dependency listing is incomplete: 12 entries are left out because the listing exceeds the ingest limits on encoded bytes or elements
```

Otherlode then treats the listing from that instance as incomplete.

If the binary carries no build info, the agent sends no listing and prints:

```
otherlode: warning: the dependency listing is not sent because the binary carries no build info
```

The agent counts no loads in Go, so a Go dependency reports no loaded-class count and no load dates.
