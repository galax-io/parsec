# About version gating and the golden corpus

Gatling's `simulation.log` is an internal, undocumented artefact designed for Gatling's own report generator rather than as a public integration format. It has already undergone one complete format rewrite—from tab-separated text through `3.12.x` to a custom binary stream with compact strings and back-referenced string tables from `3.13.0` onward—and Gatling has also changed which report files it emits (`stats.json` moved under `js/` at `3.13.0` and disappeared entirely at `3.14.0`).

Because no upstream format specification exists, **`parsec` treats its golden corpus as the specification.**

## Why a codec's range matches its corpus, not its optimism

Every read of a `simulation.log` passes through `gatling.Policy.Apply` before any event record is decoded. That policy creates three asymmetric outcomes:

- **Below the verified range (or non-release version strings):** refused immediately with `*gatling.VersionError`. Older formats or snapshot/milestone builds have no verified recording in the repository, so refusing up front prevents silently misdecoding old column layouts.
- **Inside the verified range:** accepted with zero warnings, because a real run of that Gatling version has been captured and verified byte-for-byte against `records.golden` and against Gatling's own report figures.
- **Above the verified range:** decoded leniently by default with a `Warning` attached to the run, or refused with `*gatling.UnverifiedError` when `gatling.WithStrict()` is passed.

Allowing newer versions to decode with a warning reflects a practical trade-off: when a new patch release of Gatling ships, engineers running interactive reports still want to inspect their results immediately, provided the report carries a visible warning that no corpus recording backs the numbers. Automated release gates or regression comparisons that cannot accept unverified numbers opt into refusal via `gatling.WithStrict()`.

## Why Gatling `3.13.0` is refused

Even though Gatling `3.13.0` introduced the binary `simulation.log` format and `gatling/binary` could parse its bytes, `3.13.0` is explicitly below the binary codec's `Min` (`3.13.1`) and is refused.

When `3.13.0` executes a simulation that declares assertions, its report reader fails with `IllegalArgumentException: Unknown object coding: 1` inside `AssertionPicklers` and aborts before generating any report. Without a generated report or console summary, a `3.13.0` recording has no independent second account of its own numbers to verify decoded counts against—and `parsec`'s constitution forbids widening a codec's verified range without a complete corpus entry.

## Why `gatling.Warning` and `model.Warning` have different shapes

`gatling.Warning` represents `Version` as a structured `gatling.Version{Major, Minor, Patch}` with numeric `Compare`, whereas `model.Warning` stores `Version` as a plain `string`. That difference is intentional: `model` is tool-agnostic, and future tools such as `k6` or `Locust` do not guarantee three dot-separated integers. Keeping `model.Warning.Version` as text avoids forcing non-Gatling version schemes into a Gatling struct, at the cost of requiring callers not to sort `model.Warning.Version` lexicographically.

## Why the corpus probe splits OpenNFR and plain DSL assertions

The corpus simulation (`testdata/corpus/gatling/simulation/`) runs identically across every Gatling version, using a fixed set of 6 virtual users, 102 requests (including a Cyrillic name to force UTF-16 encoding and repeated request/group names to exercise the binary string table), and 6 run-level errors.

Up to `3.12.x`, the probe's assertions are declared once in `nfr.yaml` (an OpenNFR `RequirementSet`) and rendered by `gatling-picatinny` (`OpenNfrAssertions.fromYaml`). From `3.13.0` onward, the probe uses Gatling's plain Scala DSL (`scala-plain`) instead. That split is driven by how the two log formats encode group names: the simulation declares a group named `inner, with comma` to prove comma-splitting in the text decoder is lossless, but Gatling's text logger rewrites the comma to a space (`inner  with comma`) while the binary logger preserves the comma verbatim. Because OpenNFR selectors match literal recorded names, a single `nfr.yaml` cannot spell that group path for both formats at once.

For the exact supported ranges and OpenNFR schema gate details, see [Gatling formats and decoders](../reference/gatling-formats-and-decoders.md) and [Corpus, OpenNFR, and quality gates](../reference/corpus-opennfr-and-gates.md).
