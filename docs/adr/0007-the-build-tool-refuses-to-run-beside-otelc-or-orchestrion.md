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
