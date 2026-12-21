//go:build integration || canary

// Shared by the end-to-end suite over the recorded corpus and by the canary
// over runs a fresh Gatling produced moments ago: both hold the decoder to a
// run's own report and to the other runs of the same simulation.

package text_test

import (
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/galax-io/parsec/gatling"
	"github.com/galax-io/parsec/gatling/text"
	"github.com/galax-io/parsec/internal/corpus"
	"github.com/galax-io/parsec/internal/gatlingtest"
)

// codec is what the shared corpus code needs of this codec: which recordings it
// reads, how it opens a log, and how it numbers a record. A text log has lines,
// so its records are numbered by their line.
var codec = gatlingtest.Codec{
	Corpus: filepath.Join("..", "..", "testdata", "corpus", "gatling"),
	Format: gatling.FormatText,
	NewReader: func(r io.Reader) (gatlingtest.RecordReader, error) {
		rd, err := text.NewReader(r)
		if err != nil {
			return nil, err
		}

		return rd, nil
	},
	NewRunReader: func(r io.Reader) (gatlingtest.ItemReader, error) {
		rd, err := text.NewRunReader(r)
		if err != nil {
			return nil, err
		}

		return rd, nil
	},
	Number: gatlingtest.ByLine,
}

// readReports reads the two files a recorded run's report keeps, in dir:
// global_stats.json and stats.json. Each is read by its own reader, not by
// corpus.Accounts, because Accounts skips a file that is absent without an
// error: here an absent file is a failure, for a text recording always has both.
// A stats.json of a run with no request and no group holds its total alone, and
// is read: the log it is held to says whether that is the run.
func readReports(dir string) (global, stats corpus.Report, err error) {
	global, err = corpus.FromGlobalStatsJSON(filepath.Join(dir, "global_stats.json"))
	if err != nil {
		return corpus.Report{}, corpus.Report{}, err
	}

	stats, err = corpus.FromStatsJSONAllowingTotalOnly(filepath.Join(dir, "stats.json"))
	if err != nil {
		return corpus.Report{}, corpus.Report{}, err
	}

	return global, stats, nil
}

// sameAtPrecision compares ours to the report's figure at the precision the
// report printed it with, which is what "exact" means for a printed double. A
// figure the report did not print never matches.
func sameAtPrecision(ours float64, theirs string) bool {
	decimals := 0
	if i := strings.IndexByte(theirs, '.'); i >= 0 {
		decimals = len(theirs) - i - 1
	}

	return strconv.FormatFloat(ours, 'f', decimals, 64) == theirs
}

// checkRates holds the mean requests per second of a row to the report's, at the
// precision the report printed. The span is not given any tolerance: the figures
// of a text report are the span's own, rounded up to whole seconds.
func checkRates(tb testing.TB, what string, got corpus.Triple, dur float64, rate corpus.Rates) {
	tb.Helper()

	for _, r := range []struct {
		name   string
		count  int64
		theirs string
	}{
		{"total", got.Total, rate.Total.String()},
		{"ok", got.OK, rate.OK.String()},
		{"ko", got.KO, rate.KO.String()},
	} {
		if ours := float64(r.count) / dur; !sameAtPrecision(ours, r.theirs) {
			tb.Errorf("%s: mean %s requests/sec = %v, report says %s", what, r.name, ours, r.theirs)
		}
	}
}

// checkReport holds every row of a report to the fold of the decoded records:
// the counts exactly, the rates at the printed precision. It returns how many
// request and group rows it found in the fold, so the caller can say whether the
// report describes all of them. A row of the report that the log does not have
// is an error.
func checkReport(tb testing.TB, rep corpus.Report, ta gatlingtest.Tally, dur float64) (rows int) {
	tb.Helper()

	source := filepath.Base(rep.Source)
	paths := rep.Paths()

	for _, node := range rep.Nodes {
		var (
			got  corpus.Triple
			ok   bool
			what string
		)

		switch node.Kind {
		case corpus.KindRoot:
			got, ok, what = ta.Global, true, "root"
		case corpus.KindGroup:
			k := gatlingtest.Key{Path: strings.Join(append(paths[node.ID], node.Name), ",")}
			got, ok = ta.Groups[k]
			what = "group " + strconv.Quote(k.Path)
		case corpus.KindRequest:
			k := gatlingtest.Key{Path: strings.Join(paths[node.ID], ","), Name: node.Name}
			got, ok = ta.Requests[k]
			what = "request " + strconv.Quote(node.Name) + " under " + strconv.Quote(k.Path)
		}

		if !ok {
			tb.Errorf("%s is in the report but not in the decoded log", what)

			continue
		}

		if node.Kind != corpus.KindRoot {
			rows++
		}

		what = source + " " + what

		if got != node.Requests {
			tb.Errorf("%s: counts = %+v, report says %+v", what, got, node.Requests)
		}

		checkRates(tb, what, got, dur, node.Rate)
	}

	return rows
}

// Two recordings of the same simulation legitimately differ in three ways:
// every timing value (timestamps and cumulated response times), the run's
// identity (id and Gatling version), and file order — concurrent virtual users
// interleave differently on every run, so order is not evidence of anything.
// Everything else must agree exactly, as a multiset.
//
// The version gate's warning goes with identity. It is a statement about which
// version wrote the log, not about what the log holds, and only a run above the
// supported range carries one — so comparing it would make an above-range run
// unequal to an in-range one by construction, which is precisely the case the
// canary's version list exists to try.
var (
	timing   = regexp.MustCompile(`\b(start|end|timestamp|cumulated)=-?\d+`)
	identity = regexp.MustCompile(`\brun="[^"]*"|\bversion=\S+`)
	lineNo   = regexp.MustCompile(`(?m)^\d+ `)
)

func maskedSorted(t *testing.T, dir string) []string {
	t.Helper()

	f, err := os.Open(filepath.Join(dir, "simulation.log")) //nolint:gosec // a corpus path from the test's own glob
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()

	stream, err := codec.Canonical(f)
	if err != nil {
		t.Fatalf("%s: %v", dir, err)
	}

	s := string(stream)
	s = timing.ReplaceAllString(s, "$1=…")
	s = identity.ReplaceAllString(s, "…")
	s = lineNo.ReplaceAllString(s, "")

	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	lines = slices.DeleteFunc(lines, func(l string) bool { return strings.HasPrefix(l, "WARNING ") })
	slices.Sort(lines)

	return lines
}

// checkRun reads the two report files in dir and holds both to the fold ta of
// the decoded log: every row of each, the root of each included, and, for
// stats.json, that it describes as many requests and groups as the log has. A
// report that cannot be read is the returned error; a disagreement is reported
// through t.
func checkRun(tb testing.TB, dir string, ta gatlingtest.Tally, dur float64) error {
	tb.Helper()

	global, stats, err := readReports(dir)
	if err != nil {
		return err
	}

	checkReport(tb, global, ta, dur)

	if rows, want := checkReport(tb, stats, ta, dur), len(ta.Requests)+len(ta.Groups); rows != want {
		tb.Errorf("stats.json describes %d requests and groups, the log has %d", rows, want)
	}

	return nil
}
