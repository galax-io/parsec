# Packages and public API

`github.com/galax-io/parsec` requires **Go 1.25** or newer (`toolchain go1.26.8` in [go.mod](../../go.mod)).

Per-identifier documentation is published via godoc at [pkg.go.dev/github.com/galax-io/parsec](https://pkg.go.dev/github.com/galax-io/parsec). The exported identifiers are listed in [testdata/api/surface.txt](../../testdata/api/surface.txt).

## Public packages

| Import path | Exported identifiers | Dependency boundary | Role | Godoc |
|---|---|---|---|---|
| `github.com/galax-io/parsec` | 0 | — | Module root overview and documentation tests | [root](https://pkg.go.dev/github.com/galax-io/parsec) |
| `github.com/galax-io/parsec/model` | 116 | Standard library only | Canonical load-test result types and folding primitives | [model](https://pkg.go.dev/github.com/galax-io/parsec/model) |
| `github.com/galax-io/parsec/gatling/run` | 16 | Standard library only; zero intra-module imports | Locating a Gatling run directory and `simulation.log` | [gatling/run](https://pkg.go.dev/github.com/galax-io/parsec/gatling/run) |
| `github.com/galax-io/parsec/gatling/simlog` | 17 | Standard library + intra-module packages (`gatling`, `gatling/text`, `gatling/binary`, `model`) | Format-detecting entry point (`NewRunReader`, `OpenRun`, `NewReader`, `Supported`) | [gatling/simlog](https://pkg.go.dev/github.com/galax-io/parsec/gatling/simlog) |
| `github.com/galax-io/parsec/gatling` | 108 | Standard library + intra-module package (`model`) | Shared Gatling wire records, `Format` detection, `Version`, `Policy`, errors | [gatling](https://pkg.go.dev/github.com/galax-io/parsec/gatling) |
| `github.com/galax-io/parsec/gatling/text` | 13 | Standard library + intra-module packages (`gatling`, `model`) | Gatling 3.11.5–3.12.0 tab-separated `simulation.log` decoder | [gatling/text](https://pkg.go.dev/github.com/galax-io/parsec/gatling/text) |
| `github.com/galax-io/parsec/gatling/binary` | 13 | Standard library + intra-module packages (`gatling`, `model`) | Gatling 3.13.1–3.15.1 binary `simulation.log` decoder | [gatling/binary](https://pkg.go.dev/github.com/galax-io/parsec/gatling/binary) |

### Internal and unimplemented packages

- Packages under `internal/` are unimportable outside this module and carry no compatibility guarantee.
- Only the `gatling` tool family is implemented on `main`. `jmeter/`, `k6/`, `locust/`, and `phout/` packages do not exist in this repository yet.
- `go.mod` declares zero third-party module dependencies; `./model/...` and `./gatling/...` are enforced standard-library-only (modulo intra-module packages) by CI.

## API stability contract

All 283 exported identifiers across the six public subpackages listed in [testdata/api/surface.txt](../../testdata/api/surface.txt) are compatibility-governed. `v0.1.0` froze the first 275 of them:

- Changing an exported signature or observable behaviour, or adding a method to `model.RunReader`, `simlog.RecordReader` or `simlog.RunReader`, is a breaking change.
- Below `v1.0.0`, breaking changes require a spec entry, a `CHANGELOG.md` entry under `[Unreleased]`, and a `MINOR` release; superseded identifiers remain functional behind a `// Deprecated:` comment for at least one `MINOR` release.
- `PATCH` releases change no exported signatures and no observable behaviour.
- **Deprecated:** `simlog.Support.Readable` is always `true` because every entry returned by `simlog.Supported()` describes a format this module reads; checks on it can be dropped. The field remains in the API.

## Cross-cutting reader contracts

### Concurrency

Every reader and interface (`model.RunReader`, `text.Reader`, `text.RunReader`, `binary.Reader`, `binary.RunReader`, `simlog.RecordReader`, `simlog.RunReader`) is **not safe for concurrent use** and must be called from **one goroutine at a time**. Calls to `Next` mutate unsynchronised internal state and string tables (including a Go `map` in `gatling/text`).

### Slice aliasing and ownership

- `gatling.Record.Groups`, `model.Sample.Groups`, and `model.GroupSample.Groups` point into an internal scratch slice reused across `Next()` calls and sealed with zero spare capacity (`len == cap`). Values are valid only until the next `Next()` call; copy the slice (or call `Sample.Position()` / `GroupSample.Position()`) to retain across items.
- `RunReader.Run()`, `Reader.Assertions()`, and `Reader.Warnings()` return cloned slices; mutating them does not affect the reader.
- `gatling.Record` string fields are immutable.

### Reading a run

`model.RunReader` is what a consumer accepts: `Run() model.Run` and `Next() (model.Item, error)`, whichever tool recorded the run. `simlog.RunReader`, `text.RunReader` and `binary.RunReader` satisfy it without an adapter.

`simlog.OpenRun` is `simlog.NewRunReader` that also returns the log's `gatling.Format`. Beside any error the reader is `nil`, and the format is `gatling.FormatUnknown` until the log has been identified and the log's own format after that: for a version refusal, and also for a header that is cut short or damaged or a source that failed only then.

`model.RunReader` promises a complete `Run()` only once `Next` has returned an error, because a source may learn part of the description on the way: after a clean end it is the whole description, after a truncation it is what the source stated before the cut, and after damage or a source failure nothing is promised about it. The Gatling readers promise more: their `Run()` is complete before the first item and does not change.

### Terminal read states

Every read ends in one of four ways, named as in the [glossary](../../GLOSSARY.md). Once any error (including `io.EOF`) is returned, every subsequent `Next()` call on that reader returns the same error:

| Ending | `errors.Is` matches | Details, with `errors.As` | Delivered prior items/records |
|---|---|---|---|
| Clean end: the log ended at a record/line boundary | `io.EOF` | — | Complete run |
| Truncation: the bytes ran out inside a record/line | `model.ErrTruncated` | `*gatling.TruncationError` | Valid prefix recorded before the cut |
| Damage: a record cannot be decoded | `model.ErrDamaged` | `*gatling.SyntaxError` | Invalid as a total; do not aggregate |
| Source failure: the stream returned an error of its own | none of the three | the source's own error | Invalid as a total; do not aggregate |

Ask `errors.Is` first and reach for `errors.As` afterwards. A source failure preserves the cause's text and every wrapped error for `errors.Is` and `errors.As`, with three exceptions: `errors.Is` returns `false` for `io.EOF`, `model.ErrTruncated` and `model.ErrDamaged`, whatever the cause holds. A broken transport or truncated compressed stream is therefore never mistaken for an ending of the log, but `errors.As` may still find a `*gatling.TruncationError` or `*gatling.SyntaxError` that belongs to another log. A source returning `(0, nil)` 100 consecutive times fails with `io.ErrNoProgress`.

A refusal to open is not an ending: `*gatling.FormatError`, `*gatling.UnsupportedFormatError`, `*gatling.VersionError` and `*gatling.UnverifiedError` match none of the three. A log cut short or damaged inside its header does match its mark when it is opened, and there is no reader, so there is no beginning of a run to use.

## Error and warning taxonomy

| Type / sentinel | Package | When returned | Key fields |
|---|---|---|---|
| `*gatling.FormatError` | `gatling` | Leading bytes do not match text or binary `simulation.log` | `Head []byte`, `Short bool` |
| `*gatling.UnsupportedFormatError` | `gatling` | Stream is a recognised Gatling format that the chosen reader does not decode | `Format Format`, `Head []byte` |
| `*gatling.VersionError` | `gatling` | Version is below `Min` (`Parsed: true`) or not a plain `MAJOR.MINOR.PATCH` release (`Parsed: false`) | `Found`, `Version`, `Parsed`, `Min`, `Max` |
| `*gatling.UnverifiedError` | `gatling` | Version is above `Max` and `gatling.WithStrict()` was passed | `Version`, `Min`, `Max` |
| `*gatling.SyntaxError` | `gatling` | Malformed header, record, or limit exceeded; matches `model.ErrDamaged` | `Line` (text), `Offset` (binary), `Format`, `Expected`, `Found` |
| `*gatling.TruncationError` | `gatling` | Stream ended mid-record or mid-line; matches `model.ErrTruncated` | `Line` (text), `Offset` (binary), `Format`, `Expected`, `Dropped` |
| `model.ErrTruncated` | `model` | Never returned bare by a Gatling reader; the mark a truncation matches | — |
| `model.ErrDamaged` | `model` | Never returned bare by a Gatling reader; the mark damage matches | — |
| `run.ErrNoPath` | `gatling/run` | `run.Find("")` called with an empty path | — |
| `*run.NotFoundError` | `gatling/run` | Results root does not exist, is not a directory, or contains no run | `Dir string` |
| `gatling.Warning` | `gatling` | Wire-level unverified-version warning from `RecordReader.Warnings()` | `Version gatling.Version`, `Min`, `Max` |
| `model.Warning` | `model` | Canonical unverified-version warning on `model.Run.Warnings` | `Version string`, `Reason string` |

> **Warning:** `gatling.Warning.Version` is an ordered `gatling.Version` struct (`Compare`), whereas `model.Warning.Version` is a tool-agnostic `string`. Do not compare `model.Warning.Version` values lexicographically (`"3.11.0" < "3.9.0"`).
