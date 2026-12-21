package gatlingtest

import (
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/galax-io/parsec/gatling"
	"github.com/galax-io/parsec/internal/corpus"
)

// Key identifies a request by its group path joined with "," and its name, or a
// group by its path alone, with an empty name. The join is lossy in general: a
// comma inside a group name would merge two paths. It is exact on the corpus.
type Key struct{ Path, Name string }

// Tally is a fold of a run's log records into everything a report can be
// checked against. It decides nothing the primitives of the model decide: the
// span is bounded by the records' own starts and ends, so a mistake in a rule
// the model path shares with the primitives cannot cancel out against it.
type Tally struct {
	// Global is the count of requests, groups excluded.
	Global corpus.Triple
	// Requests and Groups are the counts per row.
	Requests map[Key]corpus.Triple
	Groups   map[Key]corpus.Triple
	// Users counts the user START and END events.
	Users map[gatling.Event]int
	// Errors counts the ERROR records.
	Errors int
	// Start and End bound the run in milliseconds, as the report bounds it:
	// request and group starts and user STARTs for the start; request and group
	// ends and any user event for the end. The header and errors do not count.
	// Start is math.MaxInt64 until one is seen, and End math.MinInt64.
	Start, End int64
}

// NewTally returns an empty tally, with a span that no instant has moved yet.
func NewTally() Tally {
	return Tally{
		Requests: map[Key]corpus.Triple{},
		Groups:   map[Key]corpus.Triple{},
		Users:    map[gatling.Event]int{},
		Start:    math.MaxInt64,
		End:      math.MinInt64,
	}
}

// Request counts one request in its row and in Global.
func (ta *Tally) Request(k Key, ok bool) {
	ta.Requests[k] = countRecord(ta.Requests[k], ok)
	ta.Global = countRecord(ta.Global, ok)
}

// Group counts one group traversal in its row. Global stays as it is.
func (ta *Tally) Group(k Key, ok bool) {
	ta.Groups[k] = countRecord(ta.Groups[k], ok)
}

// countRecord adds one operation of the log to a split. The fold through the
// primitives counts for itself, in countOutcome: a mistake in one arithmetic must
// not be in both sides of the comparison.
func countRecord(t corpus.Triple, ok bool) corpus.Triple {
	t.Total++

	if ok {
		t.OK++
	} else {
		t.KO++
	}

	return t
}

// Open lowers the start of the span to at, ignoring a time the log could not
// resolve. Without the guard one absent value would collapse Start to the
// sentinel and make the span 292 million years, so the comparison against the
// report would be made against garbage instead of failing on the defect that
// produced it.
func (ta *Tally) Open(at int64) {
	if at != gatling.AbsentTimestamp {
		ta.Start = min(ta.Start, at)
	}
}

// Close raises the end of the span to at, ignoring a time the log could not
// resolve, for the reason Open gives.
func (ta *Tally) Close(at int64) {
	if at != gatling.AbsentTimestamp {
		ta.End = max(ta.End, at)
	}
}

// Seconds is the span in whole seconds, rounded up, as the report computes it.
// It checks nothing: a tally that saw no bound gives a meaningless number.
func (ta Tally) Seconds() float64 {
	return math.Ceil(float64(ta.End-ta.Start) / 1000)
}

// FoldRecords folds the records of dir's simulation.log, read through the
// codec. Any failure fails the test, naming dir.
func (c Codec) FoldRecords(tb testing.TB, dir string) Tally {
	tb.Helper()

	f, err := os.Open(filepath.Join(dir, "simulation.log")) //nolint:gosec // a corpus path from the test's own glob
	if err != nil {
		tb.Fatalf("%s: %v", dir, err)
	}

	defer func() { _ = f.Close() }()

	ta, err := c.foldRecords(f)
	if err != nil {
		tb.Fatalf("%s: %v", dir, err)
	}

	return ta
}

// foldRecords folds a whole log. When NewReader fails, the reader that came
// with the error is not used.
func (c Codec) foldRecords(r io.Reader) (Tally, error) {
	rd, err := c.NewReader(r)
	if err != nil {
		return Tally{}, err
	}

	ta := NewTally()

	for pos := 1; ; pos++ {
		rec, err := rd.Next()
		if errors.Is(err, io.EOF) {
			return ta, nil
		}

		if err != nil {
			return Tally{}, err
		}

		if err := ta.fold(rec, c.Number(pos, rec)); err != nil {
			return Tally{}, err
		}
	}
}

// fold adds one record, which is number n in the stream's numbering.
func (ta *Tally) fold(rec gatling.Record, n int) error {
	switch rec.Kind {
	case gatling.KindRequest, gatling.KindGroup:
		return ta.foldOperation(rec, n)
	case gatling.KindUser:
		ta.Users[rec.Event]++

		if rec.Event == gatling.EventStart {
			ta.Open(rec.Timestamp)
		}

		ta.Close(rec.Timestamp)
	case gatling.KindError:
		ta.Errors++
	case gatling.KindRun, gatling.KindAssertion, gatling.KindUnknown:
		// Neither counted by a report nor a bound of the run.
	}

	return nil
}

// foldOperation adds a request or a group: a count under its key, and the span.
func (ta *Tally) foldOperation(rec gatling.Record, n int) error {
	ok, err := okStatus(rec.Status, n)
	if err != nil {
		return err
	}

	k := Key{Path: strings.Join(rec.Groups, ",")}

	if rec.Kind == gatling.KindRequest {
		k.Name = rec.Name
		ta.Request(k, ok)
	} else {
		ta.Group(k, ok)
	}

	ta.Open(rec.Start)
	ta.Close(rec.End)

	return nil
}

// okStatus is the outcome decision, which refuses to guess when the decoder
// produced no status at all.
func okStatus(s gatling.Status, n int) (bool, error) {
	switch s {
	case gatling.StatusOK:
		return true, nil
	case gatling.StatusKO:
		return false, nil
	case gatling.StatusUnknown:
	}

	return false, fmt.Errorf("record %d: the decoder produced a record with no status", n)
}
