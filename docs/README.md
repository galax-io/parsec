# parsec Documentation

`parsec` provides the canonical Go result model and streaming decoders for load-test artefacts. Currently Gatling (`3.11.5`–`3.12.0` text and `3.13.1`–`3.15.1` binary) is implemented on `main`; JMeter, k6, Locust, and Yandex.Tank adapters are planned.

This documentation is organized by the [Diátaxis](https://diataxis.fr/) framework so you can jump straight to what you need:

## [Tutorials](tutorials/README.md)

Hands-on, step-by-step lessons if you are new to `parsec` and want to build a working program from scratch against real corpus data.

## [How-to guides](how-to/README.md)

Task-oriented recipes for practitioners integrating `parsec` into a CLI, live sidecar, or release gate, or maintaining the repository's corpus and checks.

## [Reference](reference/README.md)

Factual specifications of the public package map, canonical `model` types, Gatling wire formats and limits, and OpenNFR/CI verification gates—paired with [pkg.go.dev](https://pkg.go.dev/github.com/galax-io/parsec) godoc.

## [Explanation](explanation/README.md)

Background discussions of architectural boundaries, why `parsec` exports definitions without statistics, version gating against the golden corpus, and streaming memory bounds.
