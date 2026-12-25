# About streaming, truncation, and memory bounds

Load-test logs from long soak or high-throughput runs frequently exceed available RAM. Both Gatling decoders in `parsec` therefore operate as single-pass `io.Reader` streams whose heap footprint stays bounded independently of log length.

## Why memory is bounded by tables, not by records

Rather than buffering an entire file or materializing a slice of items, `Reader` and `RunReader` hold only a fixed read buffer, the active group nesting path, and small deduplication tables for strings that Gatling repeats across millions of lines:

- **In `gatling/text`**, a fixed `1 MiB` line scanner buffer (`MaxLineLen`) prevents an unterminated or corrupt line from growing memory without bound, while a bounded string interner (`4096` entries of up to `256` bytes) collapses repeated request, group, scenario, and message strings without retaining unbounded unique strings.
- **In `gatling/binary`**, every length-prefixed value (`MaxStringLen` at `1 MiB`) and every retained table (scenario names at `1 MiB`, assertion payloads at `8 MiB`, and the string cache at `12 MiB`, each counting 16-byte string headers) is capped in bytes rather than only by element count. Capping counts alone would still allow a hostile length prefix—or thousands of `1 MiB` strings—to exhaust memory. As documented in `gatling/binary.Reader`, these ceilings keep peak heap under `32 MiB` even for multi-gigabyte logs (such as a `2.5 GB` log of `174 million` records decoding under `4 MiB` peak heap).

The trade-off is that a simulation embedding unique per-request identifiers into every failure message over a long run can exhaust the `12 MiB` binary string cache and fail with a `*gatling.SyntaxError`, rather than silently growing heap linearly with record count.

## Why `binary.Reader` must start at byte `0`

Gatling's binary format writes each distinct request name, group name, or failure message into the stream once and replaces every later occurrence with a negative cache index (`-1`, `-2`, ...). Because there is no separate dictionary header and no resynchronisation marker, a reader that seeks into the middle of a binary log cannot reconstruct the string table and would fail or misdecode back-references. `simlog` preserves this invariant by peeking at most `10` bytes (`DetectSize`) and replaying them into the selected codec via `io.MultiReader`.

## Why `TruncationError` is separate from `io.EOF` and `SyntaxError`

Gatling flushes `simulation.log` in buffered blocks. When a load test is killed mid-flight by `SIGKILL`, an OOM killer, or a CI timeout, the file ends cleanly up to the last flushed block and stops mid-line or mid-record:

- Returning **`io.EOF`** would make an aborted run indistinguishable from a complete one.
- Returning **`*gatling.SyntaxError`** would tell a caller the file is corrupt and forbid using any already-delivered records.

`parsec` therefore returns `*gatling.TruncationError` when bytes run out inside a record, signalling that every item delivered prior to the cut is an authentic prefix while leaving the policy choice—whether to report a partial run or reject it—to the caller. Neither type is needed to tell the endings apart: a `*gatling.TruncationError` matches `model.ErrTruncated` and a `*gatling.SyntaxError` matches `model.ErrDamaged` through `errors.Is`, so a consumer asks every tool's reader the same question and reaches for the types only for the line or byte and how much was lost. Once a stream hits `io.EOF` on a record boundary, however, no end-of-file marker exists in either format to distinguish a clean stop from a cut on an exact record boundary.

Equally important, source read failures preserve the cause's text and wrapped errors for `errors.Is` and `errors.As` with three exceptions: `errors.Is` answers `false` for `io.EOF`, `model.ErrTruncated` and `model.ErrDamaged` whenever an underlying transport or decompressor fails with an error that holds one of them (and `io.ErrUnexpectedEOF` from a truncated gzip stream never becomes `*gatling.TruncationError`). A broken upload is therefore never misread as an empty or completed run, nor as a log that was cut short or damaged.

## Why `Groups` aliasing and single-goroutine reads are explicit

Allocating a fresh `[]string` group path on every `Next()` call across tens of millions of records creates significant GC pressure. Both codecs therefore point `Groups` into an internal scratch slice sealed with zero spare capacity (`len == cap`), so an accidental `append` in caller code allocates instead of overwriting reader state, while callers needing to retain a path copy it or call `.Position()`.

Similarly, readers do not lock internally because a streaming `io.Reader` has a single logical cursor and `gatling/text` updates an unsynchronised Go `map` during string interning. Requiring one goroutine per reader avoids lock overhead on every item while making concurrency hazards explicit in both documentation and tests.

For the exact byte limits and follower contract, see [Gatling formats and decoders](../reference/gatling-formats-and-decoders.md). To implement a live-following reader safely, see [How to stream a simulation.log while a run is in progress](../how-to/follow-a-live-log.md).
