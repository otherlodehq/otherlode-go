---
status: accepted, amended by ADR 0018
---

# Include rules are required and set at build time, and every build-time setting is in the cache key

Decided on 2026-12-09 with Luke, in the chunk 1 grilling.

Only woven code can count, so include rules apply when the application is built. The tool reads `OTHERLODE_INCLUDE_PACKAGES` and `OTHERLODE_EXCLUDE_PACKAGES`, comma-separated Go import paths matched on path-segment boundaries: `example.com/shop` covers `example.com/shop/orders` and not `example.com/shopping`. With no include rules the build fails, and the message names the main module as a suggestion. The built binary keeps its rules, and logs a warning at start when `OTHERLODE_INCLUDE_PACKAGES` is set to something else, so a rule set only on a deployment is never silently ignored.

The tool answers the toolchain's `-V=full` with the compiler's line plus its own version and a digest of every build-time setting. Go keys its build cache on that answer and on nothing else the tool reads: a weave switched by an environment variable outside it reused stale objects twice in the spikes.

## Considered options

- **Default to the main module.** Rejected, as the Java agent's ADR 0033 rejects a default: it would quietly leave out the company's shared modules.
- **A flag on the wrapper.** Rejected: a plain `-toolexec` build or an IDE's `go test` cannot pass it.
- **A file in the repository.** Rejected: a new kind of configuration, and every compile would have to find it.

## Consequences

- Changing a rule or upgrading the tool recompiles every package, the standard library included: 74 packages in the spike.
