//go:build integration

package text_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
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

			if err := checkRun(t, dir, ta, dur); err != nil {
				t.Fatal(err)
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

// recorder is a testing.TB that keeps what a check reports instead of failing
// the test, so a test can hold the check itself to a spoiled report.
type recorder struct {
	testing.TB

	msgs []string
}

func (r *recorder) Errorf(format string, args ...any) {
	r.msgs = append(r.msgs, fmt.Sprintf(format, args...))
}

// rootBlock matches the first "<key>": { "total": <n>, "ok": <n>, "ko": <n> } of
// a report file. In both report files of a run that block is the root's: global_stats.json
// states nothing else, and stats.json opens with the run total.
func rootBlock(key string) *regexp.Regexp {
	return regexp.MustCompile(`(?s)("` + key + `":\s*\{\s*"total":\s*)([0-9.]+)(,\s*"ok":\s*)([0-9.]+)(,\s*"ko":\s*)([0-9.]+)`)
}

// spoilRoot rewrites one figure of the first block named key in the file name of
// dir: which is 0 for total, 1 for ok, 2 for ko. It sets that figure to value.
func spoilRoot(t *testing.T, dir, name, key string, which int, value string) {
	t.Helper()

	path := filepath.Join(dir, name)

	raw, err := os.ReadFile(path) //nolint:gosec // a path under t.TempDir()
	if err != nil {
		t.Fatal(err)
	}

	re := rootBlock(key)
	done := false

	out := re.ReplaceAllStringFunc(string(raw), func(m string) string {
		if done {
			return m
		}

		done = true
		parts := re.FindStringSubmatch(m)
		parts[2+2*which] = value

		return strings.Join(parts[1:], "")
	})

	if !done {
		t.Fatalf("%s has no %q block", path, key)
	}

	if out == string(raw) {
		t.Fatalf("%s: setting %s to %s changed nothing", path, key, value)
	}

	if err := os.WriteFile(path, []byte(out), 0o600); err != nil { //nolint:gosec // a path under t.TempDir()
		t.Fatal(err)
	}
}

// A disagreement at the root of either report file fails the check, names the
// file and the figure. TestReport and TestCanary both run checkRun, so this is
// what holds both of them: the root of each file is spoiled in its counts and in
// its mean rate, one figure at a time, on a copy of the 3.11.5 recording.
func TestARootThatDisagreesWithTheLogFailsTheCheck(t *testing.T) {
	t.Parallel()

	ta := codec.FoldRecords(t, filepath.Join(codec.Corpus, "3.11.5"))
	dur := ta.Seconds()

	for _, file := range []string{"global_stats.json", "stats.json"} {
		for _, fig := range []struct {
			key, name string
			which     int
			value     string
			want      []string
		}{
			{"numberOfRequests", "total count", 0, "37", []string{"root", "counts", "Total:36", "Total:37"}},
			{"numberOfRequests", "ok count", 1, "19", []string{"root", "counts", "OK:18", "OK:19"}},
			{"numberOfRequests", "ko count", 2, "17", []string{"root", "counts", "KO:18", "KO:17"}},
			{"meanNumberOfRequestsPerSecond", "total rate", 0, "10.0", []string{"root", "mean total requests/sec", "10.0"}},
			{"meanNumberOfRequestsPerSecond", "ok rate", 1, "5.5", []string{"root", "mean ok requests/sec", "5.5"}},
			{"meanNumberOfRequestsPerSecond", "ko rate", 2, "3.5", []string{"root", "mean ko requests/sec", "3.5"}},
		} {
			t.Run(file+"/"+fig.name, func(t *testing.T) {
				t.Parallel()

				dir := copyReport(t, "")
				spoilRoot(t, dir, file, fig.key, fig.which, fig.value)

				r := &recorder{TB: t}
				if err := checkRun(r, dir, ta, dur); err != nil {
					t.Fatalf("checkRun: %v", err)
				}

				if len(r.msgs) == 0 {
					t.Fatalf("checkRun found nothing wrong with a root of %s whose %s is %s", file, fig.name, fig.value)
				}

				for _, msg := range r.msgs {
					if strings.Contains(msg, file) && allIn(msg, fig.want) {
						return
					}
				}

				t.Errorf("checkRun said %q, want one line naming %s with %q", r.msgs, file, fig.want)
			})
		}
	}
}

func allIn(s string, parts []string) bool {
	for _, p := range parts {
		if !strings.Contains(s, p) {
			return false
		}
	}

	return true
}

// A run whose users started and ended and which sent no request and opened no
// group writes a stats.json that holds its total and nothing beneath it. That
// is a shape of a real run, and the check passed it before the shared reader:
// the reader that rejects a total-only file for the other artefacts must not
// reject it here.
func TestARunWithNoRequestAndNoGroupHasItsRootChecked(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	log := "ASSERTION\tAAEBAAICAAAAAAAAAPA/\n" +
		"RUN\tio.galaxio.parsec.corpus.CorpusSimulation\tcorpussimulation\t1788379664977\t \t3.11.5\n" +
		"USER\tCorpus recording\tSTART\t1788379665000\n" +
		"USER\tCorpus recording\tEND\t1788379667000\n"

	const figures = `"numberOfRequests": {"total": 0, "ok": 0, "ko": 0},
  "meanNumberOfRequestsPerSecond": {"total": 0.0, "ok": 0.0, "ko": 0.0}`

	files := map[string]string{
		"simulation.log":    log,
		"global_stats.json": `{"name": "All Requests", ` + figures + `}`,
		"stats.json": `{"type": "GROUP", "name": "All Requests", "path": "", ` +
			`"pathFormatted": "group_missing-name--1146707516", "stats": {"name": "All Requests", ` + figures + `}}`,
	}

	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	ta := codec.FoldRecords(t, dir)
	if ta.Global.Total != 0 || len(ta.Requests)+len(ta.Groups) != 0 {
		t.Fatalf("the fixture's fold = %+v, want a run with no request and no group", ta)
	}

	r := &recorder{TB: t}
	if err := checkRun(r, dir, ta, ta.Seconds()); err != nil {
		t.Fatalf("checkRun of a run with no request and no group: %v", err)
	}

	if len(r.msgs) != 0 {
		t.Errorf("checkRun = %q, want no disagreement: the report states what the log holds", r.msgs)
	}
}
