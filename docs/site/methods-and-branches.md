---
title: Methods and branches
description: What the Go agent counts in your functions and in the ifs, switches, selects and loops inside them, and what it leaves out.
order: 30
---

The agent counts two things in the packages that the include rules select: how often each function is entered, and how often each outcome of each `if`, `switch`, `select` and loop runs. Each count is a cumulative total since the process started. The agent reports counts and descriptions, not verdicts.

## Functions

### What gets an entry counter

Each of these gets one counter, which the agent increments when the function starts:

- Functions and methods that have a body, generic ones included. A generic function is named `Name[...]`.
- Function literals, which the agent reports as closures. A closure takes the compiler's own name, such as `Place.func1`. A package-level `init` function takes `init.0`, `init.1` and so on, and a closure in a package-level variable's initialiser takes a name such as `init.func1`.

A function with no body, such as one written in assembly, gets no counter. The agent lists it as skipped, with its class and the reason `function Name has no Go body`. A function named `_` gets no counter and no skipped entry.

### Which class a function belongs to

Go has no classes, so the agent reports a function under the receiver type it belongs to, such as `example.com/shop/orders.Service`. A function with no receiver belongs to its source file, such as `example.com/shop/orders/place.go`. A closure belongs to the class of the function that holds it, and a closure in a package-level variable's initialiser belongs to the variable's source file.

### Classes that never load

Otherlode reports a class as never loaded only from a static baseline. `otherlode-go` makes none, so no Go class reads never loaded. When you set `OTHERLODE_STATIC_BASELINE_ENABLED` to any value other than an empty one or `false`, in any case and with spaces around it ignored, `otherlode-go build` prints one warning and builds the same binary it builds without the setting:

```text
otherlode-go: warning: OTHERLODE_STATIC_BASELINE_ENABLED is 'true', but this release of otherlode-go has no static baseline, so the build links none
```

When the agent starts and is on, it prints one more:

```text
otherlode: warning: OTHERLODE_STATIC_BASELINE_ENABLED is 'true', but this release of otherlode-go has no static baseline, so it sends none
```

`otherlode-go test` and a test binary print neither.

A function in a package your binary links still reports, with no hits if it never runs. What Otherlode cannot show is a package that nothing links at all. To find those, run Go's `deadcode` tool in your module:

```sh
go install golang.org/x/tools/cmd/deadcode@latest
deadcode -test ./...
```

It lists every function that no command and no test of your module reaches, including each function of a package nothing imports. It checks one platform and tag set at a time: the ones you run it with, which `GOOS`, `GOARCH` and its `-tags` flag set.

### What the agent records about a function

| Fact | Meaning |
|---|---|
| Name | The function's name, or the compiler's name for a closure or `init`. |
| Descriptor | The signature with types only, such as `func(context.Context, string) error`. A type parameter list comes first, as in `func[T any](T) T`. |
| Line | The line where the function or closure starts. |
| Parameter names | Each parameter's name in order. An unnamed parameter is an empty string. |
| Static | True for a function with no receiver and for a closure inside one. False for a method and for a closure inside one. |
| Closure | True for a function literal. |

The descriptor holds types only, so renaming a parameter doesn't change it, and changing a type, or the name of a type parameter, does. A function with no receiver is named by its file, so moving it to another file changes its class.

### Generated files

A file is generated when a line that matches `^// Code generated .* DO NOT EDIT\.$` comes before its `package` clause. protoc-gen-go, sqlc, mockgen, stringer and goyacc write this header. The agent doesn't treat a file as generated because of its name.

The agent counts the functions in a generated file as it counts any other. It marks each function, method and closure declared in the file, and each branch site inside them, as generated. Otherlode shows these counts, and never reports a generated function or outcome as never run. A type can have methods in a generated file and in a file you wrote, and only the methods in the generated file are marked.

In a file with `//line` directives, such as goyacc output, the agent records the `.go` file's own line numbers, not the lines the directives name.

If a file's first line is a `//line` directive that names a `.go` file, the build stops with an error that the file starts with a `//line` directive. Orchestrion writes such a line when it rewrites a file. If the first line names any other file, such as the `//line scan.rl:1` at the top of Ragel output after `gofmt`, the agent weaves the file as your code.

## Branches

A branch site is one `if`, `switch`, type switch, `select` or loop. Each outcome of a site gets a counter of its own, which the agent increments when that side runs.

| Construct | Outcomes |
|---|---|
| `if` | Two outcomes. The then block counts when the condition was true. The else side counts when it was false, and the agent adds an `else` to an `if` that has none. An `else if` is an `else` that holds the next `if`, so the else side counts even when the next condition panics. |
| `switch` and type switch | One outcome per `case` clause, in source order, then one for the default. A switch with no `default` gets one that holds only its counter, so a value that no clause matches counts there. |
| `select` | One outcome per communication clause, in source order, then the `default` clause when you wrote one. The agent never adds a `default`, since that would make the `select` stop blocking. The counter runs after the communication completes. |
| `for` with a condition, and `range` | One outcome, the loop body, which counts every iteration. Its total is the number of iterations, not the number of times the loop started. The exit side is not counted. |

A `case` clause that lists several values, as in `case 1, 2:`, is one outcome. A clause that a `fallthrough` enters counts at its top, so its total includes the entries by fallthrough.

