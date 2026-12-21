package gatlingtest

import (
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/galax-io/parsec/internal/corpus"
	"github.com/galax-io/parsec/model"
)

// Positions is a second fold of a run, through the primitives of the model: rows
// keyed by model.Position and a span bounded by model.Bounds. It writes no
// definition of its own, and shares nothing with the fold of the log records, the
// counting included, so the comparison of the two means something.
type Positions struct {
	// Global is the count of samples, groups excluded.
	Global corpus.Triple
	// Requests and Groups are the counts per position.
	Requests map[model.Position]corpus.Triple
	Groups   map[model.Position]corpus.Triple
	// Bounds is the span of the run.
	Bounds model.Bounds
}

// Seconds is the span in whole seconds, rounded up, as the report computes it.
// A run with no start or no end has no span: that is an error.
func (p Positions) Seconds() (float64, error) {
	start, ok := p.Bounds.Start()
	if !ok {
		return 0, errors.New("the fold found no start; a recorded run always has one")
	}

	end, ok := p.Bounds.End()
	if !ok {
		return 0, errors.New("the fold found no end; a recorded run always has one")
	}

	return math.Ceil(float64(end.Sub(start).Milliseconds()) / 1000), nil
}

// FoldPositions folds the items of dir's simulation.log, read through the
// codec. Any failure fails the test, naming dir.
func (c Codec) FoldPositions(tb testing.TB, dir string) Positions {
	tb.Helper()

	f, err := os.Open(filepath.Join(dir, "simulation.log")) //nolint:gosec // a corpus path from the test's own glob
	if err != nil {
		tb.Fatalf("%s: %v", dir, err)
	}

	defer func() { _ = f.Close() }()

	p, err := c.foldPositions(f)
	if err != nil {
		tb.Fatalf("%s: %v", dir, err)
	}

	return p
}

// foldPositions folds a whole log. When NewRunReader fails, the reader that came
// with the error is not used.
func (c Codec) foldPositions(r io.Reader) (Positions, error) {
	rd, err := c.NewRunReader(r)
	if err != nil {
		return Positions{}, err
	}

	p := Positions{Requests: map[model.Position]corpus.Triple{}, Groups: map[model.Position]corpus.Triple{}}

	for {
		it, err := rd.Next()
		if errors.Is(err, io.EOF) {
			return p, nil
		}

		if err != nil {
			return Positions{}, err
		}

		p.Bounds.Extend(&it)

		if err := p.add(&it); err != nil {
			return Positions{}, err
		}
	}
}

// add counts one item under its position.
func (p *Positions) add(it *model.Item) error {
	var err error

	switch it.Kind {
	case model.ItemSample:
		pos := it.Sample.Position()
		if p.Requests[pos], err = countOutcome(p.Requests[pos], it.Sample.Outcome); err != nil {
			return err
		}

		p.Global, err = countOutcome(p.Global, it.Sample.Outcome)
	case model.ItemGroup:
		pos := it.Group.Position()
		p.Groups[pos], err = countOutcome(p.Groups[pos], it.Group.Outcome)
	case model.ItemUser, model.ItemError, model.ItemAssertion:
		// Bounded by Extend; nothing a report counts.
	case model.ItemUnknown:
		err = errors.New("the conversion produced an item of unknown kind")
	}

	return err
}

// countOutcome adds one item to a split. The fold of the log records counts for
// itself, in countRecord: a mistake in one arithmetic must not be in both sides
// of the comparison.
func countOutcome(t corpus.Triple, o model.Outcome) (corpus.Triple, error) {
	switch o {
	case model.OutcomeSuccess:
		t.OK++
	case model.OutcomeFailure:
		t.KO++
	case model.OutcomeUnknown:
		return t, errors.New("the conversion produced an item with no outcome")
	}

	t.Total++

	return t, nil
}
