# How-to guides

How-to guides address concrete engineering goals for teams integrating `parsec` into downstream tools.

## Consuming `parsec` in Go applications

Use these guides when wiring `parsec` into a report generator, backend ingestor, or live test sidecar:

- [How to decode a Gatling run and compute your own metrics](consume-and-fold-a-run.md) — locate a run, choose strict vs. warning version handling, inspect `Capabilities`, and fold `Item` streams into counts, rates, or percentiles.
- [How to stream a `simulation.log` while a run is in progress](follow-a-live-log.md) — wrap a blocking `io.Reader` safely from byte `0`, handle startup truncation, and respect the single-goroutine reader rule.
