//go:build integration

package binary_test

import (
	"bytes"
	"errors"
	"io"
	"runtime"
	"testing"

	"github.com/galax-io/parsec/gatling/binary"
)

// BenchmarkDecodeToModelPeakMemory reports, as peak-heap-B, the highest live
// heap of a read of the largest recording through [binary.NewRunReader], and
// fails at the budget this package documents. The heap is collected and sampled
// after every Next, so its ns/op is the cost of those collections and not of the
// read, which BenchmarkDecodeToModel times.
func BenchmarkDecodeToModelPeakMemory(b *testing.B) {
	raw := largest(b)

	var peak uint64

	for b.Loop() {
		rd, err := binary.NewRunReader(bytes.NewReader(raw))
		if err != nil {
			b.Fatal(err)
		}

		for {
			_, err := rd.Next()
			peak = max(peak, liveHeap())

			if errors.Is(err, io.EOF) {
				break
			}

			if err != nil {
				b.Fatal(err)
			}
		}

		runtime.KeepAlive(rd)
	}

	if peak >= budget {
		b.Fatalf("peak heap %.1f MiB, want under %d MiB", float64(peak)/mib, budget/mib)
	}

	b.ReportMetric(float64(peak), "peak-heap-B")
}
