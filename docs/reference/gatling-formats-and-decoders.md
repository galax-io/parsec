# Gatling formats and decoders

Five packages implement Gatling run discovery and decoding on `main`: `gatling/run`, `gatling/simlog`, `gatling`, `gatling/text`, and `gatling/binary`.

## Supported versions and format detection

`simlog.Supported()` returns the supported formats and corpus-verified ranges directly from the dispatch table in a fixed order (`FormatText`, then `FormatBinary`). Every entry describes a readable format (`Support.Readable` is deprecated and always `true`):

| Format | Constant | Package | Verified range | `3.13.0` | `< Min` | `> Max` (default) | `> Max` (`gatling.WithStrict()`) |
|---|---|---|---|---|---|---|---|
| Text `simulation.log` | `gatling.FormatText` | `gatling/text` | `3.11.5` – `3.12.0` | — | `*gatling.VersionError` | Decodes + `Warning` | `*gatling.UnverifiedError` |
| Binary `simulation.log` | `gatling.FormatBinary` | `gatling/binary` | `3.13.1` – `3.15.1` | Refused (`*gatling.VersionError`) | `*gatling.VersionError` | Decodes + `Warning` | `*gatling.UnverifiedError` |

### `gatling.Detect(head []byte)`

Examines at most `gatling.DetectSize` (`10`) leading bytes without inspecting filenames:

- **`FormatText`:** opens with `"RUN\t"` or `"ASSERTION\t"`.
- **`FormatBinary`:** byte `0` is `0x00` (run record kind), bytes `1..3` are `0x00`, byte `4` is `1..64` (release string length), and byte `5` is ASCII `'0'..'9'`.
- **Failure:** returns `FormatUnknown` and `*gatling.FormatError`; `Short` is `true` if `head` is empty or remains a proper prefix of a valid opening.

### `gatling.ParseVersion` and `gatling.Policy`

- `ParseVersion(s)` accepts only plain `MAJOR.MINOR.PATCH` decimal integers (no `v` prefix, spaces, or pre-release/snapshot suffixes); codec constructors refuse non-release strings with `*gatling.VersionError{Parsed: false}`.
- `Policy.Apply(found, opts...)` runs once in the preamble/run record before any event record is decoded and returns `VerdictAccepted`, `VerdictRefused`, or `VerdictUnverified`.

## Wire formats and limits

### Text format (`gatling/text`)

Tab-separated records terminated by `\n` or `\r\n`. A lone space (`" "`) in `RUN` description or `REQUEST`/`ERROR` message decodes as `""`. Group paths are comma-separated (`,`).

| Record literal | `gatling.Kind` | Exact fields (covered range) | Notes |
|---|---|---|---|
| `ASSERTION` | `KindAssertion` | 2 (`ASSERTION`, `Payload`) | Precedes `RUN` in the preamble |
| `RUN` | `KindRun` | 6 (`RUN`, `SimulationClass`, `RunID`, `Start`, `Description`, `Version`) | Exactly one per log |
| `USER` | `KindUser` | 4 (`USER`, `Scenario`, `Event`, `Timestamp`) | `Event` is `START` or `END` |
| `REQUEST` | `KindRequest` | 7 (`REQUEST`, `Groups`, `Name`, `Start`, `End`, `Status`, `Message`) | `Status` is `OK` or `KO` |
| `GROUP` | `KindGroup` | 6 (`GROUP`, `Groups`, `Start`, `End`, `CumulatedResponseTime`, `Status`) | `CumulatedResponseTime` is signed integer ms |
| `ERROR` | `KindError` | 3+ (`ERROR`, `Message`, `Timestamp`) | `Message` may contain tabs; timestamp is trailing field |

- **Lenient mode (`VerdictUnverified`):** accepts surplus fields on records; for `ERROR`, scans backward from the final field for the last field that parses as a signed integer timestamp.
- **Bounds:** `text.MaxLineLen` (`1 MiB` per line), `8 MiB` total preamble assertion payloads, and a string interner capped at `4096` entries of `<= 256` bytes.

### Binary format (`gatling/binary`)

Big-endian `int32`/`int64` stream opening with a run header record (`0`, corresponding to `KindRun`), followed by request (`1`, `KindRequest`), user (`2`, `KindUser`), group (`3`, `KindGroup`), and error (`4`, `KindError`) records.

