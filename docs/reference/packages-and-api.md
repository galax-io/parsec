# Packages and public API

`github.com/galax-io/parsec` requires **Go 1.25** or newer (`toolchain go1.26.8` in [go.mod](../../go.mod)).

Per-identifier documentation is published via godoc at [pkg.go.dev/github.com/galax-io/parsec](https://pkg.go.dev/github.com/galax-io/parsec). The frozen `v0.1.0` identifier list is recorded in [testdata/api/surface.txt](../../testdata/api/surface.txt).

## Public packages

| Import path | Exported identifiers | Dependency boundary | Role | Godoc |
|---|---|---|---|---|
| `github.com/galax-io/parsec` | 0 | — | Module root overview and documentation tests | [root](https://pkg.go.dev/github.com/galax-io/parsec) |
| `github.com/galax-io/parsec/model` | 111 | Standard library only | Canonical load-test result types and folding primitives | [model](https://pkg.go.dev/github.com/galax-io/parsec/model) |
| `github.com/galax-io/parsec/gatling/run` | 16 | Standard library only; zero intra-module imports | Locating a Gatling run directory and `simulation.log` | [gatling/run](https://pkg.go.dev/github.com/galax-io/parsec/gatling/run) |
| `github.com/galax-io/parsec/gatling/simlog` | 16 | `gatling`, `gatling/text`, `gatling/binary`, `internal/source`, `model` | Format-detecting entry point (`NewRunReader`, `NewReader`, `Supported`) | [gatling/simlog](https://pkg.go.dev/github.com/galax-io/parsec/gatling/simlog) |
| `github.com/galax-io/parsec/gatling` | 106 | Standard library only | Shared Gatling wire records, `Format` detection, `Version`, `Policy`, errors | [gatling](https://pkg.go.dev/github.com/galax-io/parsec/gatling) |
| `github.com/galax-io/parsec/gatling/text` | 13 | Standard library + `gatling`, `internal/source`, `internal/wire`, `model` | Gatling 3.11.5–3.12.0 tab-separated `simulation.log` decoder | [gatling/text](https://pkg.go.dev/github.com/galax-io/parsec/gatling/text) |
| `github.com/galax-io/parsec/gatling/binary` | 13 | Standard library + `gatling`, `internal/source`, `internal/wire`, `model` | Gatling 3.13.1–3.15.1 binary `simulation.log` decoder | [gatling/binary](https://pkg.go.dev/github.com/galax-io/parsec/gatling/binary) |

### Internal and unimplemented packages

- `internal/corpus`, `internal/exports`, `internal/source`, and `internal/wire` are unexported internal packages and carry no compatibility guarantee.
- Only the `gatling` tool family is implemented on `main`. `jmeter/`, `k6/`, `locust/`, and `phout/` packages do not exist in this repository yet.
- `go.mod` declares zero third-party module dependencies; `./model/...` and `./gatling/...` are enforced standard-library-only (modulo intra-module packages) by CI.

## API stability contract

From `v0.1.0`, all 275 exported identifiers across the six public subpackages listed in [testdata/api/surface.txt](../../testdata/api/surface.txt) are compatibility-governed:

- Changing an exported signature or observable behaviour, or adding a method to `simlog.RecordReader` or `simlog.RunReader`, is a breaking change.
- Below `v1.0.0`, breaking changes require a spec entry, a `CHANGELOG.md` entry under `[Unreleased]`, and a `MINOR` release; superseded identifiers remain functional behind a `// Deprecated:` comment for at least one `MINOR` release.
- `PATCH` releases change no exported signatures and no observable behaviour.

## Cross-cutting reader contracts

### Concurrency

Every reader and interface (`text.Reader`, `text.RunReader`, `binary.Reader`, `binary.RunReader`, `simlog.RecordReader`, `simlog.RunReader`) is **not safe for concurrent use** and must be called from **one goroutine at a time**. Calls to `Next` mutate unsynchronised internal state and string tables (including a Go `map` in `gatling/text`).

### Slice aliasing and ownership

- `gatling.Record.Groups`, `model.Sample.Groups`, and `model.GroupSample.Groups` point into an internal scratch slice reused across `Next()` calls and sealed with zero spare capacity (`len == cap`). Values are valid only until the next `Next()` call; copy the slice (or call `Sample.Position()` / `GroupSample.Position()`) to retain across items.
- `RunReader.Run()`, `Reader.Assertions()`, and `Reader.Warnings()` return cloned slices; mutating them does not affect the reader.
- `gatling.Record` string fields are immutable.

### Terminal read states

Every `Next()` call ends in one of three terminal states; once any error (including `io.EOF`) is returned, every subsequent `Next()` call on that reader returns the same error:

| Ending | Error value | Delivered prior items/records |
|---|---|---|
| Clean end at record/line boundary | `io.EOF` | Complete run |
| Cut short inside a record/line | `*gatling.TruncationError` | Valid prefix recorded before the cut |
| Malformed input or source failure | `*gatling.SyntaxError` or wrapped source error | Invalid as a total; do not aggregate |

Source read failures wrapped by `internal/source.Failed` strip `io.EOF` from the `errors.Is` chain (so a broken transport wrapping `io.EOF` is never mistaken for a clean end) while preserving all other wrapped errors. A source returning `(0, nil)` 100 consecutive times fails with `io.ErrNoProgress`.

## Error and warning taxonomy

| Type / sentinel | Package | When returned | Key fields |
|---|---|---|---|
| `*gatling.FormatError` | `gatling` | Leading bytes do not match text or binary `simulation.log` | `Head []byte`, `Short bool` |
| `*gatling.UnsupportedFormatError` | `gatling` | Stream is a recognised Gatling format that the chosen reader does not decode | `Format Format`, `Head []byte` |
| `*gatling.VersionError` | `gatling` | Version is below `Min` (`Parsed: true`) or not a plain `MAJOR.MINOR.PATCH` release (`Parsed: false`) | `Found`, `Version`, `Parsed`, `Min`, `Max` |
| `*gatling.UnverifiedError` | `gatling` | Version is above `Max` and `gatling.WithStrict()` was passed | `Version`, `Min`, `Max` |
| `*gatling.SyntaxError` | `gatling` | Malformed header, record, or limit exceeded | `Line` (text), `Offset` (binary), `Format`, `Expected`, `Found` |
| `*gatling.TruncationError` | `gatling` | Stream ended mid-record or mid-line | `Line` (text), `Offset` (binary), `Format`, `Expected`, `Dropped` |
| `run.ErrNoPath` | `gatling/run` | `run.Find("")` called with an empty path | — |
| `*run.NotFoundError` | `gatling/run` | Results root does not exist, is not a directory, or contains no run | `Dir string` |
| `gatling.Warning` | `gatling` | Wire-level unverified-version warning from `RecordReader.Warnings()` | `Version gatling.Version`, `Min`, `Max` |
| `model.Warning` | `model` | Canonical unverified-version warning on `model.Run.Warnings` | `Version string`, `Reason string` |

> **Warning:** `gatling.Warning.Version` is an ordered `gatling.Version` struct (`Compare`), whereas `model.Warning.Version` is a tool-agnostic `string`. Do not compare `model.Warning.Version` values lexicographically (`"3.11.0" < "3.9.0"`).
