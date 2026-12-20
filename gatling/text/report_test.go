//go:build integration

package text_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/galax-io/parsec/gatling"
)

func TestReport(t *testing.T) {
	t.Parallel()

	for _, dir := range codec.Dirs(t) {
		t.Run(filepath.Base(dir), func(t *testing.T) {
			t.Parallel()

			ta := codec.FoldRecords(t, dir)
			dur := ta.Seconds()

			global, stats, err := readReports(dir)
			if err != nil {
				t.Fatal(err)
			}

			checkReport(t, global, ta, dur)

			if rows, want := checkReport(t, stats, ta, dur), len(ta.Requests)+len(ta.Groups); rows != want {
				t.Errorf("stats.json describes %d requests and groups, the log has %d", rows, want)
			}

			t.Logf("%s: %d requests (%d ok, %d ko), %d groups, %d user starts, %d user ends, %d errors, span %.0fs",
				filepath.Base(dir), ta.Global.Total, ta.Global.OK, ta.Global.KO, len(ta.Groups),
				ta.Users[gatling.EventStart], ta.Users[gatling.EventEnd], ta.Errors, dur)
		})
	}
}

// A printed double is "the same" as ours when ours, written with as many decimals
// as the report wrote it with, spells the same figure. These pass string
// constants, which fit a json.Number parameter and a string one alike.
func TestSameAtPrecisionMatchesAtThePrintedDecimals(t *testing.T) {
	t.Parallel()

	if !sameAtPrecision(9, "9.0") {
		t.Error(`sameAtPrecision(9, "9.0") = false, want true`)
	}
}

func TestSameAtPrecisionRejectsAnotherLastPrintedDecimal(t *testing.T) {
	t.Parallel()

	if sameAtPrecision(9.06, "9.0") {
		t.Error(`sameAtPrecision(9.06, "9.0") = true, want false: 9.06 prints as 9.1`)
	}
}

func TestSameAtPrecisionComparesAFigureWithNoPointAtZeroDecimals(t *testing.T) {
	t.Parallel()

	if !sameAtPrecision(8.6, "9") {
		t.Error(`sameAtPrecision(8.6, "9") = false, want true`)
	}
}

func TestSameAtPrecisionNeverMatchesAnEmptyFigure(t *testing.T) {
	t.Parallel()

	if sameAtPrecision(0, "") || sameAtPrecision(1.5, "") {
		t.Error(`sameAtPrecision(x, "") = true, want false`)
	}
}

// copyReport copies the two report files of the 3.11.5 recording into a fresh
// directory, leaving out the one named by omit.
func copyReport(t *testing.T, omit string) string {
	t.Helper()

	dst := t.TempDir()

	for _, name := range []string{"stats.json", "global_stats.json"} {
		if name == omit {
			continue
		}

		raw, err := os.ReadFile(filepath.Join(codec.Corpus, "3.11.5", name)) //nolint:gosec // a corpus path
		if err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(filepath.Join(dst, name), raw, 0o600); err != nil { //nolint:gosec // a path under t.TempDir()
			t.Fatal(err)
		}
	}

	return dst
}

// The report check must fail when a report file is gone: the shared reader
// skips an absent file without an error, so the helper the tests read through
// has to say so itself.
func TestAMissingReportFileFailsNamingIt(t *testing.T) {
	t.Parallel()

	for _, missing := range []string{"stats.json", "global_stats.json"} {
		t.Run(missing, func(t *testing.T) {
			t.Parallel()

			dir := copyReport(t, missing)

			if _, _, err := readReports(dir); err == nil || !strings.Contains(err.Error(), filepath.Join(dir, missing)) {
				t.Errorf("readReports without %s = %v, want an error naming %s", missing, err, filepath.Join(dir, missing))
			}
		})
	}

	if _, _, err := readReports(copyReport(t, "")); err != nil {
		t.Errorf("readReports of the complete pair: %v", err)
	}
}
