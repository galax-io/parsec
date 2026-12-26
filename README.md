# parsec

[![CI](https://github.com/galax-io/parsec/actions/workflows/ci.yml/badge.svg)](https://github.com/galax-io/parsec/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/galax-io/parsec)](https://github.com/galax-io/parsec/releases)
[![Go Reference](https://pkg.go.dev/badge/github.com/galax-io/parsec.svg)](https://pkg.go.dev/github.com/galax-io/parsec)
[![License](https://img.shields.io/github/license/galax-io/parsec)](https://github.com/galax-io/parsec/blob/main/LICENSE)
[![Read speed, text log](https://img.shields.io/badge/text%20log-6.2M%20records%2Fs%20%C2%B7%20315%20MB%2Fs%20%C2%B7%20Apple%20M2%20Pro-blue)](#how-fast-it-reads)
[![Read speed, binary log](https://img.shields.io/badge/binary%20log-9.1M%20records%2Fs%20%C2%B7%20140%20MB%2Fs%20%C2%B7%20Apple%20M2%20Pro-blue)](#how-fast-it-reads)

Load-test result primitives for Go: one canonical model for a load test's results, and a decoder per
tool that produces it. Gatling is implemented; JMeter, k6, Locust and Yandex.Tank follow.

**This library computes no statistic.** No count, no mean, no percentile, no range, no per-interval
series. It owns the part two implementations diverge on — the definitions: what counts as a failure,
what a request position is, where a run begins and ends — and the primitives a consumer computes
from. The arithmetic belongs to the consumer.

## Install

```bash
go get github.com/galax-io/parsec
```

Go 1.25 or newer.

## Read a run

Give it a results root and it finds the run, opens the log whatever Gatling wrote it, and yields the
canonical items:

```go
package main

import (
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/galax-io/parsec/gatling/simlog"
	"github.com/galax-io/parsec/model"
)

func main() {
	f, err := os.Open("target/gatling/mysimulation-20260906044741110/simulation.log")
	if err != nil {
		panic(err)
	}

	defer f.Close()

	rd, err := simlog.NewRunReader(f)
	if err != nil {
		// A log of either format lands here read, not refused: the format is
		// identified from the file's leading bytes.
		panic(err)
	}

	run := rd.Run()
	fmt.Println("tool:", run.Tool, run.ToolVersion)
	fmt.Println("warnings:", len(run.Warnings))

	samples := 0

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

		if item.Kind == model.ItemSample {
			samples++
		}
	}

	fmt.Println("samples:", samples)
}
```

This is the body of [`gatling/simlog/example_test.go`](gatling/simlog/example_test.go), which
`go test` compiles and checks the output of, so it cannot rot.

Don't know which directory the run is in? `run.Find` answers that first:

```go
loc, err := run.Find(run.DefaultResultsRoot) // "target/gatling", where Maven and sbt both write
```

It returns where the run's artefacts sit and which rule chose them. It opens no log and applies no
version gate, so it fails only about the thing it was asked.

The whole path is three calls: `run.Find`, then `simlog.NewRunReader`, then a fold over `Next`.
Nothing in it names a log format, and nothing in the items names a tool. If you also need to report
the log's format, call `simlog.OpenRun` instead of `simlog.NewRunReader`; it returns the
`gatling.Format` alongside the reader without reading the stream twice.

## What it reads

| Tool | Format | Versions accepted |
|---|---|---|
| Gatling | text `simulation.log` | 3.11.5 through 3.12.0 |
| Gatling | binary `simulation.log` | 3.13.1 through 3.15.1 |

**3.13.0 is refused**, although the codec could read it. That version writes the binary format and
cannot generate a report, so no run of it can carry the second account of its own numbers that a
golden corpus entry needs — and the accepted range follows the corpus rather than what the decoder
believes it could manage. A 3.13.0 log fails with a `*gatling.VersionError` naming the version found
and the range supported.

A version **below** the range is refused. A version **above** it decodes and records a warning, so a
newer Gatling is readable before anyone has recorded it; `gatling.WithStrict` refuses those instead,
for a caller that cannot use a number nothing has verified.

Take the range from the API rather than from this table — a hard-coded range goes stale the first
time one is recorded:

```go
for _, s := range simlog.Supported() {
	fmt.Printf("%s: %s through %s\n", s.Format, s.Oldest, s.Newest)
}
```

## How fast it reads

<!-- read-speed:begin -->

| Log | MB/s | Records/s | 10 million records |
|---|---:|---:|---:|
| Text | 315 | 6.2 M | 510 MB in 1.6 s |
| Binary | 140 | 9.1 M | 154 MB in 1.1 s |

MB/s does not compare the two logs: a record takes about 15 bytes in the binary log and 51 in the text one.
Compare the records.

Measured on v0.10.0, Apple M2 Pro, one goroutine.

<!-- read-speed:end -->

The log is synthetic, with short request names. In a text log the name stands in every record, so
expect fewer records per second from one with longer names; a binary log writes each name once.
[Reading speed](docs/reference/reading-speed.md) has the conditions and the command
that repeats the measurement.

## Stability

From **v0.1.0** the exported surface is a contract. Every exported identifier of `model`, `gatling`,
`gatling/text`, `gatling/binary`, `gatling/simlog` and `gatling/run` is promised; nothing else is,
and `internal/` is not importable. Changing a promised signature or an observable behaviour is a
breaking change: it needs a `CHANGELOG.md` entry and a new MINOR release, and a superseded identifier
keeps working for at least one MINOR release behind a `// Deprecated:` comment.

The full promise, and what it covers, is in [CHANGELOG.md](CHANGELOG.md).

## Packages

- [`model`](model) — the canonical result types every source is decoded into, and the `Capabilities`
  a source declares about what it cannot provide. This is what a consumer builds on.
- [`gatling/run`](gatling/run) — which run to read. Runs before everything below it and depends on
  none of it.
- [`gatling/simlog`](gatling/simlog) — opens a `simulation.log` without being told which Gatling
  wrote it. **The entry point.**
- [`gatling`](gatling) — the wire records a Gatling `simulation.log` carries, the version type and
  the version gate every Gatling codec shares.
- [`gatling/text`](gatling/text), [`gatling/binary`](gatling/binary) — the two codecs. Reach for one
  directly only when the version is already known.

`model` and `gatling` depend on the standard library only, and CI checks it. No module is
pre-approved anywhere: `go.mod` naming no requirement is the intended steady state, not a property of
a young project.

## Documentation

Full documentation lives in [docs/](docs/README.md), organized into four sections:

- [Tutorials](docs/tutorials/README.md) — step-by-step lessons that walk through building a working Go program against a real Gatling log.
- [How-to guides](docs/how-to/README.md) — task-oriented recipes for decoding and folding runs, and following live logs.
- [Reference](docs/reference/README.md) — package maps, canonical `model` contracts, and Gatling wire formats and limits.
- [Explanation](docs/explanation/README.md) — architectural context and design rationale behind statistics exclusion, version gating, and bounded-memory streaming.

## What it will not do

Compute statistics. Counts, means, percentiles, response-time ranges and per-interval series belong
to the consumer: [galaxio-cli#51](https://github.com/galax-io/galaxio-cli/issues/51) for a finished
run, [galaxio-cli#61](https://github.com/galax-io/galaxio-cli/issues/61) for its series, and `comet`
for the live case with its own arithmetic. Those are different computations over the same decoded
results, and one shared accumulator would have been shaped by neither.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md) for local hook setup, verification checks, coverage floors, and corpus-recording instructions. Security reports go through [SECURITY.md](SECURITY.md).

## Licence

MIT.
