---
detected_at: 64220d0
ecosystems: [go, shell]
default: go
stacks:
  go:
    cwd: .
    runner: testing
    single: null
    file: 'go test -race -count=1 -v "./$(dirname "{file}")"'
    suite: "go test -race -shuffle=on ./..."
    watch: null
    coverage: 'f="$(mktemp)" && go test -tags=integration -count=1 -skip '\''PeakMemory$'\'' -coverpkg=./... -coverprofile="$f" ./... >/dev/null && bash scripts/check-coverage.sh --enforce "$f"; rc=$?; rm -f "$f"; exit $rc'
    mutation: null
    acceptance: "go test -tags=integration -race -shuffle=on -count=1 -skip 'PeakMemory$' ./..."
    property: null
    contract: null
    approval: null
    test_glob: "**/*_test.go"
    exemplar:
      unit: model/item_test.go
      acceptance: gatling/binary/golden_test.go
    helpers:
      - gatling/binary/helpers_test.go
  shell:
    cwd: .
    runner: bash
    single: null
    file: "bash {file}"
    suite: 'rc=0; for t in scripts/*_test.sh .githooks/*_test.sh; do bash "$t" || rc=1; done; [ "$rc" = 0 ]'
    watch: null
    coverage: null
    mutation: null
    acceptance: null
    property: null
    contract: null
    approval: null
    test_glob: "{scripts,.githooks}/*_test.sh"
    exemplar:
      unit: scripts/check-speckit_test.sh
    helpers: []
verified: [file, suite, coverage, acceptance]
suite_baseline: green
suite_seconds: 29
---

# TDD Stack Profile

## Conventions to match

### Go (`cwd: .`)

- Tests are table-driven using the standard-library `testing` package (`model/` and `gatling/` MUST remain stdlib-only per Constitution Principle IV).
- Race detector is always on (`go test -race -shuffle=on ./...`).
- Golden-corpus integration tests sit behind `//go:build integration` and read real recorded artefacts under `testdata/corpus/` (`gatling/binary/helpers_test.go` provides `codec` (the `gatlingtest.Codec` of that package: `codec.Dirs`, `codec.Canonical`, `codec.FoldRecords`, `codec.FoldPositions`, from `internal/gatlingtest`), `openCorpus`, `repoPath`, and `format`). `PeakMemory$` benchmarks/tests run separately (`go test -tags=integration -count=1 -run 'PeakMemory$' ./...`).
- Mutation spot-check tests already exist in codec packages (`gatling/binary/mutation_test.go`, `gatling/text/mutation_test.go`) alongside stdlib `testing.F` fuzz targets (`gatling/binary/fuzz_test.go`).
- Coverage floors (Constitution Principle III): `90%` for decoder packages (`model/`, `gatling/...`) and `80%` overall, enforced via `scripts/check-coverage.sh --enforce`.
- Exemplars: `model/item_test.go` (stdlib table-driven unit tests), `gatling/binary/golden_test.go` (integration corpus byte-for-byte comparison).

### Shell (`cwd: .`)

- Every script under `scripts/` and `.githooks/` ships with a hermetic `*_test.sh` suite (`scripts/check-compat_test.sh`, `scripts/check-coverage_test.sh`, `scripts/check-pins_test.sh`, `scripts/check-speckit_test.sh`, `scripts/release_workflow_test.sh`, `.githooks/post-checkout_test.sh`).
- Exemplar: `scripts/check-speckit_test.sh`.

## Notes and constraints

- **Observed baselines (green):** Go unit suite passed (`4s` warm with cached `go1.26.8` toolchain; first run downloaded `go1.26.8` in `27s`); integration corpus suite (`-tags=integration -skip 'PeakMemory$'`) passed (`4s`, hermetic over committed `testdata/corpus/`); `scripts/check-coverage.sh --enforce` passed with `overall 93.6%` (`model 97.5%`, `gatling 99.1%`, `gatling/binary 99.0%`, `gatling/run 96.4%`, `gatling/simlog 91.0%`, `gatling/text 98.0%`); all `6` shell suites passed (`159` assertions, `0` failed in `25s`). Total warm verification time (`4s` Go unit + `25s` shell) = `29s`; Go unit runs take `4s`, so per-cycle unit runs are fast.
- **Go `single: null` and package-scoped `file`:** Go compiles a package rather than an isolated `*_test.go` file, so `file` targets `./$(dirname "{file}")`. When `go test -run '^NonExistent$'` matches zero tests, it prints `testing: warning: no tests to run` and **exits 0**, so `single` is recorded as `null` and the inner loop runs the file's package via `file:`. Targeted manual runs can still pass `-run '^TestName$'` against a verified `=== RUN` header (`TestBoundsFollowTheReportsRule` ran 8 subtests cleanly).
- **Unverified optional Go commands:** `PeakMemory$` tests and `PARSEC_CANARY_RUNS` (`-tags=canary`) were not executed in setup.
- **Shell `single: null`:** Bash test suites execute whole files via `file: bash {file}`.
- **Missing capabilities (`null`):** No automated mutation runner (`gremlins` / `go-mutesting`) or property-based library (`rapid` / `gopter`; repo uses stdlib `testing.F` fuzzing instead). Use deliberate-mutant spot checks and boundary example tests during verification.
