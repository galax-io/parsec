# How to record a new Gatling version and widen the supported range

Use this guide when a new Gatling release is available and you want to capture a golden corpus entry and optionally widen `SupportedVersions()`.

## 1. Dispatch the corpus recording workflow

Trigger `.github/workflows/record-corpus.yml` with the three-component `MAJOR.MINOR.PATCH` release version and download the resulting artifact:

```bash
gh workflow run record-corpus.yml -f version=3.16.0
gh run download <run-id> -n corpus-entry-3.16.0 -D testdata/corpus/gatling/3.16.0/
```

- If the workflow fails because you are iterating on a probe or format change locally, run the manual fallback documented in [testdata/corpus/gatling/simulation/README.md](../../testdata/corpus/gatling/simulation/README.md): start `go run ./testdata/corpus/gatling/simulation/stub`, run `sbt -Dgatling.version=<version> "Gatling/testOnly io.galaxio.parsec.corpus.CorpusSimulation"` while teeing stdout/stderr to `console.txt`, copy the version-appropriate report files, and generate `records.golden` with:

  ```bash
  go test -tags=integration -count=1 ./gatling/binary/ -run '^TestGolden/3\.16\.0$' -update
  ```

  (Use `./gatling/text/` if the version writes a text `simulation.log`.)

- Do not attempt to record Gatling `3.13.0`; it fails to read back assertion records and produces no report.

## 2. Finish `RECORDING.md`

Edit the scaffolded `testdata/corpus/gatling/<version>/RECORDING.md` before committing:

1. Remove the `INCOMPLETE` notice.
2. Under **What was checked at capture time**, record which artefacts carry the run's numbers (`index.html`, `console.txt`, or `js/*.json`), the verified request/group/user/error counts, and any tool-side absences.
3. Under **What is kept, and what is not**, confirm that render-only assets (`js/highstock.js`, `js/jquery-*.js`, `js/bootstrap.min.js`, `js/highcharts-more.js`, `style/`) were excluded and why.

Use [testdata/corpus/gatling/3.15.1/RECORDING.md](../../testdata/corpus/gatling/3.15.1/RECORDING.md) as the reference template.

## 3. Widen the codec range (when adopting the version)

If you are widening the verified range (rather than adding an intermediate entry inside the existing range):

1. Update `maxVersion` (or `minVersion`) in `gatling/text/parse.go` or `gatling/binary/capability.go` in the same change as the new corpus directory.
2. Add the version to the default `versions` matrix in `.github/workflows/gatling-canary.yml` so `TestCanaryCoversSupportedRange` passes.
3. Update `README.md` and [Gatling formats and decoders](../reference/gatling-formats-and-decoders.md) if the documented range changed.

## 4. Verify before opening the PR

Run the integration corpus tests (and canary tests if you have the fresh run directory):

```bash
go test -tags=integration -race -shuffle=on -count=1 -skip 'PeakMemory$' ./...
```

See [Corpus, OpenNFR, and quality gates](../reference/corpus-opennfr-and-gates.md) for the full CI verification matrix.
