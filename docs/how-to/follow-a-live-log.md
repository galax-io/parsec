# How to stream a `simulation.log` while a run is in progress

Use this guide when building a live follower (such as the `comet` sidecar) that reads a `simulation.log` while Gatling is still writing to it.

## 1. Implement a blocking `io.Reader` starting at byte `0`

Wrap your file-tailing loop in an `io.Reader` that:

1. **Always starts at offset `0`.** Never seek to the middle of the file.
2. **Blocks when no new bytes are available** instead of returning `(0, nil)`. Returning `(0, nil)` 100 times triggers `io.ErrNoProgress`.
3. **Returns `io.EOF` only when the writer has finished** and you are ready to end the follow.
4. **Propagates a distinct non-`io.EOF` error** if the underlying file shrinks, is replaced, or if your context cancels a blocked `Read`.

## 2. Handle startup truncation while opening

Before reading items, pass the blocking `io.Reader` to `simlog.NewRunReader` (or `simlog.OpenRun`, if you also report the format, or `simlog.NewReader`):

```go
rd, err := simlog.NewRunReader(tailReader)
```

- If `tailReader` hit `io.EOF` before enough leading bytes arrived to identify the format (within the 10-byte detection window), `NewRunReader` returns `*gatling.FormatError` with `Short == true`. If the format was identified and the header had not finished, the error matches `model.ErrTruncated` instead, and there is no reader, so there is no beginning of a run to use. One case looks different: a text log that ends exactly after a complete `ASSERTION` line, before its `RUN` line, matches `model.ErrDamaged`, because nothing in it says that more was to come. In each of these cases, retry with more bytes if your source closed prematurely while starting up, or wait inside `Read` until bytes arrive so `NewRunReader` does not see `io.EOF` early.
- If `NewRunReader` fails because the source failed, the error matches none of `io.EOF`, `model.ErrTruncated` and `model.ErrDamaged`, whatever your source's own error holds. Surface the transport/storage failure; do not treat it as an empty run.

## 3. Read on one goroutine and fan out results

Keep `rd.Next()` confined to a single dedicated reader goroutine, and publish snapshots or copies to worker/HTTP goroutines over channels:

```go
for {
	item, err := rd.Next()
	if err != nil {
		if errors.Is(err, io.EOF) {
			break // Clean completion.
		}
		if errors.Is(err, model.ErrTruncated) {
			// The writer was terminated mid-record. Decide whether your caller
			// accepts a run that did not finish.
			break
		}
		if errors.Is(err, model.ErrDamaged) {
			return fmt.Errorf("damaged log: %w", err) // Discard partial totals.
		}
		return fmt.Errorf("reading the log: %w", err) // The source failed: discard them too.
	}

	// Copy Groups before sending across goroutines or advancing Next().
	if item.Kind == model.ItemSample {
		item.Sample.Groups = slices.Clone(item.Sample.Groups)
	} else if item.Kind == model.ItemGroup {
		item.Group.Groups = slices.Clone(item.Group.Groups)
	}

	outCh <- item
}
```

- Ask the marks with `errors.Is` before reaching for a type with `errors.As`. The `*gatling.TruncationError` and `*gatling.SyntaxError` an error holds give the details, the line or byte and how much was lost, but a source failure may hold one from another log.
- Never call `rd.Next()` from two goroutines concurrently; doing so triggers an unrecoverable concurrent map read/write panic in the text decoder.
- Keep `bounds.Extend(&item)` on the reader goroutine or pass immutable copies into your consumer aggregator.

See [Gatling formats and decoders](../reference/gatling-formats-and-decoders.md) for the complete `simlog` follower contract.
