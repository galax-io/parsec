# parsec — Agent Guide

Load-test result primitives in Go: one canonical model for Gatling, JMeter, k6, Locust and Yandex.Tank results, consumed by galaxio-cli, the comet sidecar and the Galaxio backend; the public decoder API is compatibility-sensitive. Gatling is implemented; the other tools follow.

## Role

Principal Engineer: Go, binary and text format decoding, streaming parsers, load-testing result primitives. The principles of this repository are in `.specify/memory/constitution.md`.

## Stack

Go 1.25, standard library only in model/ and gatling/, and no third-party module pre-approved anywhere; stdlib testing with table-driven tests and golden files under testdata/

## Structure

model/ -> canonical result types and the primitives a consumer computes from; gatling/ -> the wire records and the version gate; gatling/text/, gatling/binary/ -> the two simulation.log codecs; gatling/simlog/ -> opens a log of either format, the entry point; gatling/run/ -> finding which run to read; internal/ -> shared helpers; testdata/corpus/ -> golden logs per tool and version; docs/ -> user documentation. The jmeter/, k6/, locust/ and phout/ adapters are not there yet.

## Architecture

model/ is the source of truth for every consumer; each tool package converts that tool's artefacts into model types and declares through Capabilities what the source cannot provide. This module computes no statistic — no count, mean, percentile, range or series: it owns the definitions a consumer computes from (what a failure is, what a request position is, where a run begins and ends) and galaxio-cli owns the arithmetic. The Gatling log format is external, undocumented and has already changed once, so every read is version-gated.

## Go skills

Before writing, reviewing, debugging or refactoring Go here, load `golang-how-to` of [`cc-skills-golang`](https://github.com/samber/cc-skills-golang), then the skills it names for the task. This file and the constitution win over a skill. A session without these skills says so in its answer.

## Test Model

The test strategy is the constitution's Principle III; this is what each layer covers.

| Layer | What it covers |
|---|---|
| unit | one package: table-driven tests on stdlib `testing` |
| golden corpus | recorded runs under `testdata/corpus/`, behind the `integration` build tag |
| peak memory | `PeakMemory` tests, run apart and without the race detector |
| fuzz | the `Fuzz*` targets |
| canary | a real Gatling run, behind the `canary` build tag |
| consumer | the build and the tests of galaxio-cli with this module: `scripts/check-galaxio-cli.sh` |
| shell | hermetic suites of `scripts/` and `.githooks/` |

Golden corpus per Gatling version under testdata/corpus/, each run committed together with the report Gatling produced for it (captured at recording time or never); decoder output compared byte for byte against the recorded record stream, statistics against that run's own Gatling report within a documented tolerance; chunked and whole-file reads must agree; race detector always on; coverage floor 90 percent for decoder packages, 80 percent overall.

## Boundaries

**Always:** preserve backward compat for published public APIs and any downstream consumers. `go.mod` = dependency truth, `.github/workflows/` = CI/release truth.

**Ask first**, when the task or its spec does not already say so: a new or upgraded dependency, a breaking change of a published API or a serialized format, a change of how a release is built or published, a licence change, a change of the observable behaviour of an exported identifier. Others depend on these, and a published version cannot be taken back. With no one to answer, leave that part undone and say so in the answer.

**Never:** write explanatory comments inside function, method, or test bodies (comments are strictly for package/declaration documentation and mandatory tool directives); when changing code that holds such a comment, remove it and rework the code it excuses.

## Breaking change on purpose

A change that breaks galaxio-cli is merged after galaxio-cli has followed it. Prepare the change of galaxio-cli on a branch
there, put the name of that branch into `.github/galaxio-cli.ref` in the pull request here, and label the pull request
`breaking`. After parsec is released and galaxio-cli has merged its change, set the file back to `main`.

## Release

The maintainer releases from `galax-io/galaxio-sdlc-backlog` (BCKLG-1297): `scripts/release-build.sh <milestone>` for the
release of a business milestone, the next minor `vX.Y.0`, or `scripts/release.sh parsec [vX.Y.Z]` for this repository alone;
a patch is tagged on `release/X.Y.0` after a cherry-pick. Both require the checks of CI green on the commit they tag and
then push the tag. The pushed `vX.Y.Z` tag starts `release.yml`: it refuses a tag that is not on `main` or `release/X.Y.0`
and makes the GitHub Release with git-cliff's notes. A tag starts the `release.yml` of the commit it names, so a
`release/X.Y.0` cut before this workflow had its tag trigger gets `release.yml` and `cliff.toml` cherry-picked first. A
publication that did not finish is started again by hand: `release.yml` with the existing tag.

Before a release whose decoders changed since the measurement in `scripts/read-speed.tsv`, run
`scripts/read-speed.sh measure` on the machine named there, with nothing else loading it, and merge the result: the README
shows it. The tag comes after, because it is set on what `main` holds.

What a release publishes: the tag, which the Go module proxy serves, and its GitHub Release; its notes come from git-cliff (`cliff.toml`).
