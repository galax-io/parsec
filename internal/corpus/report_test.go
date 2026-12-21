package corpus_test

import (
	"cmp"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/galax-io/parsec/internal/corpus"
)

// repoPath resolves a path against the repository root. A test runs with its
// own package directory as the working directory, so the corpus is two levels
// up. Spelled the way gatling/binary/helpers_test.go spells it, so the two
// agree when parsec#59 merges the corpus helpers into one place.
func repoPath(parts ...string) string {
	return filepath.Join(append([]string{"..", ".."}, parts...)...)
}

func corpusDir(version string) string {
	return repoPath("testdata", "corpus", "gatling", version)
}

// row is one expected line of a run's own report, addressed the way a decoded
// log addresses it: by the names of its enclosing groups, never by Gatling's
// internal row hash.
type row struct {
	path  string // ancestor names, "/"-joined; empty at the root
	name  string
	kind  corpus.NodeKind
	total int64
	ok    int64
	ko    int64
}

// The tree each recording's own report states.
//
// Two shapes, because the probe changed. The 3.11.5 and 3.12.0 entries predate
// the v0.0.5 probe and say so in their own RECORDING.md: 36 requests, no
// Cyrillic request name, and the group recorded as "inner  with comma" with two
// spaces, because a text simulation.log separates a group path with commas and
// Gatling substitutes a space before writing. The binary versions record the
// declared name with its comma intact. Both spellings are correct for their own
// format, and this table is where that stops being a surprise.
var (
	oldProbe = []row{
		{"", "All Requests", corpus.KindRoot, 36, 18, 18},
		{"", "outer", corpus.KindGroup, 6, 0, 6},
		{"outer", "inner  with comma", corpus.KindGroup, 6, 0, 6},
		{"outer/inner  with comma", "GET /fail", corpus.KindRequest, 6, 0, 6},
		{"outer/inner  with comma", "GET /slow", corpus.KindRequest, 6, 6, 0},
		{"outer", "GET /ok", corpus.KindRequest, 6, 6, 0},
		{"", "connect refused", corpus.KindRequest, 6, 0, 6},
		{"", "GET /ok", corpus.KindRequest, 6, 6, 0},
		{"", "unknown host", corpus.KindRequest, 6, 0, 6},
	}

	currentProbe = []row{
		{"", "All Requests", corpus.KindRoot, 102, 84, 18},
		{"", "outer", corpus.KindGroup, 6, 0, 6},
		{"outer", "inner, with comma", corpus.KindGroup, 6, 0, 6},
		{"outer/inner, with comma", "GET /fail", corpus.KindRequest, 6, 0, 6},
		{"outer/inner, with comma", "GET /slow", corpus.KindRequest, 6, 6, 0},
		{"outer", "GET /ok", corpus.KindRequest, 66, 66, 0},
		{"", "connect refused", corpus.KindRequest, 6, 0, 6},
		{"", "GET /ok", corpus.KindRequest, 6, 6, 0},
		{"", "Проверка /ok", corpus.KindRequest, 6, 6, 0},
		{"", "unknown host", corpus.KindRequest, 6, 0, 6},
	}
)

// rowsOf renders a report as the sorted set of rows above, so a comparison is
// against what the report says rather than against the order it happened to say
// it in.
func rowsOf(rep corpus.Report) []row {
	out := make([]row, 0, len(rep.Nodes))

	for _, n := range rep.Nodes {
		out = append(out, row{
			path:  strings.Join(rep.Path(n), "/"),
			name:  n.Name,
			kind:  n.Kind,
			total: n.Requests.Total,
			ok:    n.Requests.OK,
			ko:    n.Requests.KO,
		})
	}

	return sorted(out)
}

func sorted(rows []row) []row {
	out := slices.Clone(rows)
	slices.SortFunc(out, func(a, b row) int {
		return cmp.Or(
			cmp.Compare(a.path, b.path),
			cmp.Compare(a.name, b.name),
			cmp.Compare(a.kind, b.kind),
		)
	})

	return out
}

