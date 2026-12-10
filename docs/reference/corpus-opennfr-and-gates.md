# Corpus, OpenNFR, and quality gates

## Golden corpus (`testdata/corpus/gatling/`)

Each supported Gatling version has an unmodified recording captured from `testdata/corpus/gatling/simulation/` (`io.galaxio.parsec.corpus.CorpusSimulation`) against the local HTTP stub (`testdata/corpus/gatling/simulation/stub/main.go` on `127.0.0.1:8089`).

### Committed corpus entries

| Directory | Gatling version | Format | Artefacts kept beside `simulation.log`, `records.golden`, `RECORDING.md` |
|---|---|---|---|
| `3.11.5/` | 3.11.5 | Text | `global_stats.json`, `stats.json` (pre-v0.0.5 36-request probe) |
| `3.12.0/` | 3.12.0 | Text | `global_stats.json`, `stats.json` (pre-v0.0.5 36-request probe) |
| `3.13.1/` | 3.13.1 | Binary | `console.txt`, `index.html`, `js/{all_sessions.js,assertions.xml,global_stats.json,stats.js,stats.json}` |
| `3.14.9/` | 3.14.9 | Binary | `console.txt`, `index.html` (tables baked into HTML; JSON removed in Gatling 3.14.0) |
| `3.15.1/` | 3.15.1 | Binary | `console.txt`, `index.html` |

`testdata/corpus/gatling/lastrun/` holds a recorded `lastRun.txt` multi-simulation Maven fixture for `gatling/run` integration tests.

### Report verification rules

- **Record stream:** decoded records are compared field for field against `records.golden` (zero tolerance).
- **Counts:** `Total`, `OK`, and `KO` counts are compared against every available account (`stats.json`, `js/stats.json`, `global_stats.json`, `js/global_stats.json`, `index.html`, `console.txt` via `internal/corpus`) with zero tolerance.
- **Rates:** mean requests/sec are compared at the printed precision of each artefact (and within Gatling's 1-second whole-second ceiling span).

## OpenNFR integration

The corpus probe states its expectations once for text-format Gatling lines (`<= 3.12.x`) in [testdata/corpus/gatling/simulation/src/test/resources/nfr.yaml](../../testdata/corpus/gatling/simulation/src/test/resources/nfr.yaml):

- **Document type:** `apiVersion: opennfr.io/v1`, `kind: RequirementSet`, `metadata.name: parsec-corpus-probe`.
- **Renderer (`<= 3.12.x`):** `testdata/corpus/gatling/simulation/src/test/scala-opennfr/io/galaxio/parsec/corpus/CorpusAssertions.scala` renders assertions via `org.galaxio.gatling.assertions.opennfr.OpenNfrAssertions.fromYaml` (`gatling-picatinny`).
- **Plain DSL (`>= 3.13.0`):** `testdata/corpus/gatling/simulation/src/test/scala-plain/io/galaxio/parsec/corpus/CorpusAssertions.scala` states the same criteria in Gatling's native DSL, selected by `build.sbt` (see [About version gating and the golden corpus](../explanation/version-gating-and-golden-corpus.md)).
- **Schema gate (`nfr` job in `.github/workflows/verify.yml`):**
  - Validates `nfr.yaml` against `https://raw.githubusercontent.com/galax-io/opennfr/v0.8.0/schema/opennfr.io/v1/requirementset.schema.json` using `jsonschema==4.26.0` and `PyYAML==6.0.3` via `uv`.
  - Verifies `diff -u` parity between `testdata/corpus/gatling/simulation/src/test/resources/nfr.yaml` and `specs/003-canonical-model/contracts/nfr.yaml`.

## CI, quality, and release gates

### PR and push gates (`.github/workflows/ci.yml` + `verify.yml`)

`ci.yml` runs `changes` → `gates` (`verify.yml`) → `verify`. When all changed files match `(\.md$|^docs/|^specs/|^\.specify/)`, `gates` is skipped and `verify` reports green.

| Gate / job | Command or script | Enforced rule |
|---|---|---|
| `quick` | `gofmt -l .`, `go mod tidy && git diff --exit-code`, `go vet ./...`, `go build ./...` | Zero formatting diffs, tidy `go.mod`, clean vet/build |
| `quick` sentinels | `test -f "$d/go.mod"` for `specs`, `.specify`, `.claude` | Process directories stay excluded from consumer module downloads |
| `quick` pins | `bash scripts/check-pins.sh` | Actions pinned to 40-char SHAs with `# vX.Y.Z`; images by `@sha256:`; no `${{ }}` in `run:`, `script:`, `args:`, or `entrypoint:` |
| `quick` shell tests | `scripts/*_test.sh`, `.githooks/*_test.sh` (minimum 6 suites) | Hermetic bash suites pass |
| `lint` | `golangci-lint` `v2.12.2` with `.golangci.yml` | Zero findings across all build tags (`integration`, `canary`) |
| `e2e` | `go test -tags=integration -race -shuffle=on -count=1 -skip 'PeakMemory$' -json ./...` + `scripts/e2e-inventory.sh` | Corpus tests pass and non-zero cases executed |
| `e2e` memory | `go test -tags=integration -count=1 -run 'PeakMemory$' ./...` | Peak heap stays within budget (without `-race`) |
| `canary` | `.github/workflows/gatling-canary.yml` | Runs live Gatling (`3.11.5`, `3.12.0`, `3.13.1`, `3.14.9`, `3.15.1`), checks reports, cross-version/format parity, and supported-range bounds |
| `fuzz` | `.github/workflows/fuzz.yml` (`90s` on PRs; nightly in `fuzz-nightly.yml`) | Discovers and runs every `^Fuzz` target |
| `nfr` | `.github/workflows/verify.yml` (`nfr` job) | `nfr.yaml` matches spec mirror and validates against OpenNFR `v0.8.0` schema |
| `deps` | `go list -deps` on `./model/...` and `./gatling/...` | Standard library and intra-module imports only |
| `vuln` | `go run golang.org/x/vuln/cmd/govulncheck@v1.7.0 ./...` | No reachable vulnerabilities |
| `compat` | `gorelease` + `scripts/check-compat.sh` (PRs only) | Incompatible API changes fail unless PR has `breaking` label and `[Unreleased]` `CHANGELOG.md` entry |
| `coverage` | `scripts/check-coverage.sh --enforce` | `>= 90%` per `*/model/*` and `*/gatling/*` package; `>= 80%` module overall |

### Corpus recording and release automation

- **Corpus recording (`.github/workflows/record-corpus.yml`):** `workflow_dispatch` with `version` (`^[0-9]+\.[0-9]+\.[0-9]+$`) runs `CorpusSimulation`, captures `console.txt`, retains version-appropriate report files, generates `records.golden` via `TestGolden`, scaffolds `RECORDING.md`, and uploads `corpus-entry-<version>` without committing.
- **Release workflow (`.github/workflows/release-build.yml` + `scripts/release-phase.sh`):** two maintainer-dispatched phases (`prepare` and `publish`) using `release/X.Y.0` branches cut from `main` and `git-cliff` (`v2.14.2`) with `cliff.toml`.
