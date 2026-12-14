---
status: accepted
---

# Interfaces and conversions give methods their callers, and Go reasons label the rest

Decided on 2026-12-14 in the chunk 9 grilling, with ADR 0024 and agent ADR 0103. The advisor approved it in Luke's place; it waits for his look in `GO-STATUS.md`.

Go types satisfy interfaces implicitly. The server reaches an implementing method through a virtual edge only when the implementer lists the interface among its supertypes, and the type's own package sees only about 60% of the interfaces it satisfies in std. A method reached only through an interface, a conversion, reflection or a directive would otherwise read as uncalled.

## The rule

- **Interface calls.** A call through an interface method is a virtual CALL edge whose owner is the interface. Each in-scope type lists, in `interface_names`, every interface in the binary it implements, worked out across the whole binary by the runtime from method sets the weave records, promoted methods included. A promoted method lists the interface on the type that declares the body. A call through an anonymous or local interface, or a constraint literal, widens by name and signature to every method that could match.
- **Acceptance.** A differential test against `types.Implements` over std and the server repository, on both supported release lines, finds zero misses. Extras are allowed.
- **Conversions.** A conversion of a value to any interface, `any` included, or its use as a type argument to an out-of-scope generic, gives a CREATES edge from the converting function to every exported method of its type and of the types reachable through its fields and elements, once each. Reflection, `fmt`, `encoding/json` and templates reach methods that way.
- **Out-of-scope interfaces label.** A method that implements an out-of-scope interface carries `OVERRIDES_METHOD` with that interface. A label relabels a root as called from outside scope; it is never a caller.
- **Go reasons.** A function a package variable holds as a value carries `PACKAGE_VARIABLE`. A function a `//go:linkname` names carries `LINKNAME`, and one an `//export` names carries `CGO_EXPORT`. Every function of a package whose compile takes `-symabis` carries `ASSEMBLY`.
- **One reason per function.** The first that applies wins: `OVERRIDES_METHOD`, `PACKAGE_VARIABLE`, `LINKNAME`, `CGO_EXPORT`, `ASSEMBLY`.
- **Measured.** The build reports how many rows lose uncalled on the server repository and how many edges the conversions add. A later ADR refines the conversion rule from those numbers.

## Considered options

- **Interfaces visible from the type's own package.** Rejected: it misses up to 40% of pairs, the wrong way.
- **A built-in list of interfaces as callers.** Rejected: it misses `String` and `Error` methods reached through `any`.
- **A woven init function as the creator of package variables' values.** Rejected: ADR 0003 measured that added init work reorders the application's inits.
- **Widen on the server by name and descriptor.** Rejected for now: it needs a server rule for Go alone, and the runtime can compute the exact set.

## Consequences

- A type converted to an interface anywhere gives all its exported methods a caller, so some dead methods stay hidden.
- Reflection that reaches a method without a conversion in scope, such as `text/template` over a value built outside scope, stays a gap that hides.
