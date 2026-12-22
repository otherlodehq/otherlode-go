---
title: Dependencies
description: Which modules the Go agent reports as your service's dependencies, how it works out where your code uses them, and why one can read as unreferenced when it isn't.
order: 60
---

The agent reports which modules your binary links and which of your functions use each one. Otherlode combines that with the hit counts, and shows which modules your running code uses, and which it [never reaches](/docs/server/findings#unused-dependencies). There is nothing to set up.

A status is a reason to look at a module. It never says that you can remove it. Before you do, check the cases under [How the agent records references](#how-the-agent-records-references).

## What counts as a dependency

Every module that the go command lists in the binary's build info is a dependency, except:

- Your main module.
- Any module with a package that your include rules select, since that is your own code.
- The agent's own module, `go.otherlode.dev/go`.

A module is in that list only if some package in the binary imports it, so every dependency you see is linked. The standard library isn't a module, so it never appears.

In a workspace, the other modules are dependencies too, with the version `(devel)`, unless your include rules select one of their packages.

### Identity

A dependency is identified by its module path, such as `github.com/jackc/pgx/v5`, so it stays the same one when you upgrade. A module that you replaced keeps the path that you require, and has the version of its replacement. A replacement with a directory has no version.

### Location

The location shows where the module came from:

| Module | Location |
|---|---|
| Ordinary | `github.com/jackc/pgx/v5@v5.7.2` |
| Replaced by another module | `example.com/ledger => example.com/fork@v1.5.0` |
| Replaced by a directory | `example.com/ledger => ./deps/ledger`, as `go.mod` has it |

If an absolute directory is under the home folder of the user who runs the binary, `~` stands in for that folder. A binary that was built under another user's home folder, such as a CI runner's, sends the directory in full.

## How the agent records references

A function in your code refers to a module when it uses a function, type, variable, constant, field or method of one of the module's packages. The reference is live once that function has run.

Some references aren't in a function that the agent counts. They are always live, because the agent can't tell whether they matter:

- Package-level declarations, such as `var client = wire.Dial(target)` or `type Repo struct{ db *pgxpool.Pool }`.
- Blank imports, such as `import _ "github.com/lib/pq"`.
- Functions with no [counter](methods-and-branches#what-gets-an-entry-counter), such as one named `_`.
- Every import of a cgo package.

The agent looks only at packages inside your include rules. So a module reads **unreferenced** when it is used only by code that the agent doesn't look at:

- One of your packages that isn't included.
- Another dependency.
- Your tests, since a production binary doesn't contain them.

Two things make Otherlode more careful:

- If a run [skipped anything](methods-and-branches#what-gets-an-entry-counter), such as a cgo package or a function with no Go body, a reference may be missing. A module with no live reference then reads **no live reference**, in place of unreferenced or unreached.
- If no reference is live and one of them is in [generated code](methods-and-branches#generated-files), the module reads **without evidence**, in place of unreached.

The agent can't tell when a Go module is loaded, so Go dependencies have no count of loaded classes and no load dates.

## When the list is incomplete

The agent sends the list once per run. If it is too large for one report, the agent sends what fits, Otherlode treats the list as incomplete, and the agent prints:

```text
otherlode: warning: the dependency listing is incomplete: 12 entries are left out because the listing exceeds the ingest limits on encoded bytes or elements
```

A binary without build info has no list to send:

```text
otherlode: warning: the dependency listing is not sent because the binary carries no build info
```
