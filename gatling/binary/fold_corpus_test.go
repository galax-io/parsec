//go:build integration || canary

package binary_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/galax-io/parsec/internal/corpus"
	"github.com/galax-io/parsec/internal/gatlingtest"
)

// Two folds written independently — one over the wire records, one keyed and
// bounded through the primitives of the model — agree on every recording: the
// same rows, the same counts under each, the same span; and both agree with every
// account the run kept of its own numbers. The folds are the shared ones
// of internal/gatlingtest, which this package and gatling/text both hold to the
// same comparison.
func TestPrimitiveFoldMatchesTheHandRolledOne(t *testing.T) {
	t.Parallel()

	for _, dir := range codec.Dirs(t) {
		t.Run(filepath.Base(dir), func(t *testing.T) {
			t.Parallel()

			hand := codec.FoldRecords(t, dir)
			prim := codec.FoldPositions(t, dir)

			for _, diff := range gatlingtest.Compare(hand, prim) {
				t.Error(diff)
			}

			for source, want := range runAccounts(t, dir) {
				if prim.Global != want {
					t.Errorf("primitives folded %+v; %s says %+v", prim.Global, source, want)
				}
			}
		})
	}
}

// The span the primitives fold is the one Gatling divided by. From 3.14.0 the
// console summary prints the mean throughput; before that, global_stats.json
// carries it as meanNumberOfRequestsPerSecond. Each figure comes out exactly at
// the precision the run printed it with.
func TestBoundsReproduceTheConsoleThroughput(t *testing.T) {
	t.Parallel()

	for _, dir := range codec.Dirs(t) {
		t.Run(filepath.Base(dir), func(t *testing.T) {
			t.Parallel()

			prim := codec.FoldPositions(t, dir)

			dur, err := prim.Seconds()
			if err != nil {
				t.Fatal(err)
			}

			source, want := reportedThroughput(t, dir)

			ours := map[string]float64{
				"total": float64(prim.Global.Total) / dur,
				"ok":    float64(prim.Global.OK) / dur,
				"ko":    float64(prim.Global.KO) / dur,
			}

			for name, theirs := range want {
				if !sameAtPrecision(ours[name], theirs) {
					t.Errorf("%s: mean %s requests/sec = %v over %.0f s, %s says %s", filepath.Base(dir), name, ours[name], dur, source, theirs)
				}
			}
		})
	}
}

// throughputLine is the 3.14.0+ console shape:
//
//	> mean throughput (rps)   |      25.5 |        21 |       4.5
var throughputLine = regexp.MustCompile(`mean throughput \(rps\)\s*\|\s*([\d.,]+)\s*\|\s*([\d.,]+)\s*\|\s*([\d.,]+)`)

// reportedThroughput returns the run's own mean requests per second, split
// total/OK/KO, as strings so the comparison keeps the precision printed.
func reportedThroughput(t *testing.T, dir string) (source string, rates map[string]string) {
	t.Helper()

	raw, err := os.ReadFile(filepath.Join(dir, "console.txt")) //nolint:gosec // a corpus path
	if err != nil {
		t.Fatalf("%s: %v", dir, err)
	}

	if m := throughputLine.FindStringSubmatch(string(raw)); m != nil {
		return "console.txt", map[string]string{"total": m[1], "ok": m[2], "ko": m[3]}
	}

	rep, err := corpus.FromGlobalStatsJSON(filepath.Join(dir, "js", "global_stats.json"))
	if err != nil {
		t.Fatalf("%s: neither console.txt nor js/global_stats.json carries a throughput: %v", dir, err)
	}

	root, ok := rep.Root()
	if !ok {
		t.Fatalf("%s/js/global_stats.json states no run total", dir)
	}

	return "global_stats.json", map[string]string{
		"total": root.Rate.Total.String(), "ok": root.Rate.OK.String(), "ko": root.Rate.KO.String(),
	}
}

// sameAtPrecision compares ours to the printed figure at the precision it was
// printed with, which is what "exact" means for a printed double.
func sameAtPrecision(ours float64, theirs string) bool {
	theirs = strings.ReplaceAll(theirs, ",", "")

	decimals := 0
	if i := strings.IndexByte(theirs, '.'); i >= 0 {
		decimals = len(theirs) - i - 1
	}

	return strconv.FormatFloat(ours, 'f', decimals, 64) == theirs
}