- **Strings:** `int32` byte length, payload bytes, and (when length > 0) a 1-byte coder (`0` = Latin-1, `1` = UTF-16LE; unpaired surrogates fail with `*gatling.SyntaxError`).
- **String cache:** cached strings use an `int32` index (`> 0` introduces sequential 1-based entry; `< 0` references `-index`; `0` is invalid). Must be read from byte `0`.
- **Timestamps:** `int32` millisecond offsets from `Header.Start`; negative offsets decode as `gatling.AbsentTimestamp`.
- **Run ID:** binary run records carry no separate `RunID`; `Header.RunID` is set to `SimulationClass`.
- **Bounds:** `binary.MaxStringLen` (`1 MiB` per string or assertion payload), `64 KiB` read buffer, `64`-byte version string ceiling, `1024` maximum group nesting depth, `65536` scenarios (`1 MiB` retained total including 16-byte string headers), `65536` assertions (`8 MiB` retained total including 16-byte string headers), and `12 MiB` string cache ceiling (including 16-byte string headers). Peak heap stays under `32 MiB`.

### Shared wire-to-model rules

- **Run start bounds:** Both codecs refuse a run start earlier than the Unix epoch (`0`) or later than `math.MaxInt64 - math.MaxInt32` ms with `*gatling.SyntaxError`, so resolving `int32` millisecond offsets against `Header.Start` cannot overflow `int64`.
- **Negative timestamps:** `gatling.AbsentTimestamp` (`math.MinInt64`) or any negative timestamp converts to zero `time.Time`.
- **Durations:** `Sample.Duration` and `GroupSample.Duration` are unset when `Start < 0`, `End < Start`, or `(End - Start) > math.MaxInt64/int64(time.Millisecond)`. `GroupSample.CumulatedDuration` is unset when `CumulatedResponseTime < 0` or past that millisecond limit.
- **Wrong-format detection:** passing a binary log to `text.NewReader`/`NewRunReader` or a text log to `binary.NewReader`/`NewRunReader` returns `*gatling.UnsupportedFormatError` instead of `*gatling.SyntaxError`.

## Run discovery (`gatling/run`)

`run.Find(path string) (run.Location, error)` resolves `path` without opening `simulation.log` or running a version gate:

| Priority | `FoundBy` | `String()` | Condition |
|---|---|---|---|
| 1 | `FoundByPath` | `"path"` | `path` is a regular `simulation.log` file, or a directory directly containing `simulation.log` |
| 2 | `FoundByLastRun` | `"lastRun.txt"` | `path/lastRun.txt` (`<= 64 KiB`, regular file) names bare child directories that still hold `simulation.log` |
| 3 | `FoundByNewest` | `"newest"` | Immediate child directories (including symlinks) of `path` containing a regular `simulation.log` |

When multiple candidates match in `FoundByLastRun` or `FoundByNewest`, candidates are ordered by:
1. Modification time of `simulation.log` (not the directory).
2. 17-digit `yyyyMMddHHmmssSSS` suffix after the final `-` in the directory name (directories without a valid stamp rank below those with one).
3. Lexicographical directory name.

`run.DefaultResultsRoot` is `"target/gatling"` (Maven and sbt default; Gradle uses `"build/reports/gatling"`). Passing `""` returns `run.ErrNoPath`.

## Live log following contract (`gatling/simlog`)

`simlog.NewReader`, `simlog.NewRunReader`, and `simlog.OpenRun` support a blocking `io.Reader` that streams a log still being written:

- **Reader guarantees:** blocking `Read` waits rather than ending; records split across reads are delivered once upon completion; memory stays bounded; a source failure never matches `io.EOF`, `model.ErrTruncated` or `model.ErrDamaged`, whatever the source's own error holds; a short stream inside the 10-byte detection window yields `*gatling.FormatError{Short: true}`.
- **Caller obligations:** stream from byte `0`; call `Next()` from one goroutine at a time; block rather than spinning on `(0, nil)` (100 empty reads trigger `io.ErrNoProgress`); emit `io.EOF` only when following ends; handle cancellation and log truncation/replacement errors in the `io.Reader`.
