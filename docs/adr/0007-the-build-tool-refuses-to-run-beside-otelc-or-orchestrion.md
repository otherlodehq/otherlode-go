---
status: accepted
---

# The build tool refuses to run beside otelc or Orchestrion until coexistence is designed

Decided on 2026-12-09 with Luke, in the chunk 1 grilling.

`go build` takes one `-toolexec`, and OpenTelemetry's `otelc` and Datadog's Orchestrion use it too. With otelc 1.3.0 called from our tool, the build succeeded and otelc dropped its spans without a word: it matches its rules on original file paths, and our weave changes them. With otelc outside and our tool as the compiler it calls, both worked, but reading the original source back through otelc's `//line` directives is unproven, and so is leaving otelc's generated code unprobed. Until both are, the tool stops with a clear message when it detects either one. Coexistence is designed before the first release.

## Amendment: the first release ships with the refusal

Amended on 2026-12-19, before the first release. A Fable agent ruled it in Luke's place. It replaces the record's last sentence: coexistence is not designed before the first release.

- **v0.1.0 refuses to build beside otelc or Orchestrion.** An adopter who uses either one chooses, for each binary, between that tool and `otherlode-go`.
- **The refusal fails the build with a message** in three cases: a `-toolexec` flag in the build flags or `GOFLAGS` of `otherlode-go build`; a program that is not a Go tool handed to `otherlode-go` to run; and a file whose first line is a `//line` directive naming a `.go` file. A failed build makes no binary, so no instance reports zero hits.
- **Accepted gap: a tool that runs `otherlode-go` as its compiler is not detected.** `otherlode-go` cannot see the tool that called it. A pass-through script as the outer `-toolexec` built the `basic` fixture with no message. Orchestrion v1.15.0 in that order is caught by the first-line `//line` check, apart from the gap ADR 0015 accepts. otelc 1.3.0 writes no first-line `//line`, so the build succeeds and the weave reads otelc's rewrite. Shape then does not come from the original source. The build is unsupported, and the docs say the two cannot run together.
- **What reopens this.** An adopter who builds with otelc or Orchestrion and wants Otherlode in the same binary. The design then starts from that adopter's build.

Rejected:

- **Designing coexistence before the cut.** It needs proof that the original source can be read back through otelc's `//line` directives, and a rule for the code otelc generates. Both change the weave just before a release, against the formats of one release of each tool. A mistake there counts the wrong code, which is worse than a refused build. No adopter has asked for it.
- **Detecting the calling tool by its process or environment.** It guesses at how another tool starts its compiler.

## Amendment: what the refusal reads, and what passes without a message

Amended on 2026-12-19, after a check with otelc 1.3.0 and Orchestrion v1.15.0. A Fable agent ruled it in Luke's place.

- **The `-toolexec` check reads the `GOFLAGS` in effect.** `otherlode-go build` and `otherlode-go test` read it with `go env GOFLAGS`, so a value set with `go env -w` counts, and split it by the go command's rules for quoted fields. Both tools document the quoted form `GOFLAGS="'-toolexec=otelc toolexec'"`, and a split on spaces missed it. A `GOFLAGS` that does not split fails the build.
- **A plain `go build -toolexec=otherlode-go` has no such check.** The go command lets its own flag override `GOFLAGS`, and the tool does not read `GOFLAGS` at each compile.
- **A file `otelc setup` left behind is not a refusal.** `otelc.runtime.go` shows that otelc ran once in the module, not that it runs in this build. The file is marked generated (ADR 0015).
- **A command that wraps `otherlode-go` builds with our probes only.** `orchestrion go tool otherlode-go build`, and `otherlode-go` chained inside either tool's `toolexec`, exit 0 without the other tool's instrumentation and with no message. Our counts are right. `otelc go tool otherlode-go build` is refused by otelc. This replaces "the docs say the two cannot run together": the docs name these commands and say what each builds.
- **The order where the weave reads otelc's rewrite needs a hand-written compile shim.** No command either tool documents reaches it. It stays an accepted gap.

Rejected:

- **Refusing the build while `otelc.runtime.go` is in a woven package.** otelc's own two-step flow leaves the file in place, so the refusal would block an adopter who builds one binary with each tool from the same package.
- **Reading `GOFLAGS` at each compile to cover the plain `go build` form.** The tool cannot tell its own `-toolexec` entry from another tool's without guessing at paths.