// compareRows reports every difference rather than the first, so one run of the
// test says everything that disagreed.
func compareRows(t *testing.T, what string, got, want []row) {
	t.Helper()

	if len(got) != len(want) {
		t.Errorf("%s: %d rows, want %d", what, len(got), len(want))
	}

	for i := 0; i < len(got) && i < len(want); i++ {
		if got[i] != want[i] {
			t.Errorf("%s: row %d is\n  got  %+v\n  want %+v", what, i, got[i], want[i])
		}
	}
}

// Every recording states its own numbers in whatever artefact its version
// wrote, and every one of those must read back as the same tree.
func TestAccountsStateTheTreeTheRunRecorded(t *testing.T) {
	t.Parallel()

	tests := []struct {
		version string
		// sources that state the whole tree, and what it is
		tree []row
		// sources that state the run total alone, by design
		rootOnly []string
	}{
		{"3.11.5", oldProbe, []string{"global_stats.json"}},
		{"3.12.0", oldProbe, []string{"global_stats.json"}},
		{"3.13.1", currentProbe, []string{"js/global_stats.json", "console.txt"}},
		{"3.14.9", currentProbe, []string{"console.txt"}},
		{"3.15.1", currentProbe, []string{"console.txt"}},
	}

	for _, tt := range tests {
		t.Run(tt.version, func(t *testing.T) {
			t.Parallel()

			accounts, err := corpus.Accounts(corpusDir(tt.version))
			if err != nil {
				t.Fatalf("Accounts: %v", err)
			}

			if len(accounts) == 0 {
				t.Fatal("the recording carries no account of its own numbers, so it proves nothing")
			}

			rootOnly := map[string]bool{}
			for _, s := range tt.rootOnly {
				rootOnly[s] = true
			}

			trees := 0

			for source, rep := range accounts {
				root, ok := rep.Root()
				if !ok {
					t.Errorf("%s states no run total", source)

					continue
				}

				want := tt.tree[0]
				if got := (row{"", root.Name, root.Kind, root.Requests.Total, root.Requests.OK, root.Requests.KO}); got != want {
					t.Errorf("%s: run total is\n  got  %+v\n  want %+v", source, got, want)
				}

				if rootOnly[source] {
					if len(rep.Nodes) != 1 {
						t.Errorf("%s states %d rows; it carries the run total alone", source, len(rep.Nodes))
					}

					continue
				}

				trees++

				compareRows(t, source, rowsOf(rep), sorted(tt.tree))
			}

			if trees == 0 {
				t.Error("no account stated a per-request tree; the recording proves only its own totals")
			}
		})
	}
}

// A recording is not required to carry every artefact — which ones exist is the
// tool version's decision, taken at capture time and unrecoverable afterwards.
// This pins what each version actually left behind, so a recording that loses a
// file fails here rather than quietly being checked against less.
func TestAccountsAreTheOnesTheVersionWrote(t *testing.T) {
	t.Parallel()

	tests := []struct {
		version string
		want    []string
	}{
		{"3.11.5", []string{"global_stats.json", "stats.json"}},
		{"3.12.0", []string{"global_stats.json", "stats.json"}},
		// 3.13.1 also ships an index.html, and it is deliberately absent from
		// this list: its statistics table is filled in by JavaScript at page
		// load, so the file states no figures and Accounts leaves it out.
		{"3.13.1", []string{"console.txt", "js/global_stats.json", "js/stats.json"}},
		{"3.14.9", []string{"console.txt", "index.html"}},
		{"3.15.1", []string{"console.txt", "index.html"}},
	}

	for _, tt := range tests {
		t.Run(tt.version, func(t *testing.T) {
			t.Parallel()

			accounts, err := corpus.Accounts(corpusDir(tt.version))
			if err != nil {
				t.Fatalf("Accounts: %v", err)
			}

			got := make([]string, 0, len(accounts))
			for source := range accounts {
				got = append(got, source)
			}

			if strings.Join(sortedStrings(got), " ") != strings.Join(tt.want, " ") {
				t.Errorf("accounts are %v, want %v", sortedStrings(got), tt.want)
			}
		})
	}
}

func sortedStrings(in []string) []string {
	out := slices.Clone(in)
	slices.Sort(out)

	return out
}

