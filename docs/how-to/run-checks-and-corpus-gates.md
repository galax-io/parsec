# How to run local verification, corpus, and coverage checks

Use this guide when developing or reviewing changes in `parsec` to run the same checks CI enforces before pushing.

## 1. Set up hooks once per clone

Install `lefthook` hooks and enable the local tag gate:

```bash
scripts/install-hooks.sh
git config core.hooksPath .githooks
```

## 2. Run formatting, vet, build, and unit tests

Before every commit:

```bash
gofmt -w .
test -z "$(gofmt -l .)" && go vet ./...
go build ./... && go test -race -shuffle=on ./...
```

- If you have `golangci-lint` (`v2.12.2` in CI) installed, run `golangci-lint run`.
- To check dependency hygiene: `go mod tidy && git diff --exit-code`.

## 3. Run corpus end-to-end and peak-memory checks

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

## 5. Run shell gates and fuzz targets

When modifying workflows or scripts:

```bash
bash scripts/check-pins.sh
rc=0; for t in scripts/*_test.sh .githooks/*_test.sh; do bash "$t" || rc=1; done; [ "$rc" = 0 ]
```

To run a fuzz target (pass `-run '^$'` so unit tests do not consume the fuzz budget):

```bash
go test -list '^Fuzz' ./...
go test -run '^$' -fuzz '^FuzzDetect$' -fuzztime 90s ./gatling/
```

See [Corpus, OpenNFR, and quality gates](../reference/corpus-opennfr-and-gates.md) for the complete list of CI jobs and thresholds.
