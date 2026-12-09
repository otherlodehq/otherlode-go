---
status: accepted
---

# The build tool refuses to run beside otelc or Orchestrion until coexistence is designed

Decided on 2026-12-09 with Luke, in the chunk 1 grilling.

`go build` takes one `-toolexec`, and OpenTelemetry's `otelc` and Datadog's Orchestrion use it too. With otelc 1.3.0 called from our tool, the build succeeded and otelc dropped its spans without a word: it matches its rules on original file paths, and our weave changes them. With otelc outside and our tool as the compiler it calls, both worked, but reading the original source back through otelc's `//line` directives is unproven, and so is leaving otelc's generated code unprobed. Until both are, the tool stops with a clear message when it detects either one. Coexistence is designed before the first release.
