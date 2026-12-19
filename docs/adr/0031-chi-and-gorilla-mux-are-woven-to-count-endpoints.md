---
status: accepted, follows ADR 0029, makes one exception to its limits, amends ADR 0003
---

# chi and gorilla/mux are woven to count endpoints

Decided on 2026-12-16 in the chunk 12 grilling, with ADR 0032 and ADR 0033. A Fable agent approved it in Luke's place. *Revisit* marks a decision that shapes a dead-code claim.

chi and gorilla/mux route requests in their own code, as gin and echo do, so the `net/http` weave sees none of their routes. ADR 0029's rule carries over: a body set, not a version; files matched by content; the completeness check; a stamp on any mismatch; weaving that ignores the include rules for a framework outside them; a CI canary. This record settles where these two packages differ. Neither imports `runtime`, and mux imports no `sync` or `reflect` either. chi imports `reflect` only from v5.3.2. A weave cannot add an import the import config lacks, so the gin and echo glue does not fit.

## Modules and order

- **Three modules,** as echo's majors are: `chi-5` for `github.com/go-chi/chi/v5`, `chi-1` for `github.com/go-chi/chi`, and `gorilla-mux`. One binary can link both chi paths, so one module for both would put two seams under one name and one id base. The server's `goFramework` maps both chi modules to `chi`.
- **Id bases:** `chi-5` 32768, `gorilla-mux` 40960, `chi-1` 49152. An endpoint's id is its module's base plus its slot.
- **Build order:** the seam change, `chi-5`, `chi-1`, `gorilla-mux`. Each lands alone after review.
- **Release floors.**
  - chi v5: all 27 releases are the target, built newest first. A set below v5.0.8 that needs weave code of its own, not golden files alone, is left `HOOK_UNMATCHED`.
  - `chi-1`: v1.5.2 to v1.5.5, read through `chi-5`'s v5.0.0 set, since every declaration equals v5.0.0's. It matches by declaration, because `chi.go` differs in a comment. It is built only if the v5.0.0 set is read. When it is built, v1.5.0, v1.5.1 and the v4 line are not read and report `HOOK_UNMATCHED`. Without it the tool leaves the old path alone: no weave, no stamp and no seam in main's table, as for echo before v4. There is no stamp-only `chi-1`.
  - gorilla/mux: v1.7.0 to v1.8.1. v1.6.x is not read: it has another `Route` type, tagged context files, and no `Use` in v1.6.0.
- **Read-set scope.** Each set also pins what the walk and the hit read.
  - chi: `NewMux`, `With`, `Mount`, `ServeHTTP`, `type Mux`, `type node`, `type Context`, `type ChainHandler` and its builders, the `methodTyp` const block and `methodMap`, and the tagged `setPathValue` and `setPattern` files for go1.26 and go1.27.
  - mux: `type Route`, `type Router`, `type RouteMatch`, `routeRegexp` and its options, the matcher types the walk reads, `NewRoute`, `Route.Handler`, `addMatcher`, `Subrouter` and `setMatch`.
- **Kill criterion for chi,** as for echo v5: a new chi release parks the module only when reading it needs a change to weave code. chi's last nine releases hold seven body sets.

## The seam carries raw words *(revisit)*

- **chi and mux records carry raw handler words.** For an `http.HandlerFunc` the glue stores the func value's entry PC. For any other handler it stores the interface's type word. It never keeps the data word. The otherlode runtime, which links `runtime` and `reflect`, names the words when it reads the seam. `net/http`, gin and echo records do not change.
- **Two answers on a slot are compared as raw words.** A stored handler value could not be compared, since func values are not comparable, and it would keep every handler alive. A slot keeps up to 256 distinct answers. Past that it sends no handler class, since raw words cannot be grouped by file as `net/http`'s names are.
- **Not ADR 0030's closure read.** That option rested on the compiler's layout of a closure's captured variables. The glue reads a func value's first word and an interface's two words, as `reflect` does, and no captured variable. It reads them while the handler is live.
- **A shape the runtime cannot name sends no handler class,** never a guessed one. A nil handler interface, which chi and mux accept and `net/http` rejects, sends no handler class and does not fail the table, as the echo glue's nil guard does.
- **chi records the adopter's handler:** the mounted handler for a plain mount, and `ChainHandler.Endpoint` for `With` and `Group`. Never `Mux.Mount.func1`.
- **No registrant.** Nothing in either package can walk the stack, and declaration comes after registration (ADR 0032, ADR 0033). A Go endpoint with no registrant is never judged outside (`engine_endpoints.go:93-94`), so no chi or mux route is an outside route under server ADR 0111. Nothing registers on an adopter's chi or mux router except code the adopter calls, and a never-called `/debug/pprof` mount is a true observation.

