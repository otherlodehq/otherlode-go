---
status: accepted
---

# A class names the Go packages its signatures use

Decided on 2026-12-12 with Luke, in the chunk 4 grilling, with agent ADR 0099.

A probe's descriptor names each type by its full import path, such as `func(gopkg.in/yaml.v3.Node) error`. The server shows a signature in Go form, so it needs each package's name as Go source writes it. A package's name is the one in its `package` clause, and the import path does not always end with it: `gopkg.in/yaml.v3` is `yaml`, `math/rand/v2` is `rand`, and a command's path names a package `main`.

## The rule

- Each class lists the packages its probes' descriptors name, and its own package, each once, as an import path and the name from that package's `package` clause.
- The names come from the type checker the weave already runs, so a package outside the include rules is named as exactly as one inside them.
- The list travels with the class's location, once per class.

## Considered options

- **The class's own package name only.** Rejected: most qualified types in a signature belong to other packages.
- **One table from path to name for the whole manifest.** Rejected: a class's names would then depend on which chunk of the manifest carried the table, and a class is otherwise sent whole.
- **Shortening a path to its last element.** Rejected: it gives `yaml.v3.Node` and `v2.Rand`, which no Go source writes.

## Consequences

- A package's list holds the same entry for each class that uses it. The entries are short and few per class.
