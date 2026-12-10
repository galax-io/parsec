# How-to guides

How-to guides address concrete engineering goals for teams integrating `parsec` into downstream tools or maintaining the decoders and corpus in this repository.

## Consuming `parsec` in Go applications

Use these guides when wiring `parsec` into a report generator, backend ingestor, or live test sidecar:

- [How to decode a Gatling run and compute your own metrics](consume-and-fold-a-run.md) — locate a run, choose strict vs. warning version handling, inspect `Capabilities`, and fold `Item` streams into counts, rates, or percentiles.
- [How to stream a `simulation.log` while a run is in progress](follow-a-live-log.md) — wrap a blocking `io.Reader` safely from byte `0`, handle startup truncation, and respect the single-goroutine reader rule.

## Maintaining corpus entries and checks

Use these guides when adding support for a new Gatling release or running the full local verification suite:

- [How to record a new Gatling version and widen the supported range](record-a-new-gatling-version.md) — dispatch `record-corpus.yml`, complete `RECORDING.md`, and widen `SupportedVersions()` together with the canary workflow.
- [How to run local verification, corpus, and coverage checks](run-checks-and-corpus-gates.md) — run unit tests, integration corpus tests, `PeakMemory` checks, coverage floor enforcement, shell gates, and fuzz targets locally.
