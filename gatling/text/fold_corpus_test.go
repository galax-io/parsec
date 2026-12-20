//go:build integration

package text_test

import (
	"path/filepath"
	"testing"

	"github.com/galax-io/parsec/internal/corpus"
	"github.com/galax-io/parsec/internal/gatlingtest"
)

// Two folds written independently — one over the log's own records, the other
// keyed and bounded through the primitives of the model — agree on every corpus
// run: the same rows, the same counts under each, and the same span. The folds
// are the shared ones of internal/gatlingtest, which gatling/binary holds to
// the same comparison.
func TestPrimitiveFoldMatchesTheHandRolledOne(t *testing.T) {
	t.Parallel()

	for _, dir := range codec.Dirs(t) {
		t.Run(filepath.Base(dir), func(t *testing.T) {
			t.Parallel()

			for _, diff := range gatlingtest.Compare(codec.FoldRecords(t, dir), codec.FoldPositions(t, dir)) {
				t.Error(diff)
			}
		})
	}
}

// The span the primitives fold is the one Gatling's own report divided by: its
// mean requests per second come out exactly, at the precision it printed.
func TestBoundsReproduceTheReportRate(t *testing.T) {
	t.Parallel()

	for _, dir := range codec.Dirs(t) {
		t.Run(filepath.Base(dir), func(t *testing.T) {
			t.Parallel()

			prim := codec.FoldPositions(t, dir)

			dur, err := prim.Seconds()
			if err != nil {
				t.Fatal(err)
			}

			global, stats, err := readReports(dir)
			if err != nil {
				t.Fatal(err)
			}

			for _, rep := range []corpus.Report{global, stats} {
				root, ok := rep.Root()
				if !ok {
					t.Fatalf("%s states no run total", rep.Source)
				}

				checkRates(t, filepath.Base(rep.Source)+" root", prim.Global, dur, root.Rate)
			}
		})
	}
}
