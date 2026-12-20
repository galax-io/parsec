package gatlingtest

import (
	"bytes"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/galax-io/parsec/gatling"
)

func TestByLineNumbersARecordByItsLine(t *testing.T) {
	t.Parallel()

	if got := ByLine(1, gatling.Record{Line: 7}); got != 7 {
		t.Errorf("ByLine(1, Line 7) = %d, want 7", got)
	}
}

func TestByPositionNumbersARecordByItsPosition(t *testing.T) {
	t.Parallel()

	if got := ByPosition(3, gatling.Record{Line: 0}); got != 3 {
		t.Errorf("ByPosition(3, Line 0) = %d, want 3", got)
	}
}

// fakeRecords is a record reader on a slice: the shared code reads a codec only
// through this surface, so a fake serves for its tests.
type fakeRecords struct {
	header     gatling.Header
	assertions []string
	warnings   []gatling.Warning
	recs       []gatling.Record
	next       int
	err        error // returned by Next after the records, instead of io.EOF
}

func (f *fakeRecords) Header() gatling.Header      { return f.header }
func (f *fakeRecords) Assertions() []string        { return f.assertions }
func (f *fakeRecords) Warnings() []gatling.Warning { return f.warnings }

func (f *fakeRecords) Next() (gatling.Record, error) {
	if f.next < len(f.recs) {
		f.next++

		return f.recs[f.next-1], nil
	}

	if f.err != nil {
		return gatling.Record{}, f.err
	}

	return gatling.Record{}, io.EOF
}

// codecOf is a Codec whose NewReader returns r, numbering records by number.
func codecOf(r *fakeRecords, number Numbering) Codec {
	return Codec{
		NewReader: func(io.Reader) (RecordReader, error) { return r, nil },
		Number:    number,
	}
}

var testHeader = gatling.Header{
	SimulationClass: "demo.Sim",
	RunID:           "run-1",
	Start:           1700000000000,
	Description:     "a run",
	Version:         gatling.Version{Major: 3, Minor: 11, Patch: 5},
}

const headerLine = `HEADER class="demo.Sim" run="run-1" start=1700000000000 description="a run" version=3.11.5`

func canonicalLines(t *testing.T, c Codec) []string {
	t.Helper()

	got, err := c.Canonical(strings.NewReader(""))
	if err != nil {
		t.Fatalf("Canonical: %v", err)
	}

	return strings.Split(strings.TrimSuffix(string(got), "\n"), "\n")
}

func TestCanonicalWritesTheHeaderFirst(t *testing.T) {
	t.Parallel()

	lines := canonicalLines(t, codecOf(&fakeRecords{header: testHeader}, ByPosition))

	if lines[0] != headerLine {
		t.Errorf("first line = %q, want %q", lines[0], headerLine)
	}
}

func TestCanonicalWritesAssertionsThenWarningsAfterTheHeaderAndBeforeAnyRecord(t *testing.T) {
	t.Parallel()

	warn := gatling.Warning{
		Version: gatling.Version{Major: 4},
		Min:     gatling.Version{Major: 3, Minor: 11, Patch: 5},
		Max:     gatling.Version{Major: 3, Minor: 15, Patch: 1},
	}
	r := &fakeRecords{
		header:     testHeader,
		assertions: []string{"a1", "a2"},
		warnings:   []gatling.Warning{warn},
		recs:       []gatling.Record{{Kind: gatling.KindError, Message: "boom", Timestamp: 9}},
	}

	want := []string{
		headerLine,
		`ASSERTION payload="a1"`,
		`ASSERTION payload="a2"`,
		"WARNING " + warn.String(),
		`1 ERROR message="boom" timestamp=9`,
	}

	if got := canonicalLines(t, codecOf(r, ByPosition)); !slices.Equal(got, want) {
		t.Errorf("Canonical lines:\n got  %q\n want %q", got, want)
	}
}

func TestCanonicalNumbersRecordsByThePositionFromOne(t *testing.T) {
	t.Parallel()

	r := &fakeRecords{header: testHeader, recs: []gatling.Record{
		{Kind: gatling.KindAssertion, Payload: "p", Line: 40},
		{Kind: gatling.KindAssertion, Payload: "p", Line: 41},
		{Kind: gatling.KindAssertion, Payload: "p", Line: 42},
	}}

	got := canonicalLines(t, codecOf(r, ByPosition))

	for i, want := range []string{`1 ASSERTION payload="p"`, `2 ASSERTION payload="p"`, `3 ASSERTION payload="p"`} {
		if got[1+i] != want {
			t.Errorf("record %d line = %q, want %q", i+1, got[1+i], want)
		}
	}
}

func TestCanonicalNumbersRecordsByTheirLineWithByLine(t *testing.T) {
	t.Parallel()

	r := &fakeRecords{header: testHeader, recs: []gatling.Record{
		{Kind: gatling.KindAssertion, Payload: "p", Line: 5},
		{Kind: gatling.KindAssertion, Payload: "p", Line: 9},
	}}

	got := canonicalLines(t, codecOf(r, ByLine))

	if want := []string{`5 ASSERTION payload="p"`, `9 ASSERTION payload="p"`}; !slices.Equal(got[1:], want) {
		t.Errorf("record lines = %q, want %q", got[1:], want)
	}
}

func TestCanonicalOfAStreamWithNoRecordIsItsHeaderLinesAndNoError(t *testing.T) {
	t.Parallel()

	r := &fakeRecords{header: testHeader, assertions: []string{"a"}}

	want := []string{headerLine, `ASSERTION payload="a"`}

	if got := canonicalLines(t, codecOf(r, ByPosition)); !slices.Equal(got, want) {
		t.Errorf("Canonical lines = %q, want %q", got, want)
	}
}

