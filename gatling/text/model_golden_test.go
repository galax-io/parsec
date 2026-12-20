//go:build integration

package text_test

import (
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/galax-io/parsec/gatling"
	"github.com/galax-io/parsec/gatling/text"
	"github.com/galax-io/parsec/internal/gatlingtest"
	"github.com/galax-io/parsec/model"
)

// modelTally is the fold of the log records' counterpart, folded from the
// canonical types instead of the wire records. It produces the same tally so a
// disagreement can only be the conversion's.
func modelTally(t *testing.T, path string) gatlingtest.Tally {
	t.Helper()

	f, err := os.Open(path) //nolint:gosec // a corpus path from the test's own glob
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()

	rd, err := text.NewRunReader(f)
	if err != nil {
		t.Fatalf("NewRunReader: %v", err)
	}

	ta := gatlingtest.NewTally()

	for {
		it, err := rd.Next()
		if errors.Is(err, io.EOF) {
			break
		}

		if err != nil {
			t.Fatalf("Next: %v", err)
		}

		switch it.Kind {
		case model.ItemSample:
			ta.Request(gatlingtest.Key{Path: strings.Join(it.Sample.Groups, ","), Name: it.Sample.Name},
				okOutcome(t, it.Sample.Outcome, it.Sample.Name))
			openAt(&ta, it.Sample.Start)
			ta.Close(endAfter(it.Sample.Start, it.Sample.Duration))
		case model.ItemGroup:
			ta.Group(gatlingtest.Key{Path: strings.Join(it.Group.Groups, ",")},
				okOutcome(t, it.Group.Outcome, strings.Join(it.Group.Groups, ",")))
			openAt(&ta, it.Group.Start)
			ta.Close(endAfter(it.Group.Start, it.Group.Duration))
		case model.ItemUser:
			switch it.User.Kind {
			case model.UserStart:
				ta.Users[gatling.EventStart]++
				openAt(&ta, it.User.At)
			case model.UserEnd:
				ta.Users[gatling.EventEnd]++
			case model.UserEventUnknown:
				t.Fatalf("%s: the conversion produced a user event with no kind", it.User.Scenario)
			}

			closeAt(&ta, it.User.At)
		case model.ItemError:
			ta.Errors++
		case model.ItemAssertion:
			// An assertion written among the events; not a measurement.
		case model.ItemUnknown:
			t.Fatal("the conversion produced an item of unknown kind")
		}
	}

	return ta
}

// okOutcome is the model path's outcome decision. Like the wire path's, it
// fails rather than guessing: an OutcomeUnknown means the conversion lost the
// value, and counting it as a failure would let that corruption read as an
// ordinary count mismatch.
func okOutcome(t *testing.T, o model.Outcome, what string) bool {
	t.Helper()

	if o == model.OutcomeUnknown {
		t.Fatalf("%s: the conversion produced no outcome", what)
	}

	return o == model.OutcomeSuccess
}

// openAt and closeAt fold one recorded instant into the span, ignoring a time
// the source could not resolve. The zero time's UnixMilli is year 1, so without
// the guard one such value would silently open the run there.
func openAt(ta *gatlingtest.Tally, at time.Time) {
	if !at.IsZero() {
		ta.Open(at.UnixMilli())
	}
}

func closeAt(ta *gatlingtest.Tally, at time.Time) {
	if !at.IsZero() {
		ta.Close(at.UnixMilli())
	}
}

// endAfter reconstructs an end timestamp from a start and a wall-clock
// duration. An event whose end was unusable carries no duration and cannot
// extend the run span, which is what the wire path does with such a record too.
func endAfter(start time.Time, d model.Opt[time.Duration]) int64 {
	v, ok := d.Get()
	if !ok {
		return math.MinInt64
	}

	return start.Add(v).UnixMilli()
}

// The conversion preserves counts exactly: one item per event record, and the
// same split by outcome. A disagreement here is the conversion's alone, because
// both sides read the same log with the same decoder.
func TestModelMatchesTheWireRecords(t *testing.T) {
	t.Parallel()

	for _, dir := range codec.Dirs(t) {
		t.Run(filepath.Base(dir), func(t *testing.T) {
			t.Parallel()

			log := filepath.Join(dir, "simulation.log")
			wire := codec.FoldRecords(t, dir)
			mdl := modelTally(t, log)

			if wire.Global != mdl.Global {
				t.Errorf("run totals: model %+v, wire %+v", mdl.Global, wire.Global)
			}

			if len(wire.Requests) != len(mdl.Requests) {
				t.Errorf("model has %d request positions, wire has %d", len(mdl.Requests), len(wire.Requests))
			}

			for k, want := range wire.Requests {
				if got := mdl.Requests[k]; got != want {
					t.Errorf("request %v: model %+v, wire %+v", k, got, want)
				}
			}

			for k, want := range wire.Groups {
				if got := mdl.Groups[k]; got != want {
					t.Errorf("group %v: model %+v, wire %+v", k, got, want)
				}
			}

			for _, e := range []gatling.Event{gatling.EventStart, gatling.EventEnd} {
				if wire.Users[e] != mdl.Users[e] {
					t.Errorf("user %v: model %d, wire %d", e, mdl.Users[e], wire.Users[e])
				}
			}

			if wire.Errors != mdl.Errors {
				t.Errorf("run errors: model %d, wire %d", mdl.Errors, wire.Errors)
			}

			if wire.Start != mdl.Start {
				t.Errorf("run start: model %d, wire %d", mdl.Start, wire.Start)
			}

			if wire.End != mdl.End {
				t.Errorf("run end: model %d, wire %d", mdl.End, wire.End)
			}

			t.Logf("%s through the model: %d requests (%d ok, %d ko), %d groups, %d user starts, %d user ends, %d errors, span %d..%d ms",
				filepath.Base(dir), mdl.Global.Total, mdl.Global.OK, mdl.Global.KO, len(mdl.Groups),
				mdl.Users[gatling.EventStart], mdl.Users[gatling.EventEnd], mdl.Errors, mdl.Start, mdl.End)
		})
	}
}
