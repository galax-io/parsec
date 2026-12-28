# Contributing to parsec

Thank you for contributing to `parsec`. For repository conventions and governance rules, see [AGENTS.md](AGENTS.md) and [`.specify/memory/constitution.md`](.specify/memory/constitution.md). To report a vulnerability privately, see [SECURITY.md](SECURITY.md).

## 1. Set up hooks once per clone

The pre-commit hook (`.githooks/pre-commit`) delegates staged formatting (`shfmt -i 2 -ci -w` for `*.sh` and `gofmt -w` for `*.go`) and Go linting (`go vet`, `golangci-lint run`) to `lefthook` via [`lefthook.yml`](lefthook.yml). Install the hook prerequisites first (on macOS with Homebrew: `brew install lefthook shfmt golangci-lint`), then enable `.githooks/` for the clone:

```bash
scripts/install-hooks.sh
```

`scripts/install-hooks.sh` sets `git config core.hooksPath .githooks` and marks the hook scripts executable, enabling both `.githooks/pre-commit` and `.githooks/post-checkout`.

## 2. Run formatting, vet, build, lint, and unit tests

Before every commit:

```bash
gofmt -w .
test -z "$(gofmt -l .)" && go vet ./...
go build ./... && go test -race -shuffle=on ./...
```

- Run `golangci-lint run` (`v2.12.2` in CI, configured by [`.golangci.yml`](.golangci.yml)).
- Check dependency hygiene: `go mod tidy && git diff --exit-code`. `model/` and `gatling/` must depend on the standard library (plus intra-module packages) only.

## 3. Run golden-corpus integration and peak-memory checks

Run the golden-corpus integration suite without cached verdicts:

```bash
go test -tags=integration -race -shuffle=on -count=1 -skip 'PeakMemory$' ./...
```

Run the multi-gigabyte bounded-memory tests separately without `-race` (so race instrumentation does not skew `HeapAlloc` measurements):

```bash
go test -tags=integration -count=1 -run 'PeakMemory$' ./...
```

## 4. Check coverage floors

Generate a module-wide coverage profile and enforce the `90%` (`model/`, `gatling/...`) and `80%` (overall) floors:

```bash
f="$(mktemp)"
go test -tags=integration -count=1 -skip 'PeakMemory$' -coverpkg=./... -coverprofile="$f" ./...
bash scripts/check-coverage.sh --enforce "$f"
```

## 5. Run shell, Spec Kit, and fuzz checks

When modifying workflows, scripts, or decoders:

```bash
bash scripts/check-pins.sh
bash scripts/check-speckit.sh
rc=0; for t in scripts/*_test.sh .githooks/*_test.sh; do bash "$t" || rc=1; done; [ "$rc" = 0 ]
```

To run a fuzz target (pass `-run '^$'` so unit tests do not consume the fuzz budget):

```bash
go test -list '^Fuzz' ./...
go test -run '^$' -fuzz '^FuzzDetect$' -fuzztime 90s ./gatling/
```

To read runs of a real Gatling, as the canary does:

```bash
PARSEC_CANARY_RUNS="<version>=<run dir>;..." go test -tags=canary ./...
```

## 6. Check galaxio-cli with your change

With galaxio-cli checked out next to this repository:

```bash
bash scripts/check-galaxio-cli.sh test ../galaxio-cli
```

## 7. Compare the parse speed with `main`

When you change a decoder, compare your checkout with `origin/main` before you push. Close what loads the machine: both versions are measured on it, in turns.

```bash
git fetch origin main
for codec in text binary; do
  d="$(mktemp -d)"
  scripts/check-speed.sh measure "$codec" origin/main "$d" && scripts/check-speed.sh judge "$codec" "$d"
done
```

On a pull request the `speed` job makes the same comparison. It fails when a benchmark takes over 15% more time, or makes over 15% more allocations, than on the base branch:

- **You did not expect the slowdown:** run the commands above, then profile the benchmark the job names.
- **The slowdown is deliberate:** say why in the description of the pull request, label it `slower`, then push a commit. The label takes effect only in a new run: re-running the failed job does not see it.
- **Your benchmarks do not build or run on the base**, because they need an API or a file it does not have: keep them on what both versions have, or treat it as a deliberate slowdown.
- **The job says the check did not happen** (exit status 2): read the reason it prints and fix that. The label does not help here.

`scripts/check-speed.sh --help` lists the options and exit statuses.

## 8. Record a new Gatling version and widen the supported range

Each supported Gatling version has a recording under `testdata/corpus/gatling/<version>/` captured from [`testdata/corpus/gatling/simulation/`](testdata/corpus/gatling/simulation/README.md) against the local HTTP stub (`testdata/corpus/gatling/simulation/stub/main.go` on `127.0.0.1:8089`). A recording is committed unmodified; the one exception is that the recording machine's paths in `console.txt` are replaced with `/path/to/…` placeholders.

1. **Capture the corpus entry:** dispatch `.github/workflows/record-corpus.yml` with the three-component `MAJOR.MINOR.PATCH` version and download the resulting artifact:

   ```bash
   gh workflow run record-corpus.yml -f version=3.16.0
   gh run download <run-id> -n corpus-entry-3.16.0 -D testdata/corpus/gatling/3.16.0/
   ```

   For local iteration, follow the manual procedure in [testdata/corpus/gatling/simulation/README.md](testdata/corpus/gatling/simulation/README.md) and generate `records.golden` with:

   ```bash
   go test -tags=integration -count=1 ./gatling/binary/ -run '^TestGolden/3\.16\.0$' -update
   ```

   (Use `./gatling/text/` if the version writes a text `simulation.log`.) Do not attempt to record Gatling `3.13.0`; it fails to read back assertion records and produces no report.

2. **Finish `RECORDING.md`:** edit the scaffolded `testdata/corpus/gatling/<version>/RECORDING.md` before committing (remove the `INCOMPLETE` notice, record which artefacts carry the run's numbers and verified counts under **What was checked at capture time**, and confirm render-only assets were excluded under **What is kept, and what is not**), using [testdata/corpus/gatling/3.15.1/RECORDING.md](testdata/corpus/gatling/3.15.1/RECORDING.md) as the reference template.

3. **Widen the codec range (when adopting the version):**
   - Update `minVersion` / `maxVersion` in `gatling/text/parse.go` or `gatling/binary/capability.go` in the same change as the new corpus directory.
   - Add the version to the default `versions` matrix in `.github/workflows/gatling-canary.yml` so `TestCanaryCoversSupportedRange` passes.
   - Update [README.md](README.md) and [Gatling formats and decoders](docs/reference/gatling-formats-and-decoders.md) if the documented range changed.

4. **Verify before opening the PR:**

   ```bash
   go test -tags=integration -race -shuffle=on -count=1 -skip 'PeakMemory$' ./...
   ```