Spike 1 named a plain func, a closure, a method value, a generic func, a named func type with `ServeHTTP`, a pointer handler, a struct handler, a generic type, `http.StripPrefix`, `http.FileServer` and a `*ChainHandler` from the stored words. It ran in chi v5.2.5 and mux v1.8.1 on go1.26.12 and go1.27.5, default and `-race`. Every name equalled `httpweave`'s reflect naming. Every PC lay in the text mapping and every type word in rodata, so no word pins or loses a heap object. The names held after every handler was dropped and collected. A data word kept as `uintptr` read freed memory, and under `-race` checkptr stopped the program.

## mux's lock is a package-level channel *(revisit)*

- mux has no `sync`. Its glue's lock is one package-level `make(chan struct{}, 1)`. chi uses `sync`.
- **This breaks the letter of "no init work"** (ADR 0019, ADR 0029) **and not its reason.** A lazily made channel races, and the runtime's read needs the same lock. The exception is narrow:
  - mux already has an init task, because an import has one;
  - the init work is one `makechan` and one store;
  - it calls no application code, starts no goroutine and reads no state of another package.
- **The weave moves no init.** gc gives a package an init task when it has an init function or a direct import with an init task (go1.27.5 `cmd/compile/internal/pkginit/init.go:31-39, 120`). This record amends ADR 0003 to say so. mux imports `net/http`, which has init functions, so unwoven mux has an 8-byte task and every importer of mux has an edge to it. The linker orders tasks by their edges and their names alone (go1.27.5 `cmd/link/internal/ld/inittask.go:113-181`). The weave grows mux's task from 8 to 16 bytes. It adds no task and no edge, so no other package's init moves, the application's included. This was read in the compiler and linker source, not run.
- **The read guards a nil lock.** The runtime starts in its own package init and does not import mux, so only the linker's order puts `mux.init` before the runtime's first read. That order holds while the runtime's dependencies include every import of mux, since `github.com/gorilla/mux` sorts before `go.otherlode.dev/go/otherlode`. It rests on the runtime's import list and on gc's ordering, and a take on a nil channel blocks for ever. So the seam's read loads the channel first. If it is nil, the read returns no records and takes no lock. Nil means `mux.init` has not run, and no registration can come before it, since a caller of mux imports mux. The load is in a `//go:norace` function, so a `-race` build reports nothing and gains no ordering (ADR 0009). A read that sees a stale nil returns nothing once, and the next read catches up. The final report is ordered, since the exit hook hands off to the loop through a channel. Registration needs no guard.
- **What still differs from an unwoven build.** `GODEBUG=inittrace=1` prints one more line, for mux. One small channel is allocated before `main`. Both are the agent's own work, as its runtime's init is.
- **The rule holds elsewhere.** `net/http`, gin, echo and chi keep "no init work." They have no need of it.
- **Spike 2,** on mux v1.8.1, go1.26.12 and go1.27.5, default and `-race`:
  - Unwoven mux has no `mux.init` function. The woven init is the `makechan(1)` and one store. The seam stays static data. The spike looked at the function, not the init task.
  - No goroutine starts. The read through the seam blocks while the lock is held and returns once it is released.
  - 16 writers and 16 readers ran with no race report. The control without the lock raced and crashed.
  - A take and release costs about 20 ns more than a `sync.Mutex`. The lock is taken at registration, at a walk and on the runtime's read, never on the hit.
