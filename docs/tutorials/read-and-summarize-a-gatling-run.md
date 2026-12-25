# Read and summarize a Gatling run

In this tutorial we will build a small Go program that locates a Gatling `simulation.log`, decodes its canonical items, and prints per-request counts and mean throughput.

## Prerequisites

We need **Go 1.25** or newer and a local copy of a Gatling `simulation.log` (we will copy the Gatling `3.15.1` sample log from this repository's corpus).

## Step 1: Create the module and copy a sample log

Create a new directory outside the repository, initialize a Go module, install `parsec`, and copy the `3.15.1` corpus `simulation.log` into it:

```bash
mkdir parsec-tutorial
cd parsec-tutorial
go mod init example.com/parsec-tutorial
go get github.com/galax-io/parsec
cp /path/to/parsec/testdata/corpus/gatling/3.15.1/simulation.log .
```

Check that the directory contains `go.mod` and `simulation.log`:

```bash
ls
```

The output should look like:

```text
go.mod          go.sum          simulation.log
```

## Step 2: Locate the run and inspect its metadata

Create `main.go` to find the log with `run.Find`, open it with `simlog.NewRunReader`, and print the run's metadata and capabilities:

```go
package main

import (
	"fmt"
	"os"

	"github.com/galax-io/parsec/gatling/run"
	"github.com/galax-io/parsec/gatling/simlog"
	"github.com/galax-io/parsec/model"
)

func main() {
	loc, err := run.Find(".")
	if err != nil {
		panic(err)
	}
	fmt.Println("chosen by:", loc.Found)

	f, err := os.Open(loc.Log)
	if err != nil {
		panic(err)
	}
	defer f.Close()

	rd, err := simlog.NewRunReader(f)
	if err != nil {
		panic(err)
	}

	r := rd.Run()
	fmt.Println("tool:", r.Tool, r.ToolVersion)
	fmt.Println("warnings:", len(r.Warnings))
	fmt.Println("provides duration:", r.Capabilities.Provides(model.FieldSampleDuration))
	fmt.Println("provides response code:", r.Capabilities.Provides(model.FieldSampleResponseCode))
}
```

Run the program:

```bash
go run .
```

The output should look like:

```text
chosen by: path
tool: gatling 3.15.1
warnings: 0
provides duration: true
provides response code: false
```

Notice that `simlog.NewRunReader` detects the binary format automatically without us naming a codec, `warnings` is `0` because `3.15.1` is covered by the golden corpus, and `Capabilities.Provides` reports `false` for response codes because Gatling does not record them—see [About definitions without statistics](../explanation/why-no-statistics.md).

## Step 3: Stream items and bucket counts by `Position`

Now update `main.go` to walk `rd.Next()`, group `ItemSample` records by `item.Sample.Position()`, and print the `ok` and `ko` counts per request:

```go
package main

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"

	"github.com/galax-io/parsec/gatling/run"
	"github.com/galax-io/parsec/gatling/simlog"
	"github.com/galax-io/parsec/model"
)

func main() {
	loc, err := run.Find(".")
	if err != nil {
		panic(err)
	}

	f, err := os.Open(loc.Log)
	if err != nil {
		panic(err)
	}
	defer f.Close()

	rd, err := simlog.NewRunReader(f)
	if err != nil {
		panic(err)
	}

	type counts struct{ ok, ko int }
	byPos := map[model.Position]*counts{}

	for {
		item, err := rd.Next()
		if err != nil {
			// Ask the shared marks first. Either error also carries the details, the
			// line or byte and how much was lost, in a *gatling.TruncationError or a
			// *gatling.SyntaxError, which errors.As finds.
			switch {
			case errors.Is(err, io.EOF):
				// The clean end of the log: the run is complete.
			case errors.Is(err, model.ErrTruncated):
				// The log was cut short, as a run killed mid-flight leaves it. The
				// items already delivered are the ones it recorded; whether to use
				// a run that did not finish is the caller's decision.
			case errors.Is(err, model.ErrDamaged):
				// Part of the log cannot be decoded: nothing delivered may be totalled.
				panic(fmt.Errorf("damaged log: %w", err))
			default:
				// The source failed, which says nothing about the log.
				panic(fmt.Errorf("reading the log: %w", err))
			}

			break
		}

		if item.Kind != model.ItemSample {
			continue
		}

		pos := item.Sample.Position()
		c := byPos[pos]
		if c == nil {
			c = &counts{}
			byPos[pos] = c
		}
		if item.Sample.Outcome == model.OutcomeSuccess {
			c.ok++
		} else if item.Sample.Outcome == model.OutcomeFailure {
			c.ko++
		}
	}

	positions := make([]model.Position, 0, len(byPos))
	for pos := range byPos {
		positions = append(positions, pos)
	}
	slices.SortFunc(positions, func(a, b model.Position) int {
		return cmp.Compare(a.String(), b.String())
	})

	for _, pos := range positions {
		c := byPos[pos]
		fmt.Printf("%-45s ok=%d ko=%d\n", pos, c.ok, c.ko)
	}
}
```

Run the program again:

```bash
go run .
```

The output should look like:

```text
GET /ok                                       ok=6 ko=0
connect refused                               ok=0 ko=6
outer / GET /ok                               ok=66 ko=0
outer / inner, with comma / GET /fail         ok=0 ko=6
outer / inner, with comma / GET /slow         ok=6 ko=0
unknown host                                  ok=0 ko=6
Проверка /ok                                  ok=6 ko=0
```

Notice how the loop learns why the read ended: it asks the marks every source shares, `io.EOF`, `model.ErrTruncated` and `model.ErrDamaged`, and never names Gatling. When we want the details, the line or byte and how much was lost, `errors.As` finds them in a `*gatling.TruncationError` or a `*gatling.SyntaxError`.

Notice also that `GET /ok` at the root and `outer / GET /ok` inside a group are distinct `Position` keys, and the comma inside `inner, with comma` is preserved intact.

## Step 4: Track `Bounds` to compute mean throughput

Finally, extend `main.go` to feed every item into `model.Bounds` and compute the run span and mean request rate:

```go
package main

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"slices"

	"github.com/galax-io/parsec/gatling/run"
	"github.com/galax-io/parsec/gatling/simlog"
	"github.com/galax-io/parsec/model"
)

func main() {
	loc, err := run.Find(".")
	if err != nil {
		panic(err)
	}

	f, err := os.Open(loc.Log)
	if err != nil {
		panic(err)
	}
	defer f.Close()

	rd, err := simlog.NewRunReader(f)
	if err != nil {
		panic(err)
	}

	type counts struct{ ok, ko int }
	byPos := map[model.Position]*counts{}
	var bounds model.Bounds
	var total counts

	for {
		item, err := rd.Next()
		if err != nil {
			// Ask the shared marks first. Either error also carries the details, the
			// line or byte and how much was lost, in a *gatling.TruncationError or a
			// *gatling.SyntaxError, which errors.As finds.
			switch {
			case errors.Is(err, io.EOF):
				// The clean end of the log: the run is complete.
			case errors.Is(err, model.ErrTruncated):
				// The log was cut short, as a run killed mid-flight leaves it. The
				// items already delivered are the ones it recorded; whether to use
				// a run that did not finish is the caller's decision.
			case errors.Is(err, model.ErrDamaged):
				// Part of the log cannot be decoded: nothing delivered may be totalled.
				panic(fmt.Errorf("damaged log: %w", err))
			default:
				// The source failed, which says nothing about the log.
				panic(fmt.Errorf("reading the log: %w", err))
			}

			break
		}

		bounds.Extend(&item)

		if item.Kind != model.ItemSample {
			continue
		}

		pos := item.Sample.Position()
		c := byPos[pos]
		if c == nil {
			c = &counts{}
			byPos[pos] = c
		}
		switch item.Sample.Outcome {
		case model.OutcomeSuccess:
			c.ok++
			total.ok++
		case model.OutcomeFailure:
			c.ko++
			total.ko++
		}
	}

	positions := make([]model.Position, 0, len(byPos))
	for pos := range byPos {
		positions = append(positions, pos)
	}
	slices.SortFunc(positions, func(a, b model.Position) int {
		return cmp.Compare(a.String(), b.String())
	})

	for _, pos := range positions {
		c := byPos[pos]
		fmt.Printf("%-45s ok=%d ko=%d\n", pos, c.ok, c.ko)
	}

	start, okStart := bounds.Start()
	end, okEnd := bounds.End()
	if !okStart || !okEnd {
		fmt.Println("run span unavailable")
		return
	}

	seconds := math.Ceil(end.Sub(start).Seconds())
	fmt.Printf("total=%d ok=%d ko=%d span=%.0fs rps=%.4g\n",
		total.ok+total.ko, total.ok, total.ko, seconds, float64(total.ok+total.ko)/seconds)
}
```

Run the finished program:

```bash
go run .
```

The output should look like:

```text
GET /ok                                       ok=6 ko=0
connect refused                               ok=0 ko=6
outer / GET /ok                               ok=66 ko=0
outer / inner, with comma / GET /fail         ok=0 ko=6
outer / inner, with comma / GET /slow         ok=6 ko=0
unknown host                                  ok=0 ko=6
Проверка /ok                                  ok=6 ko=0
total=102 ok=84 ko=18 span=4s rps=25.5
```

Notice that `bounds.Extend(&item)` runs on every item—including virtual-user events—and the span and rate (`4s`, `25.5 rps`) are calculated in our program because `parsec` exports primitives rather than statistics.

## Next steps

- Adapt this loop for production consumers, percentiles, or strict release-gate checks in [How to decode a Gatling run and compute your own metrics](../how-to/consume-and-fold-a-run.md).
- Inspect the canonical fields and folding rules in [Canonical result model](../reference/canonical-model.md).
