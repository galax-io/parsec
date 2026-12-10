# Reference

Reference pages specify the contracts, wire formats, capability matrices, and verification gates of `parsec`. Per-identifier Go signatures and doc comments live on [pkg.go.dev/github.com/galax-io/parsec](https://pkg.go.dev/github.com/galax-io/parsec) and in the frozen `v0.1.0` identifier list at [testdata/api/surface.txt](../../testdata/api/surface.txt).

## Public API and canonical model

These pages document the package layout, cross-cutting reader invariants, and the tool-agnostic `model` contract:

- [Packages and public API](packages-and-api.md) — public import paths, dependency boundaries, `v0.1.0` stability contract, concurrency and slice-aliasing rules, and error/warning taxonomy.
- [Canonical result model (`model`)](canonical-model.md) — `Run` and `Item` structure, `Capabilities` / `Opt` / zero-time absence semantics, the 15 `Field` constants, `Outcome`, `Position`, and `Bounds` rules.

## Tool decoders, corpus, and gates

These pages specify the implemented Gatling decoders, the golden corpus layout, OpenNFR probe validation, and CI enforcement:

- [Gatling formats and decoders](gatling-formats-and-decoders.md) — version ranges, `Detect` opening signatures, text and binary wire grammars, byte/memory ceilings, `run.Find` resolution order, and the `simlog` follower contract.
- [Corpus, OpenNFR, and quality gates](corpus-opennfr-and-gates.md) — committed corpus entries, report verification rules, OpenNFR `RequirementSet` schema checks, and CI/release workflows.