// The 3.13.x report is the one shape that exists and states nothing. It must
// come back as ErrNoFigures rather than as an error, because the figures really
// are absent from the file, and rather than as an empty report, because a
// caller that treated it as an account would compare against nothing.
func TestAJavaScriptFilledReportStatesNoFigures(t *testing.T) {
	t.Parallel()

	_, err := corpus.FromReportHTML(filepath.Join(corpusDir("3.13.1"), "index.html"))
	if !errors.Is(err, corpus.ErrNoFigures) {
		t.Fatalf("FromReportHTML = _, %v; want ErrNoFigures", err)
	}
}

// A report whose statistics table this reader does not recognise must fail, not
// come back empty. A reader that silently found nothing in a report it was
// handed cannot be told from one that checked everything and was satisfied —
// which is the failure this whole package exists to prevent.
func TestAnUnrecognisedReportFails(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "index.html")
	if err := os.WriteFile(path, []byte("<html><body><p>a report from some later Gatling</p></body></html>"), 0o600); err != nil {
		t.Fatal(err)
	}

	_, err := corpus.FromReportHTML(path)
	if err == nil {
		t.Fatal("FromReportHTML accepted a report with no statistics table")
	}

	if errors.Is(err, corpus.ErrNoFigures) {
		t.Fatalf("an unrecognised report read as a known absence: %v", err)
	}
}

// Attribute ordering is an unfamiliar row shape, not an absence of figures.
func TestUnrecognisedStatisticsRowsFailTheRead(t *testing.T) {
	t.Parallel()

	doc, _ := unrecognisedRowsFixture(t)
	path := writeReport(t, doc)

	_, err := corpus.FromReportHTML(path)
	if err == nil {
		t.Fatal("FromReportHTML accepted statistics rows it could not recognise")
	}

	if errors.Is(err, corpus.ErrNoFigures) {
		t.Fatalf("unrecognised statistics rows read as a known absence: %v", err)
	}
}

// A console total cannot replace an HTML account whose tree was not understood.
func TestAnUnrecognisedHTMLAccountFailsTheCall(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "index.html")
	consolePath := filepath.Join(dir, "console.txt")
	doc, console := unrecognisedRowsFixture(t)

	if err := os.WriteFile(path, []byte(doc), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(consolePath, console, 0o600); err != nil {
		t.Fatal(err)
	}

	_, err := corpus.Accounts(dir)
	if err == nil {
		t.Fatal("Accounts skipped unrecognised HTML rows and returned only the console account")
	}

	if errors.Is(err, corpus.ErrNoFigures) {
		t.Fatalf("Accounts returned a known absence for unreadable HTML rows: %v", err)
	}
}

// unrecognisedRowsFixture derives a hand-edited HTML fixture and retains the
// console account from the same recorded run.
func unrecognisedRowsFixture(t *testing.T) (string, []byte) {
	t.Helper()

	raw, err := os.ReadFile(filepath.Join(corpusDir("3.15.1"), "index.html"))
	if err != nil {
		t.Fatal(err)
	}

	doc := string(raw)
	if rows := strings.Count(doc, `<tr id="`); rows != len(currentProbe) {
		t.Fatalf("fixture source carries %d row openings; want %d", rows, len(currentProbe))
	}

	if !strings.Contains(doc, `<tr id="ROOT"`) {
		t.Fatal("fixture source has no ROOT row to change")
	}

	console, err := os.ReadFile(filepath.Join(corpusDir("3.15.1"), "console.txt"))
	if err != nil {
		t.Fatal(err)
	}

	return strings.ReplaceAll(doc, `<tr id="`, `<tr class="row" id="`), console
}

