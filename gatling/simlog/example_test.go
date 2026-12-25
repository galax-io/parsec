package simlog_test

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/galax-io/parsec/gatling/simlog"
	"github.com/galax-io/parsec/model"
)

// Open an archived run without knowing which Gatling wrote it.
func ExampleNewRunReader() {
	f, err := os.Open(filepath.Join("..", "..", "testdata", "corpus", "gatling", "3.11.5", "simulation.log"))
	if err != nil {
		panic(err)
	}

	defer f.Close() //nolint:errcheck // read-only

	rd, err := simlog.NewRunReader(f)
	if err != nil {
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

	// Output:
	// tool: gatling 3.11.5
	// warnings: 0
	// samples: 36
}

// Report what this module reads, without hard-coding a version anywhere.
func ExampleSupported() {
	for _, s := range simlog.Supported() {
		fmt.Printf("%s: %s through %s\n", s.Format, s.Oldest, s.Newest)
	}

	// Output:
	// text: 3.11.5 through 3.12.0
	// binary: 3.13.1 through 3.15.1
}
