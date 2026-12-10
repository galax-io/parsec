# About the architecture

`parsec` is a Go library of load-test result primitives rather than a CLI, daemon, or metrics engine. Three separate downstream systems in the Galaxio ecosystem depend on it simultaneously—`galaxio-cli`, the `comet` sidecar, and the Galaxio backend—and that shared position drives almost every boundary inside the repository.

```mermaid
C4Context
  title System Context — parsec
  Person(engineer, "Performance Engineer", "Runs load tests and consumes parsed results")
  System(parsec, "parsec", "Go library of canonical load-test result primitives and streaming decoders")
  System_Ext(gatling, "Gatling", "Load-test runner producing text and binary simulation.log artefacts")
  System_Ext(cli, "galaxio-cli", "Computes finished-run statistics, percentiles, and series from parsec primitives")
  System_Ext(comet, "comet", "Live sidecar following simulation.log streams during test execution")
  System_Ext(backend, "Galaxio Backend", "Ingests load-test results in the canonical model")

  Rel(engineer, cli, "Generates reports with")
  Rel(engineer, parsec, "Imports directly in Go tools")
  Rel(gatling, parsec, "Produces simulation.log read by")
  Rel(cli, parsec, "Decodes and folds runs using")
  Rel(comet, parsec, "Streams live logs using")
  Rel(backend, parsec, "Ingests canonical results from")
```

## Why the module is split into six public packages

The package graph separates **what a result means** from **how bytes are read** and **where files sit on disk**:

- **`model` sits at the centre and depends on nothing else in the module.** Every tool adapter converts its artefacts into `model` types and never exports a result type of its own for consumers to depend on. That inversion means a report or backend ingestor written against `model` does not change when another tool adapter (`jmeter`, `k6`, `locust`, or `phout`) lands, and two tools can be compared on equal terms.
- **Tool packages never import each other.** Shared conversion logic belongs in `model` or `internal` (`internal/wire` and `internal/source`). Keeping tool packages isolated prevents format assumptions from leaking across adapters.
- **`gatling/run` has zero intra-module imports.** Locating a `simulation.log` happens strictly before opening or gating it. Separating discovery from decoding lets the codecs remain pure streaming readers over `io.Reader` with no filesystem assumptions, while consumers holding a stream from an archive or HTTP body never pull in path-searching logic they do not need.
- **`gatling/simlog` hides format detection behind two small interfaces.** Gatling writes both tab-separated and binary logs under the same `simulation.log` filename. Having `simlog` inspect the leading bytes and dispatch to `gatling/text` or `gatling/binary` means an archived-run consumer never needs to guess which Gatling version produced a file, while callers that already know the version can still import a codec directly.
- **`gatling` holds only shared wire definitions and gating policy.** Separating wire records (`gatling.Record`) from canonical items (`model.Item`) keeps tool-specific artefacts out of `model` while letting both Gatling codecs share one `Policy`, `Version`, and error hierarchy.

## Why `model` and `gatling` ship standard-library-only

`go.mod` names zero third-party requirements, and CI enforces that `model` and `gatling` import only the Go standard library (plus intra-module packages). Because `parsec` is imported by three downstream builds, every transitive dependency added here would propagate its licence, CVE surface, and upgrade schedule to all three consumers. Keeping the core dependency-free also means the library builds deterministically without third-party version drift.

Process and authoring directories (`specs/`, `.specify/`, `.claude/`) each carry sentinel `go.mod` files so Go excludes them from the module zip shipped to consumers.

For package import paths, exported surfaces, and error types, see [Packages and public API](../reference/packages-and-api.md).
