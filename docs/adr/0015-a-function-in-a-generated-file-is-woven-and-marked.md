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

## Amended on 2026-12-12: a first-line `//line` that names a non-Go file is woven

Decided with Luke after the chunk 4 build. Orchestrion v1.15.0, run again, writes `//line <original>.go:1:1` as the first line of every file it rewrites. So the refusal only needs the first-line directives that name a `.go` file.

- A file whose first line is a `//line` directive naming a `.go` file is refused, as before. Under `-cover` the check reads the original file.
- A file whose first line is a `//line` directive naming any other file, as Ragel 6 output after `gofmt` does, is woven as the adopter's code. It carries the generated mark only when it has the header.
- The file a directive names is the text before its final `:line` or `:line:column`.
- Accepted gap: when Orchestrion rewrites a file that already began with a `//line` naming a non-Go file, its output keeps that first line and is woven. Running beside Orchestrion is refused where the build tool can see it (ADR 0007). This case gets past that check.

Rejected:
- **Refusing every first-line `//line`.** It fails a Ragel adopter's build with an error about tools they do not use. Their only way out is to exclude the package, so its code is not counted.
- **Also refusing a non-Go first line written with a column, Orchestrion's form.** Ragel writes `:1` and Orchestrion `:1:1` today, but that is a guess at another tool's format.
