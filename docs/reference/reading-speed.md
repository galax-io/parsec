# Reading speed

How fast `parsec` decodes a Gatling `simulation.log` held in memory, from the first byte to `io.EOF`.

<!-- read-speed:begin -->

| Log | What is read | MB/s | Records/s |
|---|---|---:|---:|
| Text | canonical items | 315 | 6.2 M |
| Text | wire records | 432 | 8.5 M |
| Binary | canonical items | 140 | 9.1 M |
| Binary | wire records | 233 | 15.1 M |

| Condition | Value |
|---|---|
| parsec | v0.10.0, decoders as of `f281059` |
| Date | 2026-12-26 |
| Processor | Apple M2 Pro, one goroutine |
| Go | go1.26.8 |
| Runs | 12 of each benchmark, the median is shown |

<!-- read-speed:end -->

- **Canonical items** are what `simlog.OpenRun`, `text.NewRunReader` and `binary.NewRunReader` yield: the values of the [`model`](canonical-model.md) package.
- **Wire records** are what `text.NewReader` and `binary.NewReader` yield, before the conversion to the model.

## The log

Each format has a synthetic log of 64 MiB: a repeating block of user, request, group and error records, with a handful of short names. The names in a real log are longer. In a text log they stand in every record; in a binary log each distinct name is written once, and records refer to it by number.

Reading from a disk or a network is not part of the measurement.

## Repeat the measurement

The benchmarks are `BenchmarkRunReader` and `BenchmarkReader` in `gatling/text`, `BenchmarkDecodeToModel` and `BenchmarkDecode` in `gatling/binary`. On your own machine:

```bash
scripts/read-speed.sh measure
```

The command takes about a minute, and rewrites the tables on this page and in the README with the numbers of your machine. It refuses to write them when the median run took over 8% longer than the fastest: something else was loading the machine. Speeds from different machines cannot be compared.

To compare two versions of `parsec` on one machine, use `scripts/check-speed.sh`, as [CONTRIBUTING.md](../../CONTRIBUTING.md) shows.