// Only data rows within the two statistics tables distinguish unfamiliar
// markup from a known absence. Column headings and other tables do not.
func TestZeroMatchedRowsDistinguishUnfamiliarMarkupFromEmptyTables(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		head      string
		body      string
		outside   string
		noFigures bool
	}{
		{"unfamiliar head row", `<tbody><tr class="row" id="ROOT"><td>102</td></tr></tbody>`, "", "", false},
		{"unfamiliar body row", "", `<tbody><tr class="row" id="req_x"><td>102</td></tr></tbody>`, "", false},
		{"direct table row", "", `<tr class="row" id="req_x"><td>102</td></tr>`, "", false},
		{"row without attributes", "", `<tr><td>102</td></tr>`, "", false},
		{"row with newline", "", "<tr\nclass=\"row\"><td>102</td></tr>", "", false},
		{"self-closing row", "", `<tr/>`, "", false},
		{"uppercase row", "", `<TR class="row"><td>102</td></TR>`, "", false},
		{"empty tables", "", "", "", true},
		{"headings and empty bodies", `<thead><tr><th>Total</th></tr></thead><tbody></tbody>`, `<tbody></tbody>`, "", true},
		{"multiline heading with attributes", "<THEAD\nclass=\"columns\">\n<TR><TH>Total</TH></TR>\n</THEAD><tbody></tbody>", "", "", true},
		{
			"all paired headings", `<thead><tr><th>Total</th></tr></thead><thead><tr><th>OK</th></tr></thead>`,
			`<thead><tr><th>Name</th></tr></thead>`, "", true,
		},
		{"row between paired headings", `<thead><tr><th>Total</th></tr></thead><tr class="row"><td>102</td></tr>` +
			`<thead><tr><th>OK</th></tr></thead>`, "", "", false},
		{
			"unclosed heading leaves rows visible", `<thead><tr><th>Total</th></tr><tbody><tr class="row"><td>102</td></tr></tbody>`,
			"", "", false,
		},
		{"track is not a row", `<tbody><track id="ROOT"></track></tbody>`, "", "", true},
		{"outside table and script rows", "", "", `<table><tr id="ROOT"><td>102</td></tr></table>` +
			`<script>const row = '<tr id="req_x"><td>102</td></tr>';</script>`, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			doc := tt.outside + `<table id="container_statistics_head">` + tt.head + `</table>` +
				`<table id="container_statistics_body">` + tt.body + `</table>` + tt.outside
			path := writeReport(t, doc)

			_, err := corpus.FromReportHTML(path)
			if err == nil {
				t.Fatal("FromReportHTML accepted statistics tables with no supported rows")
			}

			if got := errors.Is(err, corpus.ErrNoFigures); got != tt.noFigures {
				t.Fatalf("errors.Is(error, ErrNoFigures) = %t; want %t; error: %v", got, tt.noFigures, err)
			}

			if !strings.Contains(err.Error(), path) {
				t.Errorf("the error %q must identify the report", err)
			}
		})
	}
}

// Accounts fails on an artefact it cannot read rather than leaving it out. The
// point of holding a decoder to a report is lost if an unreadable report reads
// as agreement.
func TestAnUnreadableAccountFailsTheCall(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "stats.json"), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := corpus.Accounts(dir); err == nil {
		t.Fatal("Accounts accepted a stats.json it could not parse")
	}
}

// A directory with no artefacts is not an error here: what to do about a
// recording that proves nothing differs between a test over the committed
// corpus and a canary over a run that finished a minute ago, so the caller
// decides.
func TestADirectoryWithNoAccountsIsEmptyNotAnError(t *testing.T) {
	t.Parallel()

	accounts, err := corpus.Accounts(t.TempDir())
	if err != nil {
		t.Fatalf("Accounts: %v", err)
	}

	if len(accounts) != 0 {
		t.Fatalf("Accounts found %d accounts in an empty directory", len(accounts))
	}
}

// writeReport puts one HTML report in a temp directory and returns its path.
func writeReport(t *testing.T, body string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "index.html")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}

	return path
}

// The statistics tables are two, and losing either is the same failure: the
// markup is no longer the shape this reader knows. Losing the head table alone
// used to pass the first check and surface from validate as "0 rows have no
// parent" — a corrupt-report message for a changed-markup cause.
func TestAReportMissingEitherStatisticsTableFails(t *testing.T) {
	t.Parallel()

	row := `<tr id="req_x-1" data-parent="ROOT">` +
		`<td class="total col-1"><span class="ellipsed-name">GET /x</span></td>` +
		`<td class="value total col-2">2</td><td class="value ok col-3">2</td>` +
		`<td class="value ko col-4">0</td></tr>`

	tests := []struct {
		name string
		doc  string
	}{
		{"no body table", `<table id="container_statistics_head"><tr id="ROOT">` +
			`<td class="total col-1"><span class="ellipsed-name">All Requests</span></td>` +
			`<td class="value total col-2">2</td><td class="value ok col-3">2</td>` +
			`<td class="value ko col-4">0</td></tr></table>`},
		{"no head table, so no run total", `<table id="container_statistics_body">` + row + `</table>`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := corpus.FromReportHTML(writeReport(t, tt.doc))
			if err == nil {
				t.Fatal("FromReportHTML accepted a report with a statistics table missing")
			}

			if errors.Is(err, corpus.ErrNoFigures) {
				t.Fatalf("a changed report read as a known absence: %v", err)
			}

			if !strings.Contains(err.Error(), "not the shape this reader knows") {
				t.Errorf("the error is %q; it must say the markup changed", err)
			}
		})
	}
}

