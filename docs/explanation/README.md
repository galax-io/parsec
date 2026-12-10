# Explanation

Explanation pages examine the design constraints, trade-offs, and historical context behind `parsec`. Read them away from the keyboard to understand why the library enforces strict boundaries where it does.

## Architecture and design boundaries

- [About the architecture](about-the-architecture.md) — system context across `galaxio-cli`, `comet`, and the Galaxio backend, why the module is split into six public packages, and why `model` and `gatling` remain standard-library-only.
- [About definitions without statistics](why-no-statistics.md) — why `parsec` owns `Outcome`, `Position`, `Bounds`, and `Capabilities` while leaving counts, means, percentiles, and series to consumers.

## Formats, reliability, and memory

- [About version gating and the golden corpus](version-gating-and-golden-corpus.md) — why `3.13.0` is refused, why newer releases warn unless `WithStrict()` is passed, and why the corpus probe splits OpenNFR and plain Gatling assertions.
- [About streaming, truncation, and memory bounds](streaming-and-memory-bounds.md) — why readers stay under `32 MiB` heap across multi-gigabyte logs, why `binary.Reader` requires byte `0`, and why `TruncationError` is distinct from `io.EOF` and `SyntaxError`.
