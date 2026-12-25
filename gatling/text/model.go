package text

import (
	"io"

	"github.com/galax-io/parsec/gatling"
	"github.com/galax-io/parsec/gatling/internal/wire"
	"github.com/galax-io/parsec/model"
)

// RunReader reads a Gatling text simulation.log as canonical results.
//
// It is the model-facing counterpart of [Reader]: the same log, the same
// version gate, the same bounded memory, but it yields [model.Item] values
// rather than the log's own wire records. Reach for this unless you need to see
// what the log contained, which is what Reader is for.
//
// It satisfies [model.RunReader], so a consumer written against that interface
// reads this log with the loop it reads every other source with, and it promises
// more about Run: [RunReader.Run] is complete as soon as NewRunReader returns
// and does not change. The whole run is never resident: items arrive one at a
// time in file order.
//
// A value may be used by one goroutine at a time. Every call mutates state the
// reader does not synchronise, and the text codec interns the names a log
// repeats in a map — so two goroutines calling Next on one reader do not risk a
// wrong number, they risk "fatal error: concurrent map read and map write",
// which is a runtime throw recover cannot catch. Give each goroutine its own
// reader over its own stream.
type RunReader struct {
	shared wire.RunReader
}

// NewRunReader reads the preamble and the run header from r, applies the
// version gate, and returns a reader positioned before the first event.
//
// It accepts Gatling 3.11.5 through 3.12.0, the range the golden corpus covers.
// A log written by an older version is refused with a *gatling.VersionError
// naming the version found and the range supported; so is a version string that
// is not a plain MAJOR.MINOR.PATCH release, quoting what was found. A plain
// release above the range decodes, and the warning is on the returned run;
// under [gatling.WithStrict] it is refused with a *gatling.UnverifiedError
// instead.
//
// The gate is not re-implemented here: a log the decoder refuses never reaches
// the conversion, and the error is the decoder's own.
func NewRunReader(r io.Reader, opts ...gatling.Option) (*RunReader, error) {
	rd, err := NewReader(r, opts...)
	if err != nil {
		return nil, err
	}

	oldest, newest := SupportedVersions()

	return &RunReader{shared: wire.NewRunReader(rd, Capabilities(), oldest, newest)}, nil
}

// Run returns everything about this run that does not grow with its length: its
// identity, the tool and version, what the source can and cannot record, any
// version warning, and the opaque assertion payloads.
//
// It is complete as soon as NewRunReader returns and does not change as items
// are read. The slices are the caller's own — mutating them cannot disturb
// another caller or this reader — which is the rule [Reader.Assertions] and
// [Reader.Warnings] already keep.
func (x *RunReader) Run() model.Run { return x.shared.Run() }

// Next returns the next item of the run, or [io.EOF] at the end.
//
// A log that cannot be decoded yields an error that matches [model.ErrDamaged],
// a *gatling.SyntaxError naming the line and what was expected there, and no
// item after it: a damaged log cannot produce counts that match the tool's own
// report, so it is refused rather than reported. A log that was merely cut short
// is a different thing and yields an error that matches [model.ErrTruncated], a
// *gatling.TruncationError: the items before the cut are the ones the run
// recorded, and what may be derived from a run that was killed is the caller's
// to decide. A failure of the source matches neither, nor io.EOF, and what was
// delivered before it is not a result. Every later call returns that same error.
//
// The returned item's Groups slice is valid until the next call; copy it to
// keep it.
func (x *RunReader) Next() (model.Item, error) { return x.shared.Next() }