- **The mux module waits for a spike on init order.** Spike 2 did not test init order. Two spikes come before the `gorilla-mux` build brief, on go1.26.12 and go1.27.5, default and `-race`:
  - Spike 6 reads the compiled package, never the linked binary, since the linker strips an init task it did not schedule. It passes when `github.com/gorilla/mux..inittask` is 8 bytes unwoven and 16 bytes woven, with the same `R_INITORDER` relocations. A fixture's application packages print a line from `init`. Some import mux and some do not, and their paths sort on both sides of `github.com/gorilla/mux` and of `go.otherlode.dev`. It passes when the printed order is equal, woven and plain, and `GODEBUG=inittrace=1` differs by the mux line alone, before the runtime's line. It then stays as a canary beside `TestCanaryInitOrderAndNoInitInMain`.
  - Spike 7 is an in-package test that calls the seam's read with the lock nil. It passes when the read returns no records at once. No binary can show the guard firing, since mux's init comes first.
- **The condition.** mux is last in the build order, so the seam change and both chi modules do not wait for spike 6. If spike 6 shows any application init moved, mux is not built, the `go-gorilla-mux` marker stays uncovered, and this record is amended.

## Slots and concurrency *(revisit)*

- **Slot 0 is never assigned and slot 1 is no route,** as in ADR 0030. Each walk gives every endpoint or route it visits a slot of 1 or more. A hit on slot 0 reports `ADVICE_FAILED`.
- **Concurrency.** The pool orders chi's first walk. mux's check and chi's late-declaration check (ADR 0032) are read with no lock. A `-race` build reads them through the `//go:norace` path (ADR 0009).
- **A known limit.** A request that reads the check as done has no ordering with the walk's slot writes. On a weakly ordered CPU it can read slot 0. It then reports `ADVICE_FAILED`, which server ADR 0090 keeps until the environment is deleted. It can withhold a claim, never make one. mux imports no `sync` or `sync/atomic` to order it. The window is the first requests concurrent with one walk, and the walk writes every slot before it marks itself done.

## Considered options

- **One `chi` module for both import paths.** Rejected: two seams under one name and one id base.
- **Store the handler value.** Rejected: it cannot be compared and keeps every handler alive.
- **Judge a Go endpoint with a handler class and no registrant by its class alone,** a server rule change. Rejected: a mount's or a middleware's closure is chi's own package, which an include rule never covers, so such routes would read as outside.
- **Weave the adopter's call sites to find a registrant.** Rejected: it weaves code outside the framework for every caller.
- **Make mux's channel lazily.** Rejected: it races.
- **Take and release mux's lock outside mux, by linkname.** Rejected. A test binary without the runtime (ADR 0011) has no one to push the symbols, so main's table would have to carry code, and ADR 0003 keeps it static data. It also ties a registration in mux to a symbol in another package for no gain, since the package-level channel moves no init.
- **The runtime makes the channel, and the glue skips the lock while it is nil.** Rejected. A package init can register routes on a goroutine it starts, so "no second writer while nil" does not hold. A test binary without the runtime would never lock at all, and the glue's table is shared by every router in the process.
- **No mux module.** Rejected while the package-level channel is shown to move no init. It withholds a whole framework for a cost the linker source says is nil. It is the fallback if spike 6 fails.
- **A lock borrowed from the woven `net/http`.** Rejected. mux would need body-less funcs pulled from `net/http`, so a `net/http` left unwoven would have to stamp them too. It couples two modules that ADR 0029 keeps apart.
- **A stamp-only `chi-1`.** Rejected. A module that can weave no release puts a name on the wire and reports a mismatch that no tool release will ever fix.

## Consequences