func TestCanonicalOfAStreamWithNoRecordKeepsItsWarning(t *testing.T) {
	t.Parallel()

	warn := gatling.Warning{
		Version: gatling.Version{Major: 4},
		Min:     gatling.Version{Major: 3, Minor: 11, Patch: 5},
		Max:     gatling.Version{Major: 3, Minor: 15, Patch: 1},
	}
	r := &fakeRecords{header: testHeader, assertions: []string{"a"}, warnings: []gatling.Warning{warn}}

	want := []string{headerLine, `ASSERTION payload="a"`, "WARNING " + warn.String()}

	if got := canonicalLines(t, codecOf(r, ByPosition)); !slices.Equal(got, want) {
		t.Errorf("Canonical lines:\n got  %q\n want %q", got, want)
	}
}

func TestCanonicalReturnsTheErrorOfNewReaderAsItIsAndDoesNotUseTheReader(t *testing.T) {
	t.Parallel()

	boom := errors.New("cannot open")
	// The reader that comes with the error is a nil pointer in a non-nil
	// interface, as an adapter that returns a codec's constructor gives: using
	// it would panic.
	var nilReader *fakeRecords

	c := Codec{
		NewReader: func(io.Reader) (RecordReader, error) { return nilReader, boom },
		Number:    ByPosition,
	}

	got, err := c.Canonical(strings.NewReader(""))
	if !errors.Is(err, boom) || got != nil {
		t.Errorf("Canonical = %q, %v; want nil and the NewReader error", got, err)
	}
}

func TestCanonicalReturnsTheErrorOfNextAsItIsWithNoForm(t *testing.T) {
	t.Parallel()

	boom := errors.New("cut short")
	r := &fakeRecords{
		header: testHeader,
		recs:   []gatling.Record{{Kind: gatling.KindAssertion, Payload: "p"}},
		err:    boom,
	}

	got, err := codecOf(r, ByPosition).Canonical(strings.NewReader(""))
	if !errors.Is(err, boom) || got != nil {
		t.Errorf("Canonical = %q, %v; want nil and the Next error", got, err)
	}
}

func TestWriteRecordLinePerKind(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name string
		rec  gatling.Record
		want string
	}{
		{
			"user",
			gatling.Record{Kind: gatling.KindUser, Scenario: "s", Event: gatling.EventStart, Timestamp: 5},
			`4 USER scenario="s" event=START timestamp=5`,
		},
		{
			"request",
			gatling.Record{
				Kind: gatling.KindRequest, Groups: []string{"g1", "g2"}, Name: "GET /", Start: 10, End: 20,
				Status: gatling.StatusKO, Message: "boom",
			},
			`4 REQUEST groups=["g1" "g2"] name="GET /" start=10 end=20 status=KO message="boom"`,
		},
		{
			"group",
			gatling.Record{
				Kind: gatling.KindGroup, Groups: []string{"g"}, Start: 1, End: 9, CumulatedResponseTime: 7, Status: gatling.StatusOK,
			},
			`4 GROUP groups=["g"] start=1 end=9 cumulated=7 status=OK`,
		},
		{
			"error",
			gatling.Record{Kind: gatling.KindError, Message: "bad", Timestamp: 3},
			`4 ERROR message="bad" timestamp=3`,
		},
		{
			"assertion",
			gatling.Record{Kind: gatling.KindAssertion, Payload: "x"},
			`4 ASSERTION payload="x"`,
		},
		{"run", gatling.Record{Kind: gatling.KindRun}, "4 RUN unexpected in the event stream"},
		{"unknown", gatling.Record{Kind: gatling.KindUnknown}, "4 unknown unexpected in the event stream"},
		{"a kind outside the declared ones", gatling.Record{Kind: gatling.Kind(99)}, "4 Kind(99)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var b bytes.Buffer

			WriteRecord(&b, 4, tc.rec)

			if got := strings.TrimSuffix(b.String(), "\n"); got != tc.want {
				t.Errorf("WriteRecord = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestFirstDiffNumbersLinesFromOne(t *testing.T) {
	t.Parallel()

	got := FirstDiff([]byte("a\nb\n"), []byte("x\nb\n"))

	if want := "line 1:\n got  a\n want x"; got != want {
		t.Errorf("FirstDiff = %q, want %q", got, want)
	}
}

func TestFirstDiffNamesTheFirstDifferingLine(t *testing.T) {
	t.Parallel()

	got := FirstDiff([]byte("a\nb\nc\nd\n"), []byte("a\nb\nX\nY\n"))

	if want := "line 3:\n got  c\n want X"; got != want {
		t.Errorf("FirstDiff = %q, want %q", got, want)
	}
}

func TestFirstDiffOfAPrefixReportsBothLengths(t *testing.T) {
	t.Parallel()

	got := FirstDiff([]byte("a\nb"), []byte("a\nb\nc\nd"))

	if want := "got 2 lines, want 4"; got != want {
		t.Errorf("FirstDiff = %q, want %q", got, want)
	}
}

func TestFirstDiffOfEqualStreamsNamesNoLine(t *testing.T) {
	t.Parallel()

	got := FirstDiff([]byte("a\nb"), []byte("a\nb"))

	if want := "got 2 lines, want 2"; got != want {
		t.Errorf("FirstDiff = %q, want %q", got, want)
	}
}
