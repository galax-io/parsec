package gatlingtest

import (
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/galax-io/parsec/gatling"
	"github.com/galax-io/parsec/internal/corpus"
)

func request(groups []string, name string, status gatling.Status, start, end int64) gatling.Record {
	return gatling.Record{Kind: gatling.KindRequest, Groups: groups, Name: name, Status: status, Start: start, End: end}
}

func user(event gatling.Event, at int64) gatling.Record {
	return gatling.Record{Kind: gatling.KindUser, Event: event, Timestamp: at}
}

// foldOf folds recs through foldRecords, numbering them by position.
func foldOf(t *testing.T, recs ...gatling.Record) Tally {
	t.Helper()

	ta, err := codecOf(&fakeRecords{recs: recs}, ByPosition).foldRecords(strings.NewReader(""))
	if err != nil {
		t.Fatalf("foldRecords: %v", err)
	}

	return ta
}

func TestAnOKRequestCountsInItsRowAndInGlobal(t *testing.T) {
	t.Parallel()

	ta := foldOf(t, request(nil, "n", gatling.StatusOK, 1, 2))

	want := corpus.Triple{Total: 1, OK: 1}
	if got := ta.Requests[Key{Name: "n"}]; got != want {
		t.Errorf("row = %+v, want %+v", got, want)
	}

	if ta.Global != want {
		t.Errorf("Global = %+v, want %+v", ta.Global, want)
	}
}

func TestAKORequestCountsInItsRowAndInGlobal(t *testing.T) {
	t.Parallel()

	ta := foldOf(t, request(nil, "n", gatling.StatusKO, 1, 2))

	want := corpus.Triple{Total: 1, KO: 1}
	if got := ta.Requests[Key{Name: "n"}]; got != want {
		t.Errorf("row = %+v, want %+v", got, want)
	}

	if ta.Global != want {
		t.Errorf("Global = %+v, want %+v", ta.Global, want)
	}
}

func TestARequestIsKeyedByItsGroupPathAndName(t *testing.T) {
	t.Parallel()

	ta := foldOf(t,
		request([]string{"a", "b"}, "n", gatling.StatusOK, 1, 2),
		request(nil, "m", gatling.StatusOK, 1, 2),
	)

	for _, k := range []Key{{Path: "a,b", Name: "n"}, {Path: "", Name: "m"}} {
		if got := ta.Requests[k]; got.Total != 1 {
			t.Errorf("Requests[%+v] = %+v, want one request", k, got)
		}
	}
}

func TestAGroupCountsInItsRowAndLeavesGlobalAlone(t *testing.T) {
	t.Parallel()

	g := gatling.Record{Kind: gatling.KindGroup, Groups: []string{"a", "b"}, Status: gatling.StatusKO, Start: 1, End: 2}

	ta := foldOf(t, g)

	if got, want := ta.Groups[Key{Path: "a,b"}], (corpus.Triple{Total: 1, KO: 1}); got != want {
		t.Errorf("group row = %+v, want %+v", got, want)
	}

	if ta.Global != (corpus.Triple{}) {
		t.Errorf("Global = %+v, want it unchanged", ta.Global)
	}
}

func TestARecordWithNoStatusFailsTheFoldNamingItsNumber(t *testing.T) {
	t.Parallel()

	for _, kind := range []gatling.Kind{gatling.KindRequest, gatling.KindGroup} {
		recs := []gatling.Record{
			{Kind: gatling.KindError},
			{Kind: kind, Line: 7, Status: gatling.StatusUnknown},
		}

		_, err := codecOf(&fakeRecords{recs: recs}, ByLine).foldRecords(strings.NewReader(""))
		if err == nil || !strings.Contains(err.Error(), "record 7") {
			t.Errorf("%v with no status: error = %v, want one naming record 7", kind, err)
		}
	}
}

func TestTheSpanRunsFromTheEarliestStartToTheLatestEnd(t *testing.T) {
	t.Parallel()

	ta := foldOf(t,
		request(nil, "a", gatling.StatusOK, 200, 900),
		request(nil, "b", gatling.StatusOK, 100, 500),
		gatling.Record{Kind: gatling.KindGroup, Status: gatling.StatusOK, Start: 150, End: 950},
	)

	if ta.Start != 100 || ta.End != 950 {
		t.Errorf("span = %d..%d, want 100..950", ta.Start, ta.End)
	}
}

func TestAUserStartMovesBothBoundsAndAUserEndOnlyTheEnd(t *testing.T) {
	t.Parallel()

	ta := foldOf(t,
		request(nil, "a", gatling.StatusOK, 200, 300),
		user(gatling.EventStart, 100),
		user(gatling.EventEnd, 50),
		user(gatling.EventEnd, 400),
	)

	if ta.Start != 100 {
		t.Errorf("Start = %d, want 100: a user START lowers it, a user END never does", ta.Start)
	}

	if ta.End != 400 {
		t.Errorf("End = %d, want 400", ta.End)
	}
}

func TestAUserStartAloneRaisesTheEndWhenItIsLaterThanEveryOperation(t *testing.T) {
	t.Parallel()

	// The START is the only candidate for the right bound, and the only one
	// that is not an operation's own end: 100 is past the request's 20.
	ta := foldOf(t,
		request(nil, "a", gatling.StatusOK, 10, 20),
		user(gatling.EventStart, 100),
	)

	if ta.Start != 10 || ta.End != 100 {
		t.Errorf("span = %d..%d, want 10..100: a user START raises End", ta.Start, ta.End)
	}
}

