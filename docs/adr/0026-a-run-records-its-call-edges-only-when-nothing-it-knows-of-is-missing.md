---
status: accepted, amended by ADR 0027 and ADR 0035
---

# A run records its call edges only when nothing it knows of is missing

Decided on 2026-12-14 in the chunk 9 part 2b-ii grilling, with ADR 0024, ADR 0025 and agent ADR 0103. The advisor approved it in Luke's place *(revisit)*; it waits for his look in `GO-STATUS.md`.

The server reads a never-hit Go method as uncalled only when every Go run in scope sets `call_edges_recorded` (server ADR 0112). A missing edge with no reason to stand in then invents dead code. A run must set the signal only when its own build and start-up show no edge it knows it lost.

## Evidence

A hit oracle built the Go demo, the collector and the server with the build tool and ran each under load. It listed every method that ran but had no recorded caller and no reason. It found none in 20 of 31, 147 of 215 and 1,567 of 2,358 methods that ran. A second fact-find found one shape that does lose a caller: an in-scope type used as a type argument of an out-of-scope generic, where the instantiation is written outside any function body and in-scope code calls a method of the instance. The review's adversarial fixtures found two more: the same with an in-scope generic, and a method called on a type-parameter value in a package that converted none. A `types.Implements` check found no miss among the calls that widened to nothing.

## The gate

The runtime decides once at start-up and sends the same value on every manifest. It sets the signal only when all of these hold:

- **No skip,** apart from a function with no Go body. A skipped package or class sends no edges of its own, so calls it makes are lost. A function with no Go body has no probe; an edge into it is out of scope, and server ADR 0079 already withholds every never-hit claim in the class that names it.
- **No edge dropped, unresolved or unlabelled.** A class sent without its edges, an edge that names no probe, an initialiser reference that names no probe and a `//go:linkname` target in a built package that names no probe each fail it. A target that names a method, and any target in a woven `main`, counts as naming no probe *(revisit)*.
- **No unwoven importer.** The build tool records whether a package outside the include rules imports one inside them, from the import graph of `go list -deps`, which a cached compile does not hide. A direct call from such a package leaves no edge and no reason. Leaving the main package out of the rules always fails it. A build with `-overlay` fails it too, since the listing does not read the overlay. So does a build that did not run through `otherlode-go build` or `otherlode-go test`, since the listing cannot see its flags *(revisit)*. The wrapper marks its own `-toolexec` value, which a nested `go` command does not inherit. The listing follows the flags that change which files compile: `-tags`, `-mod`, `-modfile`, `-race`, `-msan` and `-asan`.
- **Not a test binary.** The listing reads a test binary's production imports only, so an out-of-scope package whose test file imports in-scope code is not seen, and the generated test main is not woven (ADR 0027).

When the gate fails, the runtime warns once at start-up and names each failing reason, with the importing packages.

## Gaps closed before the signal

- **A generic instance written outside a body.** A function body that selects on or converts a value whose type holds an instance of a generic type converts the instance's type arguments, as an instantiation written in the body does (ADR 0025): always for an out-of-scope generic, and on a selection for an in-scope one only when its package converts type parameters. A method selected on a type-parameter value counts as converting it; a selection on a value of the package's own generic type does not. Passing such a value as an argument adds nothing: it reaches out-of-scope code only through a conversion, an inferred instantiation or a selection in the callee, each of which converts already.
- **A reference through an interface in an initialiser.** A call, method value or method expression through an in-scope or anonymous interface in a package-level initialiser labels what the same reference would reach in a function body with `PACKAGE_VARIABLE`.
- **`//go:linknamestd`** reads as `//go:linkname`.

## Accepted

Each of these can leave a method without a caller or a reason while the signal is set:

- a method that only reflection reaches;
- a value built outside the include rules from in-scope types that satisfies an in-scope interface *(revisit)*;
- a `//go:linkname` pull from a package outside the include rules;
- assembly that calls into another package.

The Java agent accepts the same for reflection and for an out-of-scope subclass that composes in-scope code.

## Consequences

- The `OVERRIDES_METHOD` name found through an embedded interface field can name an interface the type does not implement in full. The label still hides the right method.
- The signal does not change the server's known gap on cluster members while a Go run's signal is unset (server `STATUS.md`). A run that sets it has no edge it knows it lost, so the gap applies only to the runs this gate refuses.

## Considered options

- **Set the signal on every production run.** Rejected: a skip or an unwoven importer loses edges the run can see it lost.
- **Leave the signal unset until an oracle proves no gap.** Rejected: no oracle covers every program. The hit oracle and the fixtures bound the gaps, and each gap left is listed above.
- **Gate on the count of edges into skipped packages.** Rejected: a skipped package's own calls are lost too, and that count does not see them.

## Amended on 2026-12-18: the revisit items, ruled

A Fable agent ruled on the items this record marked *revisit*, at Luke's delegation, after a check of each against the code.

- **The accepted gaps stand as the adopter's documented risk:** an in-scope interface satisfied by a value out-of-scope code builds, methods reached only by reflection, a `//go:linkname` pull from outside the include rules, and assembly calling another package. Each can make a called method read uncalled, and only when the adopter turns the signal on. The call-graph page lists all four.