An outcome count never comes from subtracting two counters.

### Describing a site

The agent sends each site with the facts a person needs to find it.

**Condition.** The expression the site tests, as you wrote it. For an `if`, a `for` with a condition or a `switch` with a tag, it is that expression. For a type switch it is the guard, such as `v := x.(type)`. For a `range` loop it is the header, such as `range items`. A `for` with init and post statements reports only its condition, such as `i < n`. A `switch` with no tag and a `select` have no condition.

The agent removes comments and joins each run of whitespace into one space. It sends each string literal as a part of its own with the literal's value. It sends a function literal as a placeholder with no text. When the condition would hold only placeholders, it is left empty.

**Case label.** Each `case` outcome carries the clause's values or types, joined with `, `, or the clause's send or receive, such as `v := <-c`. It is built the same way as a condition. The default outcome has no label.

**Line.** The line of the `if`, `switch`, `select` or `for` keyword.

**Guard.** The outcome that encloses the site: the innermost counted outcome in the same function whose block, or early-exit region, holds the site. A closure's sites look no further than the closure.

The branch index of an outcome and the index of a site count every outcome and site of a class, in the order the manifest lists the class's functions, then by where each site starts in the source, and then in the order each site lists its outcomes. An `if` lists its else side before its then block, and a `switch` or `select` lists its clauses in source order and the default last. They name an outcome or site within one build only. Adding a site early in a class renumbers every later one. The branch key, described below, names an outcome across builds.

### Sites that get no counter

| Code | Why |
|---|---|
| An `if` or `for` whose condition is constant, including one made constant by `&& false` or `\|\| true` | The compiler drops one arm or the test. A constant true arm keeps its own sites. |
| A `switch` whose tag and case values are all constants, when the matching clause doesn't end in `fallthrough` | The compiler keeps only the clause that matches. That clause keeps its own sites. A switch whose matching clause ends in `fallthrough` keeps its site. |
| A `for` with no condition, as in `for {}` or `for ;; i++ {}` | The body runs whenever the loop is reached. |
| A `select` with no clauses | It has no outcomes. |
| Code after a `return`, `goto` or `panic` that no label follows | The compiler never builds it. The agent gives it no counters, and a closure in it gets no name. |

The agent doesn't split `&&` and `||`. An `if` counts its whole condition, so a report that the right operand was never false is not possible.

### Routine outcomes

An error check that only passes the error up has a then block that never runs when no error occurs. The agent marks that outcome as routine and sends the mark with it. A then block is an error return when all of these hold:

- The condition is `err != nil` or `nil != err`, and `err` is an identifier whose type is `error` itself. A concrete type that implements `error` doesn't qualify. The `if` can have an init statement, as in `if err := f(); err != nil`.
- The block holds one statement, a `return`.
- The return's last result is that identifier, or a call that takes it as an argument, such as `fmt.Errorf("load: %w", err)`.
- Every other result is `nil`, a constant, an empty composite literal such as `T{}`, or an identifier.

A then block that holds only `panic(err)`, or `panic` of a call that takes `err` as an argument, is marked as a throw-only outcome.

A block that logs, cleans up, retries, calls `log.Fatal` or computes another result first is an ordinary outcome, as is the else side of any check.

### Guarded lines

Each outcome lists the lines that run only through it, so a reader can see what code the outcome covers.

- **Guarded lines.** Lines that lie wholly inside the outcome's block, or in a `case` clause from its colon to its last statement. Code in a nested site counts too.
- **Partly guarded lines.** Lines that hold some code of the outcome and some code that is not, such as `if ok { return }` on one line.

When every other outcome of an `if`, of a `switch` that has a `default`, or of a `select` ends by leaving, the one that stays also guards the statements after the site in its block, up to the next label. Leaving means ending in `return`, `panic`, `goto`, `continue`, or a `break` out of the enclosing statement. So the side of `if err != nil { return err }` that carries on guards the rest of the block. When both sides of an `if` leave, or neither does, nothing is added.

An outcome can list fewer lines than run only through it. It never lists more. The added `else` of an `if` and the added `default` of a `switch` guard nothing, unless the rule above gives them the statements after the site.

### Keys across builds

Each site and each outcome carries a key, a lowercase hex token that is meant to be compared for equality only. The same source gives the same key in every build and every instance.

A site key comes from the class, the function name, the descriptor, the site's header and the statement before it in its block. The header is the condition and init statement of an `if`, the init, condition and post statements of a `for`, the key, value, assignment operator and range expression of a `range`, and the init statement and tag or guard of a `switch`. An outcome key adds the outcome's role and its case label. Keys hold no line numbers, so reformatting, editing a comment, or adding or removing code elsewhere keeps them, except as listed here. These change a site's keys:

- Editing any part of the site's header, or the statement just before it in the same block.
- Adding or removing a closure or an `init` function ahead of the site's own. That renumbers names such as `Place.func2` and `init.1`, and the function name is part of the key.
- Renaming the function or its receiver type, or changing its type parameters or its parameter or result types.
- Moving a function with no receiver to another file.

A site gets no key when the function has another site with the same header and previous statement, as two identical `if err != nil` checks after identical calls do. A site also gets no key when two of its outcomes would share one, as two identical `case` clauses in a `select` do.
