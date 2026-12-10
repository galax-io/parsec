# Tutorials

Tutorials walk through a concrete, end-to-end project so you can get comfortable with `parsec`'s run discovery, streaming reader, and folding primitives in a clean workspace.

## Getting started

Start here if you have never imported `parsec` before and want a working program that reads a real `simulation.log` from start to finish:

- [Read and summarize a Gatling run](read-and-summarize-a-gatling-run.md) — build a Go program that locates a run with `run.Find`, streams canonical items via `simlog.NewRunReader`, buckets request counts by `Position`, and derives throughput from `Bounds`.

Once you have completed the tutorial, see the [How-to guides](../how-to/README.md) for production integration patterns such as strict release gates, percentile calculation, and live log following.