- Every chi and mux route is the service's own. A router that never serves declares nothing (ADR 0032, ADR 0033).
- The hit oracle runs concurrent first requests, default and `-race`, on amd64 and arm64, and asserts slot 0 stays empty for every router the walk never reaches: a wrapped mount, `Handle("/x/*", sub)` and a mux router behind `http.StripPrefix`.
- **Markers.** The server covers `go-chi` per package, as it covers `go-echo`. From the release that holds `chi-5`, it covers `go-chi` for a run whose marker reports `github.com/go-chi/chi/v5` alone. `github.com/go-chi/chi` joins the list in the release that holds a real `chi-1`. Until then a binary that links the old path keeps its marker, which is true: the agent counts none of its routes. A binary that links both paths keeps it too. So no chi binary has a covered marker and no module report. With a real `chi-1`, a v4 or v1.5.0 to v1.5.1 binary shows `chi-1` as `HOOK_UNMATCHED`. `go-gorilla-mux` is covered from the release with that module. Server work: one `coveredMarkers` entry and one `coveredMarkerPackages` entry for `go-chi`, `goFramework` for `chi-5` and `chi-1`, and their review. All of it can change later, and none of it is on the wire.
- **A known limit** *(revisit)*. A service that moves from `chi/v5` back to the old path declares nothing after the move, and no report withholds its earlier `chi-5` endpoints. They can then read stale or never called while old chi serves them. Server ADR 0114 rejected "withhold the module alone" over the same case for echo v4 to v5, and accepted the limit for echo before v4 by keeping its marker. A stamped `chi-1` would close it, since its `HOOK_UNMATCHED` withholds every chi claim. It would also withhold every chi claim, until the environment is deleted, of a `chi/v5` service whose dependency links the old path. The move back needs every import rewritten backwards, so a dependency on the old path is the likelier of the two.
- **Docs.** `docs/site/endpoints.md` gains a chi or mux section in the commit that ships each module. It states: no registrant; a router that never serves declares nothing; templates lack an outer framework's prefix or a stripped prefix; regexps, slashes and hosts merge; the double mount; mux's `*` verb; the chi limit above; a mux route with a handler and a sub-router, and its fix, a route of its own for the handler.

## Open for Luke

None of these blocks the build or this record. Each gates the first release that holds its module. A record Luke changes before that release is amended, as ADR 0029 was.

- **The module names** `chi-5`, `chi-1` and `gorilla-mux`. They are on the wire with no retraction.
- **No registrant, so no outside routes for chi or mux.**
- **mux's lock is init work, and it moves no init.** mux already has an init task, so the linker's order is the same. It rests on spike 6. Luke may still prefer no mux module to an exception of any size.
- **`go-chi` is covered per package, and no stamp-only `chi-1` is built.** Without a stamped `chi-1`, a service that moves from `chi/v5` back to the old path keeps `chi-5` endpoints that nothing withholds. With one, any binary that links the old path loses every chi claim for good. The coverage is server-side and can change; a `chi-1` module name, once sent, cannot.

## Amended on 2026-12-17: the known limit with a real `chi-1`

`chi-1` is built, and it reads v1.5.2 to v1.5.5 through the v5.0.0 set. That changes the known limit above.

- **A move back to v1.5.2 to v1.5.5 keeps counting.** The server keys an endpoint by verb, template and kind, not by module, and `chi-1` declares the templates `chi-5` did. A route on both sides of the move is one endpoint, and it keeps counting.
- **A move back to any other release, or a binary that links one, withholds every chi claim.** `chi-1` reports `HOOK_UNMATCHED`, and `goFramework` maps both modules to `chi`. That includes a `chi/v5` service whose dependency links v1.5.0, v1.5.1 or a v2 to v4 release, until the environment is deleted. This is the cost the limit above named, and this record accepts it, since it withholds claims and makes none.
- **A stamp reason for the old path names the releases read,** "chi 1.5.2 to 1.5.5", never the v5.0.0 set it matched.
- **Docs.** In place of the chi limit, the chi section states that one module's `HOOK_UNMATCHED` withholds both, that it lasts for the environment, and that a dependency on an unread old release is the cause to fix.
- **Server work:** `github.com/go-chi/chi` joins `coveredMarkerPackages` for `go-chi`, covered from v0.1.0 like `/v5`. So v0.1.0 must hold `chi-1`, since the list has no version per package.
- **Open for Luke** keeps its `go-chi` item. This amendment records what a real `chi-1` costs and does not answer it.

