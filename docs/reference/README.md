# Reference

Reference pages specify the contracts, wire formats, and capability matrices of `parsec`. Per-identifier Go signatures and doc comments live on [pkg.go.dev/github.com/galax-io/parsec](https://pkg.go.dev/github.com/galax-io/parsec) and the exported identifiers are listed in [testdata/api/surface.txt](../../testdata/api/surface.txt).

## Public API and canonical model

These pages document the package layout, cross-cutting reader invariants, and the tool-agnostic `model` contract:

- [Packages and public API](packages-and-api.md) — public import paths, dependency boundaries, `v0.1.0` stability contract, concurrency and slice-aliasing rules, and error/warning taxonomy.
- [Canonical result model (`model`)](canonical-model.md) — `Run` and `Item` structure, `Capabilities` / `Opt` / zero-time absence semantics, the 15 `Field` constants, `Outcome`, `Position`, `Bounds` rules, `RunReader`, and ending marks.

## Tool decoders and formats

These pages specify the implemented Gatling decoders, wire grammars, byte/memory ceilings, `run.Find` resolution order, the `simlog` follower contract, and how fast the decoders read:

- [Gatling formats and decoders](gatling-formats-and-decoders.md) — version ranges, `Detect` opening signatures, text and binary wire grammars, byte/memory ceilings, `run.Find` resolution order, and the `simlog` follower contract.
- [Reading speed](reading-speed.md) — megabytes and records per second for the text and the binary log, the conditions of the measurement, and the command that repeats it.
