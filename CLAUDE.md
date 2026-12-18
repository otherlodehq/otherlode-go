# otherlode-go

Otherlode for Go: the Go agent. It finds code a running Go application
never exercises and reports observations to the server, straight or
through a collector. The server decides what is dead. It follows the same
principles as the Java agent in `otherlode-agent`.

**Only what an ADR records is decided.** `GO-STATUS.md` in
`otherlode-server` holds the plan, the proposal and the open questions,
and every part of them stays open until an ADR here records it. Think
each one through in full before it does.

Read the code for how something works. This file holds rules, not a
description of the design.

## Where to look

- `docs/adr/`: why each decision was made, with the options rejected. Read
  the ADR before changing what it decided. The Java agent's ADRs in
  `otherlode-agent` explain the principles this repo shares.
- `GO-STATUS.md` in `otherlode-server`, which is private: what is in
  flight, parked or known to be wrong, and the design proposal. Open work
  and plans go there, never here.
- `CONTEXT.md` in `otherlode-agent`: the glossary. Use its terms with its
  meanings. A Go term the JVM has no word for gets an entry there.
- The wire schema is `otherlode-agent`'s `otherlode.proto`, published on
  the Buf Schema Registry. This repo uses the generated Go bindings.

## Invariants

A change that breaks one of these needs an ADR first.

- **No silent absence.** Anything the agent does not count is reported as
  such. A fatal problem disables the agent entirely: a missing instance is
  visible, a zero-hit one reads as dead code.
- **An application with the agent runs as it does without it, apart
  from counting and the end of the process.** Its stack traces keep
  their line numbers, and its packages gain no exported identifier and
  no method. While the final report is sent, for at most 5 seconds, the
  process stays alive and its goroutines keep running (ADR 0028).
- **Shape comes from the original source**, not from what another tool
  rewrote, so other tools never change a result.
- **The hot path is one array increment.** No lock, map, allocation,
  function call or atomic on a probe hit. A `-race` build is the one
  exception (ADR 0009).
- **Nothing is published before it is confirmed.** The wire has no
  retraction.
- **The agent reports observations.** Thresholds and "dead" belong to the
  server.
- **Wire changes are additive** and land in `otherlode-agent`'s schema
  first. A new field needs the collector's bindings bumped, since its
  redaction strips fields it does not know.

## Rules for a change

- **Test first.** Write a failing test that pins the intended behaviour,
  then implement, then refactor. For weaving, whose behaviour shows only
  once code is woven, write an integration test that builds a small
  fixture package with the agent and asserts on its probe hits.
- **Every code change gets an independent review before it lands on
  master.** A reviewer that did not write the change reads the diff and
  the code it touches, without the author's reasoning, and looks for
  bugs. Fix or answer each blocking finding before the change lands. A
  change to docs, the status file, an ADR or a copy guide alone needs none,
  and nor does a code edit with no behaviour in it, such as a typo or a
  rename inside one file.
- **A skill's process for building code applies too.** When a loaded
  skill prescribes how code is built and reviewed, such as `power-mode`'s
  review loop, follow it. It adds to the review rule above and never
  replaces it.
- **Docs follow behaviour, not every code change.** A change that adds
  behaviour a customer can see or set, or modifies behaviour a `docs/site`
  page documents, updates that page in the same commit.
- **Docs voice and style.** Customer docs follow the `copy-style` skill's
  `docs.md`.
- **Run what a doc tells a reader to do.** A change to a how-to or a
  technical doc is done only after you run every command, step and check
  it describes and see the result it promises. When a step cannot run as
  written, run the nearest local stand-in and name each substitute in the
  reply. Where the result differs, fix the doc.
- Run `gofmt -l .`, `go vet ./...` and `go test ./...` before committing.
- **Releases are deliberate.** Never cut a release or push a `v*` tag
  unless a maintainer asks.
- **No session ids or links in commit messages.** A commit message never
  carries a `Claude-Session` line, a session link or a session id.

## Comments

- **Code comments are rare.** Write one only for a hard constraint or
  surprising consequence that the code and its tests cannot convey. Keep
  it to one line where it fits, and never more than three. Never restate
  what the code does. Never explain why a choice was made or why one
  construct was picked over another (e.g. "use X, not Y"). That reasoning
  goes in an ADR.
- **Doc comments go on exported types and functions only.** An unexported
  identifier and test code get none. The rule above covers them.
- **A doc comment states the contract and stops.** Say what it does or
  returns, what the caller must supply, and any edge a caller would get
  wrong. Most fit in one to three lines. Leave out design history,
  rejected options, how the body works and who calls it.
- **A doc comment describes its own declaration.** It makes no claim
  about what another component does (the agent, collector, server or a
  framework), and it does not list rules or cases as if the list were
  complete: the code and its tests hold the full rules. A code comment
  may still name a value another component requires, as a hard
  constraint.
- **No comment or doc comment cites an ADR.** It says what the code
  does or must do. The reasons stay in the ADR.
- Write in simplified technical English: short sentences, one main clause
  each, plain words, no idioms.
- Run the `unslop` skill over any comment before treating it as
  finished: no em dashes, no stock AI phrasing ("crucial," "seamless,"
  "robust," "leverage"), no sentence that restates the code.
- Never describe code relative to time ("now," "currently," "previously
  did X," "new in this change"). Say what the code does; git holds when.