## Amended on 2026-12-17: mux's lock and seam after the build

The independent review of the mux build led to these changes. A Fable agent decided them in Luke's place.

- **One lock serves mux's glue and its seam table.** The walk takes it once and calls only the table's `Locked` methods, which take no lock. The channel is not re-entrant, so under the lock the walk and a raise of the generation call nothing that takes it.
- **The lock lets a running taker go first.** A taker sends into `otherlodeLock` only with a non-blocking `select`. When the lock is held, it waits on a second one-slot channel, `otherlodeWake`, and tries again. A release empties `otherlodeLock` and leaves a token in `otherlodeWake` without blocking. Mutual exclusion comes from `otherlodeLock` alone, and the wake token is a hint. A waiter waits only after it saw the lock held, and the release that follows leaves a token, so no wakeup is lost. The lock is not first in, first out: a later taker, the runtime's read included, can pass an earlier one, which is harmless at about a microsecond held. `otherlodeWake` is declared before `otherlodeLock`, so a lock that is not nil has its wake channel. The init work is two channel makes in the one init function, and the spike 6 canary still passes: the init task is 16 bytes, with the same `R_INITORDER` edges.
- **Why.** With a blocking send, a release hands the lock to a parked goroutine and readies it on the releasing P, where it waits behind the releaser's next request. On 4 CPUs, an app that builds and serves a small router per request beside a 3000-route root took 41.5 µs a request woven and 11.2 µs unwoven, with half of all goroutine time blocked in the lock. With the new lock it takes 13.0 µs against 12.0 µs unwoven, and one CPU costs the same either way. chi's glue locks with `sync.Mutex`, which does not hand over, so chi is unchanged.
- **Two more seam states.** The shared raw seam gains state 6, a route with a handler and a sub-router, and state 7, a matcher after a sub-router. Each names the route's template. The runtime reports both as `ROUTES_NOT_COUNTED`, and a state it does not know as `ADVICE_FAILED`, so a seam ahead of its runtime never leaves routes uncounted with no report.
- **The spike 6 canary asserts what spike 6 asked for:** the woven init task is 16 bytes and the plain one 8, the `R_INITORDER` edges are equal, and the init trace gains the mux line and the runtime's line alone.
- **Docs.** The Consequences line "templates lack an outer framework's prefix" holds for chi. A mux router matches the whole request path, so its templates lack only a stripped prefix.

### Considered options

- **Spin with a non-blocking send before a blocking one.** Rejected: the hand-over stays once a taker parks, it burns CPU, and it measured 16.3 µs at 10000 tries.
- **No lock for a router whose every identity already has a slot.** Rejected: it reads the table and the identity map with no ordering, and mux has no atomics.

## Amended on 2026-12-17: Luke accepted the open items

Luke accepted every item this record leaves open for him, as written. The record stands unchanged, and nothing open for Luke here gates the first release any longer.

## Amended on 2026-12-19: chi's lock costs a router built per request

A Fable agent decided this at Luke's delegation, after the revisit round's benchmark (decision D4).

- **The 2026-12-17 sentence "chi is unchanged" is wrong.** It is wrong in fact: on 4 CPUs, an app that builds a 5-route chi router per request and serves one request through it took 26 to 37 µs woven against 10.4 to 10.9 µs unwoven, and 34 to 36 µs against 18 to 23 µs on one CPU. It is wrong in mechanism: a `sync.Mutex` hands the lock to a waiter once one has waited over 1 ms. A router of 500 routes built per request ran 3.75 to 4.4 times slower woven on 4 CPUs, and woven did not speed up with more CPUs.
- **Two causes.** `otherlodeBegin` holds the process-wide `otherlodeMu` across chi's whole `InsertRoute`, so every registration on every router in the process runs one at a time. And the glue names a method by ranging over `methodMap` for each key, about a hundred map steps for each `Route` or `Mount` node, in the walk and again at each write.
- **The fix.**
  - The glue names a standard method by a switch over the `methodTyp` block of each read release. `methodMap` remains the fallback for a method added with `RegisterMethod`. The walk allocates less.
  - Each mux gains an unexported tree lock. A registration holds its owner's tree lock across `InsertRoute` and a hook after it in `Mux.handle`. The hook does what the write hook in `setEndpoint` did, on the keys `setEndpoint` wrote, so the registration's info no longer passes through a package variable. A registration on a declared owner also takes the package lock, before the tree lock.
  - A walk holds the package lock, then each mux's tree lock while it reads that tree. The order is always package lock, then tree lock, then a mounted sub-mux's tree lock. A walk never reads a map chi is writing, since a registration on any mux the walk reads holds that mux's tree lock.
  - Slots, identities, answers, refusals and switch-offs are as before, and the hit path is unchanged.
