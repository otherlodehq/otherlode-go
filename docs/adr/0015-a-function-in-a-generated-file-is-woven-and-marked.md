---
status: accepted
---

# A function in a generated file is woven and marked

Decided on 2026-12-12 with Luke, in the chunk 4 grilling, with agent ADR 0098.

Go marks a generated file with one header that its tools agree on: a line `// Code generated ... DO NOT EDIT.` before the package clause. protoc-gen-go, sqlc, mockgen, stringer and goyacc all write it. The Java agent marks compiler output it recognises and never reports it as never hit (agent ADR 0026). A function in a generated file is the same kind of code: the adopter did not write its body, and deleting it means changing the generator's input, which Otherlode cannot name.

## The rule

- A file is generated exactly when `go/ast.IsGenerated` reports it. There is no rule by file name, such as `*.pb.go` or `*_string.go`. Under `-cover` the header is read from the original file, as every other fact is (ADR 0012).
- Each function, method and closure declared in a generated file is woven as any other and carries the mark `GO_GENERATED_FILE`. The branch sites inside it carry the same mark. A Go type whose methods sit in several files can mix marked and unmarked methods.
- A file whose first line is a `//line` directive is still refused (ADR 0007), whatever file the directive names.
- In a file with `//line` directives later on, as goyacc, qtc and Ragel write, the manifest reports the `.go` file's own lines and file name, since the class and the UI name the `.go` file.

## Considered options

- **Judging generated code like any other.** Rejected: a finding would point at a file the adopter regenerates, not at the input they would change. A dead sqlc query is real dead code, but its fix is in the `.sql` file.
- **Leaving generated files unwoven.** Rejected: every unwoven function would still have to be reported as not counted, and the adopter loses which generated code ran. The include rules (ADR 0005) already exclude a whole package.
- **A file-name rule beside the header.** Rejected: a name is a guess, and the header is exact.
- **Weaving a file whose first-line `//line` names a non-Go file, as Ragel output after `gofmt` does.** Rejected for now: Orchestrion v1.15.0 keeps such a first line, as `//line scan.rl:1:1`, in a file it rewrote, so the rule would weave another tool's rewrite.

## Consequences

- A probe can stop a small generated function, such as a protobuf getter, from being inlined. ADR 0014 accepts that cost for all code.
- Manifests grow with large generated files, since every function in them is listed.
- A package that uses cgo is still skipped whole. cgo's own output files carry the generated header, so weaving such a package needs a rule that keeps the adopter's code unmarked.
