# About definitions without statistics

At first glance, a load-test parsing library that refuses to compute counts, means, percentiles, or time-series buckets looks unfinished. In `parsec`, that omission is deliberate and foundational: **the module owns the definitions, while consumers own the arithmetic.**

## Why `parsec` leaves arithmetic to consumers

`parsec`'s three consumers compute fundamentally different things from the same decoded run:

- **`galaxio-cli`** folds a finished run into summary tables and per-interval series.
- **`comet`** computes live streaming progress while a test is still executing.
- **The Galaxio backend** stores and aggregates ingested runs across executions.

A shared accumulator or percentile engine inside `parsec` would either impose one consumer's memory model (for example, retaining all latencies for exact quantiles vs. sketching histograms) on all three, or drag third-party statistical dependencies into `go.mod` (early drafts considered `go-tdigest` before removing the statistics package altogether).

What *is* expensive and error-prone to duplicate across three codebases is not `sum / count`, but the boundary definitions that change what a number means:

- **What counts as a failure (`Outcome`).** Inferring failure from the presence of a failure message or a non-200 status code silently turns a failed request with an empty message into a success, or a custom check into an ambiguity. `parsec` reads `Outcome` strictly from the source's recorded outcome and ties `Sample.Failure` to it structurally.
- **What uniquely identifies a request or group (`Position`).** Two consumers that join group paths with `"/"` or `" / "` disagree as soon as a group or request name contains a slash—and a group traversal `a / b` looks identical to a request `b` inside group `a`. `Position` encodes kind, group path, and name into a prefix-free key so every consumer buckets by the exact same identity while keeping display rendering separate.
- **Where a run begins and ends (`Bounds`).** Every request-per-second rate divides by the run's span. Naive parsers take the earliest and latest request timestamps, ignoring virtual-user `START`/`END` events or samples that never completed. `Bounds` encodes Gatling's own boundary rules—including counting an incomplete sample's start towards both ends of the span and invalidating the span if any counted item lacks a timestamp—so consumers do not divide a count including an event by a span that excluded it.

## Why absence has three representations

In load-test reporting, conflating "not recorded" with "zero" produces misleading reports: a Gatling run that cannot record response body sizes would otherwise render `"0 bytes"` beside a tool that genuinely measured a zero-byte empty body.

`parsec` therefore separates three distinct questions:

1. **Can this source ever record the field?** `Capabilities` answers this once on `model.Run`, before a consumer allocates columns or formats a report. Storing *provided* fields rather than *absent* ones ensures that when `model` gains a new `Field` in a future version, older adapters automatically report it as absent rather than falsely claiming support.
2. **Did this specific record carry the field?** `Opt[T]` is a comparable value struct rather than a pointer (`*T`) so optional fields on millions of streamed `Item` structs do not trigger heap allocations per sample.
3. **Could the timestamp be resolved?** Negative or unresolvable timestamps map to Go's zero `time.Time` (`IsZero()`), avoiding an `Opt` wrapper while remaining unambiguous because real load-test runs never occur in the year 1.

## Why `GroupSample` keeps two durations

A group traversal carries both `Duration` (wall-clock elapsed time, including pauses inside the group) and `CumulatedDuration` (the sum of enclosed request durations, excluding pauses). Neither can be derived from the other once pauses or concurrent requests occur inside a group, and `GroupSample.Outcome` is recorded independently because a group assertion can fail even when every individual HTTP request inside it succeeded.

For the exact field definitions and `Bounds` rules, see [Canonical result model](../reference/canonical-model.md). For how to fold items into counts, rates, or percentiles in your own code, see [How to decode a Gatling run and compute your own metrics](../how-to/consume-and-fold-a-run.md).