// The errors table states its cells with class names like "error-col-2". A
// column matcher fenced with \b matches those too, because "-" is not a word
// character — so a row carrying both would have its count read from the wrong
// cell. The two containers keep that table out of scope today; the pattern must
// not depend on it.
func TestAColumnMatcherDoesNotMatchAnotherTablesColumn(t *testing.T) {
	t.Parallel()

	doc := `<table id="container_statistics_head"><tr id="ROOT">` +
		`<td class="total col-1"><span class="ellipsed-name">All Requests</span></td>` +
		`<td class="error-col-2 value ok total">7</td>` +
		`<td class="value total col-2">102</td>` +
		`<td class="value ok col-3">84</td><td class="value ko col-4">18</td>` +
		`</tr></table>` +
		`<table id="container_statistics_body"><tr id="req_x-1" data-parent="ROOT">` +
		`<td class="total col-1"><span class="ellipsed-name">GET /x</span></td>` +
		`<td class="value total col-2">102</td><td class="value ok col-3">84</td>` +
		`<td class="value ko col-4">18</td></tr></table>`

	rep, err := corpus.FromReportHTML(writeReport(t, doc))
	if err != nil {
		t.Fatalf("FromReportHTML: %v", err)
	}

	root, ok := rep.Root()
	if !ok {
		t.Fatal("the report states no run total")
	}

	if root.Requests.Total != 102 {
		t.Errorf("the run total read as %d; the errors table's 7 was matched instead of col-2's 102",
			root.Requests.Total)
	}
}

// A row whose name this reader cannot find is not a row named "". Guessing
// gives every request the empty name, which passes validation and then reads as
// a decoder that lost every request — blaming the codec for a markup change.
func TestARowWithNoRecognisableNameFails(t *testing.T) {
	t.Parallel()

	doc := `<table id="container_statistics_head"><tr id="ROOT">` +
		`<td class="total col-1"><span class="renamed-in-a-later-gatling">All Requests</span></td>` +
		`<td class="value total col-2">2</td><td class="value ok col-3">2</td>` +
		`<td class="value ko col-4">0</td></tr></table>` +
		`<table id="container_statistics_body"></table>`

	_, err := corpus.FromReportHTML(writeReport(t, doc))
	if err == nil {
		t.Fatal("FromReportHTML accepted a row with no name")
	}

	if !strings.Contains(err.Error(), "states no name") {
		t.Errorf("the error is %q; it must say the row has no name", err)
	}
}

