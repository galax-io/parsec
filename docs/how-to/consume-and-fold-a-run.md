# How to decode a Gatling run and compute your own metrics

Use this guide when integrating `parsec` into a CLI, backend ingestor, or release gate to turn a Gatling `simulation.log` into canonical items, counts, rates, or percentiles.

## 1. Locate the run

Pass the results root, a run directory, or the `simulation.log` path directly to `run.Find`:

```go
loc, err := run.Find(run.DefaultResultsRoot) // "target/gatling" for Maven/sbt
```

- If your build uses Gradle, pass `"build/reports/gatling"`.
- If you already hold an explicit directory or `simulation.log` path, pass that path directly (`loc.Found` will be `run.FoundByPath`).
- Never pass `""`; `run.Find("")` returns `run.ErrNoPath`.

## 2. Open the stream with the right version policy

Open `loc.Log` and pass it to `simlog.NewRunReader`:

```go
f, err := os.Open(loc.Log)
if err != nil {
	return err
}
defer f.Close()

rd, err := simlog.NewRunReader(f)
```

- If you are building a release gate or automated comparison that must reject unverified newer Gatling versions, pass `gatling.WithStrict()`:

  ```go
  rd, err := simlog.NewRunReader(f, gatling.WithStrict())
  ```

- If you accept unverified newer versions without `WithStrict()`, inspect `rd.Run().Warnings` and surface any warning in your report rather than discarding it.
- If you also report the log's format, call `simlog.OpenRun(f)` (or `simlog.OpenRun(f, gatling.WithStrict())`) instead of `simlog.NewRunReader(f)`. On error, the reader is `nil` and the returned `gatling.Format` is `gatling.FormatUnknown` until the format is identified and the log's format after that.
- If you need raw wire records instead of canonical `model.Item` values, call `simlog.NewReader` instead.

See [Gatling formats and decoders](../reference/gatling-formats-and-decoders.md) for the exact version gate outcomes and error types.

## 3. Check capabilities before rendering fields

Inspect `rd.Run().Capabilities` before allocating columns or formatting output:

```go
runMeta := rd.Run()
hasResponseCodes := runMeta.Capabilities.Provides(model.FieldSampleResponseCode)
```

- If `Provides(field)` is `false`, omit that column or mark it unavailable; do not treat missing `Opt` values as zero.
- When reading an optional per-item field (`Sample.Duration`, `Sample.Failure`, `GroupSample.Duration`, `GroupSample.CumulatedDuration`), check `v, ok := field.Get()` before using `v`.
- When reading timestamps (`Run.Start`, `Sample.Start`, `GroupSample.Start`, `UserEvent.At`, `RunError.At`), check `!t.IsZero()` before computing elapsed times.

## 4. Fold the stream once and handle the ending

Walk `rd.Next()` from a single goroutine, extending `model.Bounds` on every item and bucketing by `Position`:

```go
type bucket struct {
	ok, ko    int
	durations []time.Duration // collect only if computing percentiles/ranges
}

var (
	bounds  model.Bounds
	buckets = map[model.Position]*bucket{}
)

for {
	item, err := rd.Next()
	if err != nil {
		if errors.Is(err, io.EOF) {
			break
		}
		if errors.Is(err, model.ErrTruncated) {
			// Decide whether your caller accepts a run killed mid-flight.
			// Items already delivered before the cut are valid prefix records.
			break
		}
		if errors.Is(err, model.ErrDamaged) {
			return fmt.Errorf("damaged log: %w", err) // Discard partial totals.
		}
		return fmt.Errorf("reading the log: %w", err) // The source failed: discard them too.
	}

	bounds.Extend(&item)

	if item.Kind == model.ItemSample {
		pos := item.Sample.Position()
		b := buckets[pos]
		if b == nil {
			b = &bucket{}
			buckets[pos] = b
		}
		switch item.Sample.Outcome {
		case model.OutcomeSuccess:
			b.ok++
		case model.OutcomeFailure:
			b.ko++
		}
		if d, ok := item.Sample.Duration.Get(); ok {
			b.durations = append(b.durations, d)
		}
	}
}
```

- Ask the marks with `errors.Is` before anything else: they are the same for every tool, and a failure of the source matches none of them.
- If you need the details, the line or byte and how much was lost, take them afterwards with `errors.As` from the `*gatling.TruncationError` or `*gatling.SyntaxError` the error holds. Never tell the ending by those types: a source failure may hold one from another log.
- If you retain `item.Sample.Groups` or `item.Group.Groups` directly instead of calling `.Position()`, copy the slice (`slices.Clone`) before calling `Next()` again.
- Never compute rates if `start, ok1 := bounds.Start()` or `end, ok2 := bounds.End()` returns `false`.
- Compute rates, means, or percentiles (for example, sorting `b.durations` or feeding them to a histogram) in your consumer code using `end.Sub(start)` as the run span; `parsec` exports no statistics.

See [Canonical result model](../reference/canonical-model.md) for `Bounds` and `Position` rules.
