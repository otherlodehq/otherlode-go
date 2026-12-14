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

## Amended on 2026-12-14: what the build showed

Decided in the reviews of the first build. The advisor approved each choice in Luke's place; the ones marked *revisit* wait for his look in `GO-STATUS.md`.

- **A call the weave cannot name widens.** A call through an interface that no in-scope type can list widens by name and signature to every in-scope method that matches. That covers an anonymous or function-local interface, a generic interface, a constraint with a type term, a type parameter whose constraint is outside the include rules, and an interface outside the include rules, such as `io.Writer`. A call through an in-scope interface that no in-scope type lists widens too. A signature that names a type parameter matches by name, parameter count, result count and variadic form.
- **The edge form follows the method called, not the operand.** For a method an interface declares, the weave finds the interface the call goes through, along the embedded fields of the operand or through a type parameter's constraint. A listable in-scope interface gives a virtual edge with that interface's own descriptor. Anything else widens.
- **A descriptor that cannot match gets a direct edge.** Where an implementer's probe descriptor differs from the interface method's, such as through an alias or an instantiated generic type, the runtime sends a direct edge from the caller to that body.
- **A composition built outside scope** *(revisit; it can invent)*. An in-scope interface that some in-scope type lists can also be satisfied by a value that code outside the include rules builds from in-scope types, such as `struct{ a.PA; *a.PB }`. A call through the interface then reaches no method of `PA` or `PB`. The weave does not widen when the interface has a lister, since that would give every method of that name a caller. A JVM class outside scope that composes in-scope code has the same gap.
- **Widening out-of-scope interface calls hides more** *(revisit)*. A hit call to `w.Write` on an `io.Writer` in your code gives every in-scope `Write` method with that signature a caller. Every `err.Error()` call likewise reaches every in-scope `Error() string` method. On std that adds about 14,000 edges. The method-implements label for out-of-scope interfaces still applies, and a later ADR can narrow the widening from measurements.
- **The numbers** are in ADR 0024's table, under format 8.