func TestAUserStartAloneLowersTheStartWhenItIsEarlierThanEveryOperation(t *testing.T) {
	t.Parallel()

	ta := foldOf(t,
		request(nil, "a", gatling.StatusOK, 200, 300),
		user(gatling.EventStart, 100),
	)

	if ta.Start != 100 || ta.End != 300 {
		t.Errorf("span = %d..%d, want 100..300: a user START lowers Start", ta.Start, ta.End)
	}
}

func TestAnAbsentTimestampMovesNoBound(t *testing.T) {
	t.Parallel()

	ta := foldOf(t,
		request(nil, "a", gatling.StatusOK, gatling.AbsentTimestamp, gatling.AbsentTimestamp),
		user(gatling.EventStart, gatling.AbsentTimestamp),
		user(gatling.EventEnd, gatling.AbsentTimestamp),
		request(nil, "b", gatling.StatusOK, 10, 20),
	)

	if ta.Start != 10 || ta.End != 20 {
		t.Errorf("span = %d..%d, want 10..20", ta.Start, ta.End)
	}
}

func TestUsersCountStartsAndEndsEachUnderItsOwnEvent(t *testing.T) {
	t.Parallel()

	ta := foldOf(t, user(gatling.EventStart, 1), user(gatling.EventStart, 2), user(gatling.EventEnd, 3))

	if ta.Users[gatling.EventStart] != 2 || ta.Users[gatling.EventEnd] != 1 {
		t.Errorf("Users = %v, want 2 starts and 1 end", ta.Users)
	}
}

func TestErrorsAreCountedAndMoveNoBound(t *testing.T) {
	t.Parallel()

	ta := foldOf(t,
		gatling.Record{Kind: gatling.KindError, Timestamp: 5},
		gatling.Record{Kind: gatling.KindError, Timestamp: 9999},
	)

	if ta.Errors != 2 {
		t.Errorf("Errors = %d, want 2", ta.Errors)
	}

	if ta.Start != math.MaxInt64 || ta.End != math.MinInt64 {
		t.Errorf("span = %d..%d, want it untouched by errors", ta.Start, ta.End)
	}
}

func TestRunAssertionAndUnknownRecordsChangeNothing(t *testing.T) {
	t.Parallel()

	ta := foldOf(t,
		gatling.Record{Kind: gatling.KindRun, Start: 5, End: 6, Timestamp: 7},
		gatling.Record{Kind: gatling.KindAssertion, Payload: "p"},
		gatling.Record{Kind: gatling.KindUnknown, Start: 5, End: 6, Timestamp: 7},
	)

	want := NewTally()

	if ta.Global != want.Global || len(ta.Requests) != 0 || len(ta.Groups) != 0 || len(ta.Users) != 0 ||
		ta.Errors != 0 || ta.Start != want.Start || ta.End != want.End {
		t.Errorf("fold = %+v, want a tally as NewTally leaves it", ta)
	}
}

func TestSecondsRoundsTheSpanUpToWholeSeconds(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		start, end int64
		want       float64
	}{
		{0, 4000, 4},
		{0, 4001, 5},
		{1000, 1001, 1},
	} {
		if got := (Tally{Start: tc.start, End: tc.end}).Seconds(); got != tc.want {
			t.Errorf("Seconds of %d..%d = %v, want %v", tc.start, tc.end, got, tc.want)
		}
	}
}

func TestAFoldEndsWithTheErrorOfNewReaderAndDoesNotUseTheReader(t *testing.T) {
	t.Parallel()

	boom := errors.New("cannot open")

	var nilReader *fakeRecords

	c := Codec{
		NewReader: func(io.Reader) (RecordReader, error) { return nilReader, boom },
		Number:    ByPosition,
	}

	if _, err := c.foldRecords(strings.NewReader("")); !errors.Is(err, boom) {
		t.Errorf("foldRecords error = %v, want %v", err, boom)
	}
}

func TestAFoldEndsWithTheErrorOfNext(t *testing.T) {
	t.Parallel()

	boom := errors.New("cut short")
	r := &fakeRecords{recs: []gatling.Record{request(nil, "a", gatling.StatusOK, 1, 2)}, err: boom}

	if _, err := codecOf(r, ByPosition).foldRecords(strings.NewReader("")); !errors.Is(err, boom) {
		t.Errorf("foldRecords error = %v, want %v", err, boom)
	}
}

func TestFoldRecordsOpensTheRunsLogAndReadsItThroughTheCodec(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "simulation.log"), []byte("THE LOG"), 0o600); err != nil {
		t.Fatal(err)
	}

	var seen string

	c := Codec{
		NewReader: func(r io.Reader) (RecordReader, error) {
			b, err := io.ReadAll(r)
			seen = string(b)

			return &fakeRecords{recs: []gatling.Record{request(nil, "a", gatling.StatusOK, 1, 2)}}, err
		},
		Number: ByPosition,
	}

	ta := c.FoldRecords(t, dir)

	if seen != "THE LOG" {
		t.Errorf("the codec read %q, want the content of %s/simulation.log", seen, dir)
	}

	if ta.Global.Total != 1 {
		t.Errorf("Global = %+v, want the one request folded", ta.Global)
	}
}