- **The bar,** on the same benchmark, as medians of at least 10 runs: the small router per request at most 1.3 times unwoven on 1 CPU and on 4, with the 4-CPU ratio at most the 1-CPU ratio plus 0.1; a 500-route router per request at most 1.5 times on 1 CPU, and faster on 4 CPUs than on 1; one shared router as before; and no glue frame above 5% of blocking on 4 CPUs.
- **The kill rule.** If the walk cannot be kept apart from a registration, if the hook needs glue that differs by release beyond golden files, or if a read release's `InsertRoute` does not return the node `setEndpoint` wrote, the change stops at the cheaper method naming, and this record states the remaining cost. A window where a walk can read a map chi is writing is never shipped.
- **"Under the glue's lock"** in this record's concurrency line and in ADR 0032's first declaration rule means the package lock plus the tree locks above.

### Options considered

- **Cheaper glue work only.** It fixes most of the one-CPU cost and not the serialised registrations. Kept as the fallback.
- **Drop the package lock at registration and take nothing in its place.** Rejected. That lock also keeps a root's first walk from reading a sub-mux's endpoint map while another goroutine registers on it, and chi itself reads a sub-mux only when a request routes there. Without it a first request could crash the process.
- **mux's lock that lets a running taker go first.** Deferred. It stops the hand-off and not the hold time. It is tried only if the glue still blocks above the bar.
- **Accept and document the cost.** Rejected while the fix stays inside the kill rule.

## Amended on 2026-12-19: chi's lock after the build

A Fable agent decided this at Luke's delegation, after the build was measured.

- **What was built** is the design of the amendment above, with two additions:
  - An `mALL` write to a declared mux takes a mount's walk first, then the methods in the order of their method bits. It followed map order before, so slot numbers varied between runs.
  - `Mount` takes its owner's tree lock for its one store of `subroutes`, after its last registration. A walk then never reads that field while chi writes it.
- **The kill rule did not fire.** `Mux.handle`, `InsertRoute` and `setEndpoint` are the same in every read release, and every `setEndpoint` call in `InsertRoute` returns that node. A test pins both per release. A test that drops the walk's tree lock gives 74 race reports.
- **Measured** on 4 CPUs (Xeon, 2.3 GHz), go1.27.5, chi v5.5.0, as medians of 10 runs of 2 s, wall time per request, as a ratio to unwoven:

  | Case | CPUs | Before | After |
  |---|---|---|---|
  | A 5-route router built per request | 1 | 1.64 | 1.41 |
  | A 5-route router built per request | 4 | 2.35 | 1.54 |
  | A 500-route router built per request | 1 | 1.65 | 1.51 |
  | A 500-route router built per request | 4 | 4.93 | 1.75 |
  | One shared router | 1 and 4 | 1.18, 1.17 | 1.24, 1.21 |

  The 500-route case is faster on 4 CPUs than on 1, and the shared router is unchanged within noise. The 5-route case misses its bar on 1 CPU and on 4, and the 500-route case misses its 1-CPU bar by 0.01.