// ErrNoFigures means "this artefact carries none", never "this reader got part
// of one". Accounts skips the first and must fail the second, or a half-read
// report is dropped without a word — the failure this package exists to stop.
func TestAHalfReadTreeFailsRatherThanBeingSkipped(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	// A stats.json whose root parses and whose contents key a later Gatling
	// renamed: one row, where a tree was expected.
	body := `{"type":"GROUP","name":"All Requests","pathFormatted":"ROOT",` +
		`"stats":{"numberOfRequests":{"total":102,"ok":84,"ko":18}},"children":{}}`
	if err := os.WriteFile(filepath.Join(dir, "stats.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}

	_, err := corpus.FromStatsJSON(filepath.Join(dir, "stats.json"))
	if err == nil {
		t.Fatal("FromStatsJSON accepted a tree that yielded only a run total")
	}

	if errors.Is(err, corpus.ErrNoFigures) {
		t.Fatalf("a half-read tree reported a known absence, so Accounts would drop it silently: %v", err)
	}

	if _, err := corpus.Accounts(dir); err == nil {
		t.Fatal("Accounts dropped a stats.json it did not understand instead of failing")
	}
}

// A caller that knows its run may have sent no request can read the total of a
// stats.json that holds nothing beneath it. FromStatsJSON stays strict, as the
// test above holds it.
func TestAStatsJSONOfATotalAloneIsReadWhenTheCallerAllowsIt(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	body := `{"type":"GROUP","name":"All Requests","pathFormatted":"ROOT",` +
		`"stats":{"numberOfRequests":{"total":0,"ok":0,"ko":0},` +
		`"meanNumberOfRequestsPerSecond":{"total":0.0,"ok":0.0,"ko":0.0}}}`
	if err := os.WriteFile(filepath.Join(dir, "stats.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}

	rep, err := corpus.FromStatsJSONAllowingTotalOnly(filepath.Join(dir, "stats.json"))
	if err != nil {
		t.Fatalf("FromStatsJSONAllowingTotalOnly: %v", err)
	}

	if len(rep.Nodes) != 1 || rep.Nodes[0].Kind != corpus.KindRoot {
		t.Errorf("rows = %+v, want the run total alone", rep.Nodes)
	}

	if _, err := corpus.FromStatsJSON(filepath.Join(dir, "stats.json")); err == nil {
		t.Error("FromStatsJSON accepted a total alone: it must stay strict")
	}
}

func TestStatsJSONAllowingATotalAloneStillFailsOnAFileItDoesNotUnderstand(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "stats.json")

	if err := os.WriteFile(path, []byte(`{"type":"GROUP","name":"All Requests"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	_, err := corpus.FromStatsJSONAllowingTotalOnly(path)
	if err == nil || !strings.Contains(err.Error(), path) {
		t.Errorf("FromStatsJSONAllowingTotalOnly of a file with no figures = %v, want an error naming %s", err, path)
	}
}

// Gatling nests rows under a group and never under a request. A report that does
// was not understood: its rows would keep the names of their ancestors, and a
// comparison by those names could not tell the request from a group of the same
// name.
func TestAStatsJSONWithARowUnderARequestIsRefused(t *testing.T) {
	t.Parallel()

	const figures = `"stats":{"numberOfRequests":{"total":1,"ok":1,"ko":0},` +
		`"meanNumberOfRequestsPerSecond":{"total":1.0,"ok":1.0,"ko":0.0}}`

	path := filepath.Join(t.TempDir(), "stats.json")
	body := `{"type":"GROUP","name":"All Requests","pathFormatted":"root",` + figures + `,"contents":{` +
		`"req_a":{"type":"REQUEST","name":"a","pathFormatted":"req_a",` + figures + `,"contents":{` +
		`"req_b":{"type":"REQUEST","name":"b","pathFormatted":"req_b",` + figures + `}}}}}`

	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}

	for name, read := range map[string]func(string) (corpus.Report, error){
		"FromStatsJSON":                  corpus.FromStatsJSON,
		"FromStatsJSONAllowingTotalOnly": corpus.FromStatsJSONAllowingTotalOnly,
	} {
		if _, err := read(path); err == nil || !strings.Contains(err.Error(), "req_b") {
			t.Errorf("%s of a row under a request = %v, want an error naming the row", name, err)
		}
	}
}

// Paths states for every row what Path states for one.
func TestPathsAgreesWithPathOnEveryRow(t *testing.T) {
	t.Parallel()

	for _, version := range []string{"3.11.5", "3.13.1", "3.15.1"} {
		accounts, err := corpus.Accounts(corpusDir(version))
		if err != nil {
			t.Fatal(err)
		}

		for source, rep := range accounts {
			paths := rep.Paths()

			if len(paths) != len(rep.Nodes) {
				t.Errorf("%s %s: %d paths for %d rows", version, source, len(paths), len(rep.Nodes))
			}

			for _, n := range rep.Nodes {
				if got, want := paths[n.ID], rep.Path(n); !slices.Equal(got, want) {
					t.Errorf("%s %s: path of row %q = %q, want %q", version, source, n.ID, got, want)
				}
			}
		}
	}
}
