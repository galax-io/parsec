# parsec — Agent Guide

Load-test result primitives in Go: one canonical model for Gatling, JMeter, k6, Locust and Yandex.Tank results, consumed by galaxio-cli, the comet sidecar and the Galaxio backend; the public decoder API is compatibility-sensitive. Gatling is implemented; the other tools follow.

## Role

Principal Engineer: Go, binary and text format decoding, streaming parsers, load-testing result primitives. The principles of this repository are in `.specify/memory/constitution.md`.

## Stack

Go 1.25, standard library only in model/ and gatling/, and no third-party module pre-approved anywhere; stdlib testing with table-driven tests and golden files under testdata/

## Commands

```bash
# hooks         scripts/install-hooks.sh once per clone (brew install lefthook shfmt golangci-lint); the hook runs lefthook.yml, CI checks the same
# test          go test ./...
# release-check test -z "$(gofmt -l .)" && go vet ./...
# release-check go mod tidy && git diff --exit-code
# release-check go build ./... && golangci-lint run
# release-check bash scripts/check-pins.sh
# release-check rc=0; for t in scripts/*_test.sh .githooks/*_test.sh; do bash "$t" || rc=1; done; [ "$rc" = 0 ]
# release-check go test -tags=integration -race -shuffle=on -count=1 -skip 'PeakMemory$' ./...
# release-check go test -tags=integration -count=1 -run 'PeakMemory$' ./...
# release-check f="$(mktemp)" && go test -tags=integration -count=1 -skip 'PeakMemory$' -coverpkg=./... -coverprofile="$f" ./... && bash scripts/check-coverage.sh --enforce "$f"
# integration   go test -tags=integration ./...
# canary        PARSEC_CANARY_RUNS="<version>=<run dir>;..." go test -tags=canary ./...
# fuzz          go test -run '^$' -fuzz '^<Target>$' -fuzztime 90s ./<pkg>/   # -run '^$' or the tests spend the budget
# fuzz list     go test -list '^Fuzz' ./...                                   # what CI's matrix discovers
```

A change is done when the tests above pass and the jobs of `lefthook.yml`, the formatters and linters, find nothing; run them by hand where the hook does not run. The `# release-check` lines are what the release checks besides: run one when the change touches what it checks.

## Structure

model/ -> canonical result types and the primitives a consumer computes from; gatling/ -> the wire records and the version gate; gatling/text/, gatling/binary/ -> the two simulation.log codecs; gatling/simlog/ -> opens a log of either format, the entry point; gatling/run/ -> finding which run to read; internal/ -> shared helpers; testdata/corpus/ -> golden logs per tool and version; docs/ -> user documentation. The jmeter/, k6/, locust/ and phout/ adapters are not there yet.

## Architecture

model/ is the source of truth for every consumer; each tool package converts that tool's artefacts into model types and declares through Capabilities what the source cannot provide. This module computes no statistic — no count, mean, percentile, range or series: it owns the definitions a consumer computes from (what a failure is, what a request position is, where a run begins and ends) and galaxio-cli owns the arithmetic. The Gatling log format is external, undocumented and has already changed once, so every read is version-gated.

## Test Model

The test strategy is the constitution's Principle III; this is how each layer runs.

| Layer | What it covers | Run |
|---|---|---|
| unit | one package: table-driven tests on stdlib `testing` | `go test ./...` |
| golden corpus | recorded runs under `testdata/corpus/`, behind the `integration` build tag | `go test -tags=integration ./...` |
| peak memory | `PeakMemory` tests, run apart and without the race detector | `go test -tags=integration -count=1 -run 'PeakMemory$' ./...` |
| fuzz | the `Fuzz*` targets | the `# fuzz` lines above |
| canary | a real Gatling run, behind the `canary` build tag | the `# canary` line above |
| shell | hermetic suites of `scripts/` and `.githooks/` | `bash <dir>/<name>_test.sh` |

Golden corpus per Gatling version under testdata/corpus/, each run committed together with the report Gatling produced for it (captured at recording time or never); decoder output compared byte for byte against the recorded record stream, statistics against that run's own Gatling report within a documented tolerance; chunked and whole-file reads must agree; race detector always on; coverage floor 90 percent for decoder packages, 80 percent overall.

## Boundaries

**Always:** preserve backward compat for published public APIs and any downstream consumers. `go.mod` = dependency truth, `.github/workflows/` = CI/release truth.

**Ask first**, when the task or its spec does not already say so: a new or upgraded dependency, a breaking change of a published API or a serialized format, a change of how a release is built or published, a licence change, a change of the observable behaviour of an exported identifier. Others depend on these, and a published version cannot be taken back. With no one to answer, leave that part undone and say so in the answer.

**Never:** write explanatory comments inside function, method, or test bodies (comments are strictly for package/declaration documentation and mandatory tool directives); when changing code that holds such a comment, remove it and rework the code it excuses.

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