- **The remaining cost is open.** On 1 CPU it is glue work, mostly the first-serve walk, plus allocation: with the collector mostly off (`GOGC=2000`) the ratio is 1.25. On 4 CPUs it is the walk, which holds the package lock for 3.5 to 5 µs per router: with the collector mostly off, unwoven runs 2.5 times faster on 4 CPUs than on 1, and woven 1.6 times. The next change takes the walk off the package lock. Its bar is a 4-CPU ratio at most the 1-CPU ratio plus 0.1, with nothing worse than this build. It stops first if a build with the walk off the lock, made only to measure, misses that bar. It also stops if any path can wait on one tree lock while it holds another without a tested bound. Cutting the walk's allocations is a separate item.
- **The bar's line on blocking is withdrawn.** A lock that lets a running taker go first, built with `TryLock` and a `sync.Cond` and with no init work, cut the glue's share of blocking from 45.6% to 16.8% with no gain in wall time (1.77 against 1.69 on 4 CPUs). The share predicts nothing, and that lock is rejected.
- **Accepting and documenting the cost** stays rejected while the next change is open.

## Amended on 2026-12-19: chi's walk stays on the package lock

A Fable agent ruled this at Luke's delegation, after two builds made only to measure the walk off the package lock. The kill rule of the amendment above fired, so the walk keeps the package lock and the build above is what ships.

- **The first build** took the package lock out of the first-serve walk and wrapped each route's identity work in a new global lock. Each route then took three contended global locks, where the shipped walk takes one per walk. The 5-route router per request fell to 1.15 times unwoven on 4 CPUs, against 1.65 for the shipped build in the same run. The 500-route router per request rose from 1.79 to 1.91 on 4 CPUs, confirmed on a rerun. The build also had a data race: the walk's read of a mux's state had been covered only by the package lock.
- **The second build** collects a mux's routes during the walk and takes the table lock once per mux, before that mux's tree lock is released. It reads and writes a mux's state under that mux's tree lock, which fixes the race, but a mux walked while its own tree lock is held would wait on itself. Its lock blocking in the 500-route case on 4 CPUs was 0.34 s against 4.13 s for the shipped build.
- **Measured** as the median over 12 runs of each run's ratio to that run's own unwoven, with the order of the builds rotated per run. A second, separately built copy of the shipped build was byte-identical to it and differed from it by up to 0.16. That difference is the noise floor.

  | Case | CPUs | Shipped | Copy | Second build |
  |---|---|---|---|---|
  | A 5-route router built per request | 1 | 1.38 | 1.45 | 1.57 |
  | A 5-route router built per request | 4 | 1.79 | 1.91 | 1.10 |
  | A 500-route router built per request | 1 | 1.45 | 1.44 | 1.52 |
  | A 500-route router built per request | 4 | 1.71 | 1.88 | 1.75 |
  | One shared router | 1 | 1.26 | 1.19 | 1.25 |
  | One shared router | 4 | 1.14 | 1.19 | 1.17 |

- **The bar was missed on 1 CPU.** The 4-CPU line passed: the 5-route case fell to 1.10. But on 1 CPU the second build was worse than the shipped build by more than the noise floor: 0.19 in the 5-route case against a floor of 0.07, and 0.07 in the 500-route case against 0.01. The CPU-time ratios agree. The 500-route and shared-router cases on 4 CPUs were within noise. The ruling allowed one more build after the first and no third, so the change stops here.
- **The cost is the one the amendment above measured.** A chi router built per request costs about 1.4 times unwoven on 1 CPU and 1.5 to 1.8 times on 4 CPUs. One shared router, the common case, costs about 1.2 times. Most of the 4-CPU part is the first-serve walk held on the package lock.
- **Open:** the first build was slower than the shipped build with one shared router on 4 CPUs, by 0.11 against a floor of 0.05, although it changes nothing that router runs after its first request. That is unexplained. Cutting the walk's allocations stays a separate item.

### Options considered

- **A third build that removes the second build's per-mux allocations.** Rejected by the ruling, which allowed one more build only.
- **Ship the second build for its 4-CPU gain.** Rejected. It is worse on 1 CPU, and it adds a path where a mux can wait on its own tree lock.
